package voice

// "hi termo" on a device (the web page, the phone app): the device
// sends its microphone to the laptop, and the laptop's own engine
// listens. The web gateway runs ListenStream (or s2t listen --input -)
// and writes the raw sound to its stdin: 16 kHz, mono, signed 16-bit
// little-endian PCM, as it comes. The events are those of Listen, plus
// "partial" (words while the user still talks) and "interrupt". The
// reply's sound comes from SpeakStream (or s2t speak --player stdout):
// raw 24 kHz mono s16le PCM on stdout. Nothing is written to a file.

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/amin-jalali/termocode/internal/crash"
	"github.com/amin-jalali/termocode/internal/spawn"
)

const (
	// StreamRate is the sample rate of a device's sound (Hz).
	StreamRate = 16000
	// SpeakRate is the sample rate of the reply's sound (Hz).
	SpeakRate = 24000
	// SpeakChunk caps one piece of the reply's sound (100 ms).
	SpeakChunk = SpeakRate / 10 * 2
)

// streamLangs are the languages a device may ask for.
var streamLangs = map[string]bool{"en": true, "fa": true, "auto": true}

// withLang is s with the device's language, if it is one we know.
func (s Settings) withLang(lang string) Settings {
	if streamLangs[lang] {
		s.Language = lang
	}
	return s
}

// runsS2t reports argv runs "s2t <sub>" (maybe through uv or a path).
func runsS2t(argv []string, sub string) bool {
	for i := 0; i+1 < len(argv); i++ {
		if filepath.Base(argv[i]) == "s2t" && argv[i+1] == sub {
			return true
		}
	}
	return false
}

// StreamListenArgv is the program for a device's sound with {lang}
// filled in; nil when none is set up.
func (s Settings) StreamListenArgv(lang string) []string {
	s = s.withLang(lang)
	switch {
	case named(s.ListenStream):
		return s.fill(s.ListenStream, "")
	case named(s.Listen) && runsS2t(s.Listen, "listen"):
		return append(s.fill(s.Listen, ""), "--input", "-")
	}
	return nil
}

// StreamSpeakArgv is the program for the reply's sound; nil when none.
func (s Settings) StreamSpeakArgv(lang string) []string {
	s = s.withLang(lang)
	switch {
	case named(s.SpeakStream):
		return s.fill(s.SpeakStream, "")
	case named(s.Speak) && runsS2t(s.Speak, "speak"):
		return append(s.fill(s.Speak, ""), "--player", "stdout")
	}
	return nil
}

// errNoStream: no program for a device's sound.
var errNoStream = errors.New(`"hi termo" on a device needs s2t on the laptop: ` + FileName + `'s "listen" must run s2t listen, or name a "listen_stream" program`)

// Stream is a running listen program fed a device's sound.
type Stream struct {
	l *Listener

	mu     sync.Mutex
	in     io.WriteCloser
	closed bool
}

// StreamListen starts the stream program for lang.
func StreamListen(ctx context.Context, s Settings, lang string) (*Stream, error) {
	argv := s.StreamListenArgv(lang)
	if argv == nil {
		return nil, errNoStream
	}
	l, in, err := runListen(ctx, argv, true)
	if err != nil {
		return nil, err
	}
	return &Stream{l: l, in: in}, nil
}

// Events are the program's events, closed when it ended.
func (st *Stream) Events() <-chan Event { return st.l.Events() }

// Err is why the program ended (nil for a clean end or Stop).
func (st *Stream) Err() error { return st.l.Err() }

// Write gives the program raw PCM. It blocks while the program does
// not read.
func (st *Stream) Write(pcm []byte) error {
	st.mu.Lock()
	in, closed := st.in, st.closed
	st.mu.Unlock()
	if closed {
		return errors.New("the stream ended")
	}
	_, err := in.Write(pcm)
	return err
}

// Stop ends the program: its input closes, then SIGTERM, then for good
// after a grace.
func (st *Stream) Stop() {
	st.mu.Lock()
	if !st.closed {
		st.closed = true
		_ = st.in.Close()
	}
	st.mu.Unlock()
	st.l.Stop()
}

// SpeakStream is one reading whose sound comes back as PCM.
type SpeakStream struct {
	audio  chan []byte
	cancel context.CancelFunc

	mu      sync.Mutex
	stopped bool
	err     error
}

// speakArgv fills {text} (else the text goes on stdin).
func speakArgv(argv []string, text string) ([]string, bool) {
	stdin := !slices.ContainsFunc(argv, func(a string) bool { return strings.Contains(a, "{text}") })
	arg := text
	if strings.HasPrefix(arg, "-") {
		arg = " " + arg // never read as an option of the program
	}
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = strings.ReplaceAll(a, "{text}", arg)
	}
	return out, stdin
}

// StreamSpeak starts the speak stream program with text.
func StreamSpeak(ctx context.Context, s Settings, text, lang string) (*SpeakStream, error) {
	argv := s.StreamSpeakArgv(lang)
	if argv == nil {
		return nil, errors.New(`read aloud on a device needs s2t on the laptop: ` + FileName + `'s "speak" must run s2t speak, or name a "speak_stream" program`)
	}
	argv, stdin := speakArgv(argv, text)
	ctx, cancel := context.WithTimeout(ctx, speakWait)
	cmd := spawn.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Cancel = func() error { return terminate(cmd) }
	cmd.WaitDelay = 2 * time.Second
	dieWithParent(cmd)
	if stdin {
		cmd.Stdin = strings.NewReader(text)
	}
	errOut := &capped{}
	cmd.Stderr = errOut
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	sp := &SpeakStream{audio: make(chan []byte, 8), cancel: cancel}
	crash.Go("voice.StreamSpeak", func() {
		var carry []byte
		buf := make([]byte, SpeakChunk)
		for {
			n, rerr := out.Read(buf[len(carry):])
			if n > 0 || len(carry) > 0 {
				copy(buf, carry)
				got := len(carry) + n
				even := got &^ 1
				if even > 0 {
					b := make([]byte, even)
					copy(b, buf[:even])
					select {
					case sp.audio <- b:
					case <-ctx.Done():
					}
				}
				carry = append(carry[:0], buf[even:got]...)
			}
			if rerr != nil {
				break
			}
		}
		werr := cmd.Wait()
		cancel()
		sp.mu.Lock()
		if werr != nil && !sp.stopped {
			msg := strings.TrimSpace(Clean(errOut.String()))
			if msg == "" {
				msg = werr.Error()
			}
			sp.err = errors.New(msg)
		}
		sp.mu.Unlock()
		close(sp.audio)
	})
	return sp, nil
}

// Audio is the sound, in pieces of at most SpeakChunk bytes (even);
// closed when the reading ended.
func (sp *SpeakStream) Audio() <-chan []byte { return sp.audio }

// Err is why the reading failed (nil for a clean end or Stop). Read it
// after Audio is closed.
func (sp *SpeakStream) Err() error {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	return sp.err
}

// Stop ends the reading.
func (sp *SpeakStream) Stop() {
	sp.mu.Lock()
	sp.stopped = true
	sp.mu.Unlock()
	sp.cancel()
}
