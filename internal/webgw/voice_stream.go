//go:build unix

package webgw

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/amin-jalali/termocode/internal/crash"
	"github.com/amin-jalali/termocode/internal/voice"
	"github.com/amin-jalali/termocode/internal/webproto"
)

// "hi termo" on a device (owner 2026-11-30): the page and the phone app
// use the laptop's own engine. The device sends its microphone over its
// WebSocket as binary frames; the gateway feeds them to the listen
// program (voice.StreamListen) and sends its events back to that
// device only; the reply's sound comes back the same way. The hub never
// sees any of it: the words only fill the chat box on the device, and
// only the user's yes there sends (the page's own chat.send).
//
// Binary frames, after hello. Byte 0 is the kind:
//
//	device → laptop
//	  0x01 audio   16 kHz mono s16le PCM, even, at most voiceMaxAudio bytes
//	  0x02 gap     uint16 LE: that many ms of silence (a quiet device
//	               sends this instead of zeros)
//	  0x10 control JSON: {"op":"start","lang":"en"} | {"op":"stop"} |
//	               {"op":"speak","text":"…","lang":"fa"} | {"op":"hush"}
//	laptop → device
//	  0x81 event   JSON {"type", "text"?, "message"?, "code"?}: the
//	               program's ready, wake, partial, speech, interrupt,
//	               error; the gateway's starting, busy, ended, spoken
//	  0x82 sound   24 kHz mono s16le PCM of the reply
//
// Only a session that may send chat may stream; one device per laptop
// at a time (voice.TryRemoteLock, across every gateway); the laptop's
// own "hi termo" pauses meanwhile (voice.Listen takes turns). Frames are
// size-checked (a bad one closes the link) and rate-limited (too much
// sound is dropped, with a too_fast error). Nothing is saved: the sound
// goes from the socket to the program's stdin and from its stdout to
// the socket.

// The binary kinds.
const (
	voiceAudio byte = 0x01
	voiceGap   byte = 0x02
	voiceCtl   byte = 0x10
	voiceEvent byte = 0x81
	voiceSound byte = 0x82
)

const (
	// voiceMaxAudio caps the PCM of one frame (128 ms).
	voiceMaxAudio = 4096
	// voiceMaxGap caps one gap (ms).
	voiceMaxGap = 2000
	// voiceMaxCtl caps one control frame.
	voiceMaxCtl = 8 << 10
	// voiceQueue frames may wait for the program (about 5 s).
	voiceQueue = 64
	// voiceBytesPerSec: 1.25 × real time of 16 kHz s16le, in 3 s bursts.
	voiceBytesPerSec = voice.StreamRate * 2 * 5 / 4
	voiceBytesBurst  = voice.StreamRate * 2 * 3
	// voiceFramesPerSec caps the frames, whatever their size.
	voiceFramesPerSec = 60
	voiceFramesBurst  = 120
	// DefaultVoiceMicWait is how long a stream waits for the laptop's
	// own listen program to stop.
	DefaultVoiceMicWait = 6 * time.Second
)

// VoiceStreams lets devices use the laptop's "hi termo" engine.
type VoiceStreams struct {
	// Load reads voice.json.
	Load func() (voice.Settings, error)
	// Dir is voice.json's folder: the turn locks.
	Dir string
	// MicWait (0: DefaultVoiceMicWait).
	MicWait time.Duration
}

// voiceConn is one connection's stream. The reader goroutine starts and
// stops it; the stream's goroutines clear it.
type voiceConn struct {
	mu     sync.Mutex
	run    *voiceRun
	spk    *voice.SpeakStream
	bytes  *Bucket
	frames *Bucket
	speaks *Bucket
	warned time.Time
}

// voiceRun is one running stream.
type voiceRun struct {
	cancel context.CancelFunc
	q      chan []byte
	ready  atomic.Bool
	set    voice.Settings
	lang   string
}

type voiceCtlMsg struct {
	Op   string `json:"op"`
	Lang string `json:"lang,omitempty"`
	Text string `json:"text,omitempty"`
}

type voiceEv struct {
	Type    string `json:"type"`
	Text    string `json:"text,omitempty"`
	Message string `json:"message,omitempty"`
	Code    string `json:"code,omitempty"`
}

// voiceFrame handles one binary frame on the reader goroutine; false:
// the connection was closed.
func (c *wsConn) voiceFrame(b []byte) bool {
	if c.s.cfg.Voice == nil || len(b) == 0 {
		c.protoError("binary", webproto.CloseUnsupportedData)
		return false
	}
	v := &c.voice
	switch b[0] {
	case voiceAudio:
		pcm := b[1:]
		if len(pcm) == 0 || len(pcm) > voiceMaxAudio || len(pcm)%2 != 0 {
			c.protoError("voice_frame", webproto.ClosePolicy)
			return false
		}
		c.voicePCM(v, pcm, len(pcm))
	case voiceGap:
		if len(b) != 3 {
			c.protoError("voice_frame", webproto.ClosePolicy)
			return false
		}
		ms := int(binary.LittleEndian.Uint16(b[1:]))
		if ms == 0 || ms > voiceMaxGap {
			c.protoError("voice_frame", webproto.ClosePolicy)
			return false
		}
		c.voicePCM(v, nil, ms*voice.StreamRate/1000*2)
	case voiceCtl:
		var m voiceCtlMsg
		if len(b) > voiceMaxCtl+1 || json.Unmarshal(b[1:], &m) != nil {
			c.protoError("voice_ctl", webproto.ClosePolicy)
			return false
		}
		switch m.Op {
		case "start":
			c.voiceStart(v, m.Lang)
		case "stop":
			v.mu.Lock()
			r := v.run
			v.mu.Unlock()
			if r != nil {
				r.cancel()
			}
		case "speak":
			c.voiceSpeak(v, m.Text, m.Lang)
		case "hush":
			v.hush()
		default:
			c.protoError("voice_ctl", webproto.ClosePolicy)
			return false
		}
	default:
		c.protoError("binary", webproto.CloseUnsupportedData)
		return false
	}
	return true
}

// voicePCM queues n bytes of sound (pcm, or silence when pcm is nil).
// Sound before the program is ready, or over the rate, is dropped.
func (c *wsConn) voicePCM(v *voiceConn, pcm []byte, n int) {
	v.mu.Lock()
	r := v.run
	if v.bytes == nil {
		v.bytes = NewBucket(voiceBytesPerSec, voiceBytesBurst)
		v.frames = NewBucket(voiceFramesPerSec, voiceFramesBurst)
	}
	now := c.s.cfg.Now()
	ok := v.frames.Allow(now) && v.bytes.AllowN(now, n)
	warn := !ok && now.Sub(v.warned) > 5*time.Second
	if warn {
		v.warned = now
	}
	v.mu.Unlock()
	if warn {
		c.voiceSend(voiceEv{Type: "error", Code: "too_fast", Message: "Too much sound at once: some was dropped."})
	}
	if r == nil || !r.ready.Load() || !ok {
		return
	}
	b := make([]byte, n)
	copy(b, pcm) // a gap stays zeros
	select {
	case r.q <- b:
	default: // the program is behind by seconds: drop
	}
}

// voiceStart starts this connection's stream.
func (c *wsConn) voiceStart(v *voiceConn, lang string) {
	if !webproto.Allowed(hubRole(c.sess.Role), webproto.OpChatSend) {
		c.voiceSend(voiceEv{Type: "error", Code: "not_allowed", Message: "This device may not use hi termo."})
		return
	}
	v.mu.Lock()
	r := v.run
	v.mu.Unlock()
	if r != nil {
		if r.ready.Load() {
			c.voiceSend(voiceEv{Type: voice.EventReady})
		}
		return
	}
	cfg := c.s.cfg.Voice
	set, err := cfg.Load()
	if err != nil {
		c.voiceSend(voiceEv{Type: "error", Code: "not_set_up", Message: voice.FileName + ": " + voice.Clean(err.Error())})
		return
	}
	if set.StreamListenArgv(lang) == nil {
		c.voiceSend(voiceEv{Type: "error", Code: "not_set_up", Message: `hi termo on this device needs s2t on the laptop: set "listen" in ` + voice.FileName + "."})
		return
	}
	lock, ok := voice.TryRemoteLock(cfg.Dir)
	if !ok {
		f := false
		_ = c.s.cfg.Audit.Log(Event{Kind: EvOp, Conn: c.id, Device: c.sess.Device, Op: "voice.stream", OK: &f, Why: "busy"})
		c.voiceSend(voiceEv{Type: "busy", Code: "busy", Message: "hi termo is in use on another device."})
		return
	}
	t := true
	_ = c.s.cfg.Audit.Log(Event{Kind: EvOp, Conn: c.id, Device: c.sess.Device, Op: "voice.stream", OK: &t})
	ctx, cancel := context.WithCancel(c.ctx)
	r = &voiceRun{cancel: cancel, q: make(chan []byte, voiceQueue), set: set, lang: lang}
	v.mu.Lock()
	v.run = r
	v.mu.Unlock()
	c.voiceSend(voiceEv{Type: "starting"})
	crash.GoWith("web gateway: voice stream", func() { c.voiceRun(v, r, ctx, lock) }, func() {
		cancel()
		lock.Release()
	})
}

// voiceRun runs the stream until it ends, then frees its turn and says
// "ended".
func (c *wsConn) voiceRun(v *voiceConn, r *voiceRun, ctx context.Context, lock *voice.EngineLock) {
	var why string
	defer func() {
		r.cancel()
		v.mu.Lock()
		if v.run == r {
			v.run = nil
		}
		v.mu.Unlock()
		v.hush()
		lock.Release()
		c.voiceSend(voiceEv{Type: "ended", Message: why})
	}()
	wait := c.s.cfg.Voice.MicWait
	if wait <= 0 {
		wait = DefaultVoiceMicWait
	}
	wctx, wcancel := context.WithTimeout(ctx, wait)
	voice.WaitMicFree(wctx, c.s.cfg.Voice.Dir) // late: go on (the GPU may be short for a moment)
	wcancel()
	if ctx.Err() != nil {
		return
	}
	st, err := voice.StreamListen(ctx, r.set, r.lang)
	if err != nil {
		why = voice.Clean(err.Error())
		return
	}
	defer st.Stop()
	crash.Go("web gateway: voice to the program", func() {
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-r.q:
				if st.Write(b) != nil {
					return
				}
			}
		}
	})
	for ev := range st.Events() {
		switch ev.Type {
		case voice.EventReady:
			r.ready.Store(true)
		case voice.EventWake, voice.EventPartial:
			if v.hush() { // the user talks over the reading
				c.voiceSend(voiceEv{Type: voice.EventInterrupt})
			}
		case voice.EventInterrupt:
			v.hush()
		}
		c.voiceSend(voiceEv{Type: ev.Type, Text: ev.Text, Message: ev.Message})
	}
	if err := st.Err(); err != nil && ctx.Err() == nil {
		why = voice.Clean(err.Error())
	}
}

// voiceSpeak reads text aloud to this device (it needs its stream).
func (c *wsConn) voiceSpeak(v *voiceConn, text, lang string) {
	v.mu.Lock()
	r := v.run
	if v.speaks == nil {
		v.speaks = NewBucket(0.5, 3)
	}
	ok := v.speaks.Allow(c.s.cfg.Now())
	v.mu.Unlock()
	if r == nil {
		c.voiceSend(voiceEv{Type: "error", Code: "no_stream", Message: "Turn on hi termo first."})
		return
	}
	if !ok {
		c.voiceSend(voiceEv{Type: "error", Code: "too_fast", Message: "Too many readings at once."})
		return
	}
	text = strings.TrimSpace(text)
	if rs := []rune(text); len(rs) > voice.MaxSpoken {
		text = string(rs[:voice.MaxSpoken])
	}
	if text == "" {
		return
	}
	if lang == "" {
		lang = r.lang
	}
	v.hush()
	sp, err := voice.StreamSpeak(c.ctx, r.set, text, lang)
	if err != nil {
		c.voiceSend(voiceEv{Type: "error", Code: "speak", Message: voice.Clean(err.Error())})
		return
	}
	v.mu.Lock()
	v.spk = sp
	v.mu.Unlock()
	crash.Go("web gateway: voice reading", func() {
		for b := range sp.Audio() {
			c.voiceSendBytes(voiceSound, b)
		}
		v.mu.Lock()
		mine := v.spk == sp
		if mine {
			v.spk = nil
		}
		v.mu.Unlock()
		if !mine {
			return // stopped: a wake, a hush, a new reading
		}
		if err := sp.Err(); err != nil {
			c.voiceSend(voiceEv{Type: "error", Code: "speak", Message: voice.Clean(err.Error())})
			return
		}
		c.voiceSend(voiceEv{Type: "spoken"})
	})
}

// hush stops the reading; true if one ran.
func (v *voiceConn) hush() bool {
	v.mu.Lock()
	sp := v.spk
	v.spk = nil
	v.mu.Unlock()
	if sp == nil {
		return false
	}
	sp.Stop()
	return true
}

func (c *wsConn) voiceSend(ev voiceEv) {
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	c.voiceSendBytes(voiceEvent, b)
}

// voiceSendBytes writes one binary frame to the device; a device that
// does not read in time is too slow (4008).
func (c *wsConn) voiceSendBytes(kind byte, p []byte) {
	b := make([]byte, 1+len(p))
	b[0] = kind
	copy(b[1:], p)
	wctx, cancel := context.WithTimeout(c.ctx, c.s.cfg.WriteWait)
	defer cancel()
	if err := c.ws.Write(wctx, websocket.MessageBinary, b); err != nil && c.ctx.Err() == nil {
		c.close(webproto.CloseSlowClient)
	}
}
