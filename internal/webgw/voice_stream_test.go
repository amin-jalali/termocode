//go:build unix

package webgw

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/amin-jalali/termocode/internal/voice"
	"github.com/amin-jalali/termocode/internal/webproto"
)

// "hi termo" on a device (the page, the phone app): the device streams
// its microphone to the laptop's listen program over its own WebSocket
// (binary frames), and gets the events and the reply's sound back. Fake
// listen and speak programs only.

type voiceRig struct {
	*wsRig
	dir  string // voice.json's folder: the locks
	runs string // each fake program writes its pid here
	tmp  string // TMPDIR of the programs: nothing may be left
}

// fakeListen prints ready, then after 2 frames (5120 bytes) a bare wake
// and "got <bytes>"; then it reads until its stdin closes.
const fakeListen = `echo $$ >> "$RUNS"; echo '{"type":"ready"}'
n=$(head -c 5120 | wc -c)
echo '{"type":"wake","text":""}'
echo "{\"type\":\"speech\",\"text\":\"got $(echo $n)\"}"
cat > /dev/null`

func newVoiceRig(t *testing.T, listen, speak string) *voiceRig {
	t.Helper()
	r := &voiceRig{dir: t.TempDir(), tmp: t.TempDir()}
	r.runs = filepath.Join(t.TempDir(), "runs")
	t.Setenv("RUNS", r.runs)
	t.Setenv("TMPDIR", r.tmp)
	r.wsRig = newWSRig(t, Limits{}, func(c *WSConfig) {
		c.Voice = &VoiceStreams{Dir: r.dir, Load: func() (voice.Settings, error) {
			return voice.Settings{ListenStream: []string{"sh", "-c", listen}, SpeakStream: []string{"sh", "-c", speak}}, nil
		}}
	})
	return r
}

func ctl(t *testing.T, c *websocket.Conn, m map[string]any) {
	t.Helper()
	b, _ := json.Marshal(m)
	writeBin(t, c, append([]byte{voiceCtl}, b...))
}

func writeBin(t *testing.T, c *websocket.Conn, b []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageBinary, b); err != nil {
		t.Fatal(err)
	}
}

func audio(t *testing.T, c *websocket.Conn, n int) {
	t.Helper()
	writeBin(t, c, append([]byte{voiceAudio}, make([]byte, n)...))
}

type vmsg struct {
	ev  map[string]any // a voice event
	pcm []byte         // or sound
}

// readVoice reads the next binary message from the gateway.
func readVoice(t *testing.T, c *websocket.Conn) vmsg {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		typ, b, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if typ != websocket.MessageBinary {
			continue
		}
		switch b[0] {
		case voiceEvent:
			var m map[string]any
			if err := json.Unmarshal(b[1:], &m); err != nil {
				t.Fatal(err)
			}
			return vmsg{ev: m}
		case voiceSound:
			return vmsg{pcm: b[1:]}
		}
		t.Fatalf("kind %#x", b[0])
	}
}

// waitEv reads until an event of type typ (sound is skipped).
func waitEv(t *testing.T, c *websocket.Conn, typ string) map[string]any {
	t.Helper()
	for range 200 {
		m := readVoice(t, c)
		if m.ev != nil && m.ev["type"] == typ {
			return m.ev
		}
	}
	t.Fatalf("no %s event", typ)
	return nil
}

func (r *voiceRig) pids() []int {
	b, _ := os.ReadFile(r.runs)
	var out []int
	for _, f := range strings.Fields(string(b)) {
		p, _ := strconv.Atoi(f)
		out = append(out, p)
	}
	return out
}

func gone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("program %d still runs", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestVoiceStreamLifecycle(t *testing.T) {
	r := newVoiceRig(t, fakeListen, `cat >/dev/null`)
	c, hub := r.connect()
	ctl(t, c, map[string]any{"op": "start", "lang": "en"})
	waitEv(t, c, "ready")
	audio(t, c, 2560)
	audio(t, c, 2560)
	if m := waitEv(t, c, "wake"); m["text"] != nil && m["text"] != "" {
		t.Fatalf("wake %v", m)
	}
	if m := waitEv(t, c, "speech"); m["text"] != "got 5120" {
		t.Fatalf("speech %v: the frames did not reach the program whole", m)
	}
	ctl(t, c, map[string]any{"op": "stop"})
	waitEv(t, c, "ended")
	pids := r.pids()
	if len(pids) != 1 {
		t.Fatalf("runs %v", pids)
	}
	gone(t, pids[0])
	if voice.RemoteHeld(r.dir) {
		t.Fatal("the lock is still held after stop")
	}
	// nothing went to the hub: the words only fill the box on the device
	select {
	case l := <-hub.lines:
		t.Fatalf("the hub got %s", l)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestVoiceGapIsSilenceForTheProgram(t *testing.T) {
	r := newVoiceRig(t, fakeListen, `cat >/dev/null`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ready")
	// 160 ms of silence, sent as a gap of 3 bytes: 5120 bytes of zeros
	writeBin(t, c, binary.LittleEndian.AppendUint16([]byte{voiceGap}, 160))
	if m := waitEv(t, c, "speech"); m["text"] != "got 5120" {
		t.Fatalf("speech %v", m)
	}
}

func TestVoiceNeedsASignedInSession(t *testing.T) {
	r := newVoiceRig(t, fakeListen, `cat >/dev/null`)
	c := r.mustDial()
	// before hello a binary frame is refused, and no program runs
	writeBin(t, c, append([]byte{voiceCtl}, `{"op":"start"}`...))
	if code := closeCode(t, c); code != websocket.StatusUnsupportedData {
		t.Fatalf("close %v", code)
	}
	time.Sleep(200 * time.Millisecond)
	if len(r.pids()) != 0 {
		t.Fatal("a program ran without a session")
	}
}

func TestVoiceViewerMayNotStream(t *testing.T) {
	r := newVoiceRig(t, fakeListen, `cat >/dev/null`)
	tok, _, err := r.tokens.Issue("loc-view", RoleViewer, r.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := r.connectWith(tok)
	ctl(t, c, map[string]any{"op": "start"})
	if m := waitEv(t, c, "error"); m["code"] != "not_allowed" {
		t.Fatalf("%v", m)
	}
	time.Sleep(200 * time.Millisecond)
	if len(r.pids()) != 0 {
		t.Fatal("a viewer's stream ran")
	}
}

func TestVoiceOneStreamPerLaptop(t *testing.T) {
	r := newVoiceRig(t, fakeListen, `cat >/dev/null`)
	a, _ := r.connect()
	b, _ := r.connect()
	ctl(t, a, map[string]any{"op": "start"})
	waitEv(t, a, "ready")
	ctl(t, b, map[string]any{"op": "start"})
	m := waitEv(t, b, "busy")
	if !strings.Contains(m["message"].(string), "another device") {
		t.Fatalf("busy %v", m)
	}
	// another gateway of the same laptop (another project) is refused too
	if _, ok := voice.TryRemoteLock(r.dir); ok {
		t.Fatal("the laptop's lock was free during a stream")
	}
	ctl(t, a, map[string]any{"op": "stop"})
	waitEv(t, a, "ended")
	ctl(t, b, map[string]any{"op": "start"})
	waitEv(t, b, "ready")
}

func TestVoiceProgramKilledWhenTheDeviceGoes(t *testing.T) {
	r := newVoiceRig(t, `echo $$ >> "$RUNS"; echo '{"type":"ready"}'; trap '' INT; while :; do sleep 0.05; done`, `cat >/dev/null`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ready")
	_ = c.CloseNow()
	pids := r.pids()
	if len(pids) != 1 {
		t.Fatalf("runs %v", pids)
	}
	gone(t, pids[0])
	deadline := time.Now().Add(5 * time.Second)
	for voice.RemoteHeld(r.dir) {
		if time.Now().After(deadline) {
			t.Fatal("the lock stayed held after the device went")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestVoiceLeavesNoAudioFiles(t *testing.T) {
	r := newVoiceRig(t, fakeListen, `cat >/dev/null; head -c 9600 /dev/zero`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ready")
	audio(t, c, 2560)
	audio(t, c, 2560)
	waitEv(t, c, "speech")
	ctl(t, c, map[string]any{"op": "speak", "text": "Done.", "lang": "en"})
	waitEv(t, c, "spoken")
	ctl(t, c, map[string]any{"op": "stop"})
	waitEv(t, c, "ended")
	if ents, _ := os.ReadDir(r.tmp); len(ents) != 0 {
		t.Fatalf("files left in TMPDIR: %v", ents)
	}
	ents, _ := os.ReadDir(r.dir)
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".lock") {
			t.Fatalf("file left beside voice.json: %s", e.Name())
		}
	}
}

func TestVoiceEventsGoOnlyToTheirDevice(t *testing.T) {
	r := newVoiceRig(t, fakeListen, `cat >/dev/null`)
	a, _ := r.connect()
	b, _ := r.connect()
	ctl(t, a, map[string]any{"op": "start"})
	waitEv(t, a, "ready")
	audio(t, a, 2560)
	audio(t, a, 2560)
	waitEv(t, a, "speech")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if typ, msg, err := b.Read(ctx); err == nil {
		t.Fatalf("the other device got %v %q", typ, msg)
	}
}

func TestVoiceSpeakSendsTheSound(t *testing.T) {
	got := filepath.Join(t.TempDir(), "said")
	r := newVoiceRig(t, fakeListen, `cat > "`+got+`"; head -c 12000 /dev/zero`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ready")
	ctl(t, c, map[string]any{"op": "speak", "text": "The tests pass.", "lang": "en"})
	n := 0
	for {
		m := readVoice(t, c)
		if m.ev != nil {
			if m.ev["type"] == "spoken" {
				break
			}
			continue
		}
		if len(m.pcm)%2 != 0 {
			t.Fatalf("odd sound chunk %d", len(m.pcm))
		}
		n += len(m.pcm)
	}
	if n != 12000 {
		t.Fatalf("sound %d bytes", n)
	}
	if b, _ := os.ReadFile(got); string(b) != "The tests pass." {
		t.Fatalf("said %q", b)
	}
}

func TestVoiceSpeakNeedsAStream(t *testing.T) {
	r := newVoiceRig(t, fakeListen, `echo $$ >> "$RUNS"; cat >/dev/null`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "speak", "text": "hi"})
	if m := waitEv(t, c, "error"); m["code"] != "no_stream" {
		t.Fatalf("%v", m)
	}
	if len(r.pids()) != 0 {
		t.Fatal("speak ran with no stream")
	}
}

func TestVoiceWakeInterruptsTheReading(t *testing.T) {
	// the reading runs long; the user says "hi termo" over it
	r := newVoiceRig(t, fakeListen, `echo $$ >> "$RUNS"; cat >/dev/null; while :; do head -c 4800 /dev/zero; sleep 0.05; done`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ready")
	ctl(t, c, map[string]any{"op": "speak", "text": "A long answer."})
	for readVoice(t, c).pcm == nil {
	}
	audio(t, c, 2560) // the fake hears a wake after two frames
	audio(t, c, 2560)
	waitEv(t, c, "interrupt")
	pids := r.pids()
	gone(t, pids[len(pids)-1]) // the speak program
}

func TestVoiceFrameChecks(t *testing.T) {
	for _, c := range []struct {
		name  string
		frame []byte
	}{
		{"too big", append([]byte{voiceAudio}, make([]byte, voiceMaxAudio+2)...)},
		{"odd", append([]byte{voiceAudio}, make([]byte, 3)...)},
		{"empty", []byte{}},
		{"unknown kind", []byte{0x7f, 1, 2}},
		{"gap too long", binary.LittleEndian.AppendUint16([]byte{voiceGap}, 5000)},
		{"bad control", append([]byte{voiceCtl}, "{nope"...)},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newVoiceRig(t, fakeListen, `cat >/dev/null`)
			ws, _ := r.connect()
			ctl(t, ws, map[string]any{"op": "start"})
			waitEv(t, ws, "ready")
			writeBin(t, ws, c.frame)
			code := closeCode(t, ws)
			if code != websocket.StatusPolicyViolation && code != websocket.StatusUnsupportedData && code != websocket.StatusMessageTooBig {
				t.Fatalf("close %v", code)
			}
			gone(t, r.pids()[0])
		})
	}
}

func TestVoiceTooFastIsDropped(t *testing.T) {
	r := newVoiceRig(t, `echo $$ >> "$RUNS"; echo '{"type":"ready"}'; cat >/dev/null`, `cat >/dev/null`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ready")
	// 10 s of sound in one burst: more than a microphone gives
	for range 125 {
		audio(t, c, 2560)
	}
	if m := waitEv(t, c, "error"); m["code"] != "too_fast" {
		t.Fatalf("%v", m)
	}
}

func TestVoiceNotSetUp(t *testing.T) {
	r := &voiceRig{dir: t.TempDir()}
	r.wsRig = newWSRig(t, Limits{}, func(c *WSConfig) {
		c.Voice = &VoiceStreams{Dir: r.dir, Load: func() (voice.Settings, error) {
			return voice.Settings{Listen: []string{"my-wake"}}, nil
		}}
	})
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	m := waitEv(t, c, "error")
	if m["code"] != "not_set_up" || !strings.Contains(m["message"].(string), voice.FileName) {
		t.Fatalf("%v", m)
	}
}

func TestBinaryStillRefusedWithoutVoice(t *testing.T) {
	r := newWSRig(t, Limits{}, nil)
	c, _ := r.connect()
	writeBin(t, c, []byte{voiceCtl, '{', '}'})
	if code := closeCode(t, c); code != websocket.StatusCode(webproto.CloseUnsupportedData) {
		t.Fatalf("close %v", code)
	}
}

func TestVoiceSilentStreamEnds(t *testing.T) {
	// a device that starts and then sends nothing must not hold the
	// laptop's one stream (and its own hi termo) for ever
	old := voiceIdle
	voiceIdle = 300 * time.Millisecond
	t.Cleanup(func() { voiceIdle = old })
	r := newVoiceRig(t, `echo $$ >> "$RUNS"; echo '{"type":"ready"}'; cat >/dev/null`, `cat >/dev/null`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ready")
	if m := waitEv(t, c, "ended"); m["code"] != "idle" {
		t.Fatalf("ended %v", m)
	}
	gone(t, r.pids()[0])
	if voice.RemoteHeld(r.dir) {
		t.Fatal("lock held after the idle end")
	}
}

func TestVoiceStopThenStartAtOnce(t *testing.T) {
	r := newVoiceRig(t, `echo $$ >> "$RUNS"; echo '{"type":"ready"}'; cat >/dev/null`, `cat >/dev/null`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ready")
	ctl(t, c, map[string]any{"op": "stop"})
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ended")
	waitEv(t, c, "ready") // the new stream, not ignored
	if n := len(r.pids()); n != 2 {
		t.Fatalf("runs %d", n)
	}
}

func TestVoiceSpeakAfterTheStreamEndedDoesNotRun(t *testing.T) {
	r := newVoiceRig(t, `echo $$ >> "$RUNS"; echo '{"type":"ready"}'; cat >/dev/null`, `echo $$ >> "$RUNS"; cat >/dev/null; while :; do head -c 4800 /dev/zero; sleep 0.05; done`)
	c, _ := r.connect()
	ctl(t, c, map[string]any{"op": "start"})
	waitEv(t, c, "ready")
	ctl(t, c, map[string]any{"op": "speak", "text": "long"})
	for readVoice(t, c).pcm == nil {
	}
	ctl(t, c, map[string]any{"op": "stop"})
	waitEv(t, c, "ended")
	pids := r.pids()
	gone(t, pids[len(pids)-1]) // the reading ended with the stream
	// and no old sound comes after the end
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	for {
		typ, b, err := c.Read(ctx)
		if err != nil {
			break
		}
		if typ == websocket.MessageBinary && b[0] == voiceSound {
			t.Fatal("sound after the stream ended")
		}
	}
}
