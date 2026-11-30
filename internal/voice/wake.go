package voice

// Voice wake ("hi termo"): with "wake": true in voice.json, termocode
// runs the "listen" program. It listens on the microphone itself, waits
// for the wake phrase and prints one JSON line per event:
//
//	{"type":"ready"}                         listening
//	{"type":"wake","text":"list my branches"} "" when nothing followed
//	{"type":"speech","text":"yes"}           any other speech
//	{"type":"error","message":"..."}
//
// termocode records nothing itself and keeps no sound: the program only
// prints words. Lines that are not such events are skipped.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"

	"github.com/amin-jalali/termocode/internal/crash"
	"github.com/amin-jalali/termocode/internal/spawn"
)

// The event types of a listen program.
const (
	EventReady  = "ready"
	EventWake   = "wake"
	EventSpeech = "speech"
	EventError  = "error"
	// EventPartial is words while the user still talks (a streaming
	// engine); the next partial or speech replaces them.
	EventPartial = "partial"
	// EventInterrupt: the user talks over the reading; it stops.
	EventInterrupt = "interrupt"
)

// maxLine caps one line of the listen program (bytes).
const maxLine = 64 << 10

// listenGrace is how long a stopped listen program may take to end.
const listenGrace = 3 * time.Second

// Event is one line of the listen program.
type Event struct {
	Type    string `json:"type"`
	Text    string `json:"text,omitempty"`
	Message string `json:"message,omitempty"`
}

// WakeReady reports a listen program is named.
func (s Settings) WakeReady() bool { return named(s.Listen) }

// ListenArgv is the listen program with {lang} filled in.
func (s Settings) ListenArgv() []string { return s.fill(s.Listen, "") }

// Listener is a running listen program.
type Listener struct {
	events chan Event
	cancel context.CancelFunc
	errOut *capped

	mu      sync.Mutex
	stopped bool
	err     error
	lastErr string // the message of the last error event
}

// Listen starts the listen program. Events are closed when it ends.
// With s.Dir set it takes turns with a device's stream (lock_unix.go):
// while a device streams, the program is stopped (the events stay open)
// and it starts again after.
func Listen(ctx context.Context, s Settings) (*Listener, error) {
	if !s.WakeReady() {
		return nil, errors.New(`voice wake is not set up: name a "listen" program in ` + FileName)
	}
	if s.Dir == "" {
		l, _, err := runListen(ctx, s.ListenArgv(), false)
		return l, err
	}
	return listenInTurns(ctx, s.Dir, s.ListenArgv())
}

// runListen starts argv; with stdin the caller writes its input.
func runListen(ctx context.Context, argv []string, stdin bool) (*Listener, io.WriteCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := spawn.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Cancel = func() error { return terminate(cmd) }
	cmd.WaitDelay = listenGrace
	dieWithParent(cmd)
	l := &Listener{events: make(chan Event, 16), cancel: cancel, errOut: &capped{}}
	cmd.Stderr = l.errOut
	var in io.WriteCloser
	if stdin {
		w, err := cmd.StdinPipe()
		if err != nil {
			cancel()
			return nil, nil, err
		}
		in = w
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, nil, err
	}
	crash.Go("voice.Listen", func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 0, 4096), maxLine)
		for sc.Scan() {
			ev, ok := parseEvent(sc.Bytes())
			if !ok {
				continue
			}
			if ev.Type == EventError {
				l.mu.Lock()
				l.lastErr = ev.Message
				l.mu.Unlock()
			}
			select {
			case l.events <- ev:
			case <-ctx.Done(): // stopped: nobody reads any more
			}
		}
		werr := cmd.Wait()
		cancel()
		l.mu.Lock()
		if werr != nil && !l.stopped {
			msg := l.lastErr
			if msg == "" {
				msg = strings.TrimSpace(Clean(l.errOut.String()))
			}
			if msg == "" {
				msg = werr.Error()
			}
			l.err = errors.New(msg)
		}
		l.mu.Unlock()
		close(l.events)
	})
	return l, in, nil
}

// listenInTurns runs argv while no device streams (see Listen).
func listenInTurns(ctx context.Context, dir string, argv []string) (*Listener, error) {
	ctx, cancel := context.WithCancel(ctx)
	outer := &Listener{events: make(chan Event, 16), cancel: cancel, errOut: &capped{}}
	finish := func(err error) {
		outer.mu.Lock()
		if !outer.stopped && ctx.Err() == nil {
			outer.err = err
		}
		outer.mu.Unlock()
		cancel()
		close(outer.events)
	}
	// the first start is checked here, so a program that cannot start
	// is an error of Listen as before
	first, err := startTurn(ctx, dir, argv)
	if err != nil {
		cancel()
		return nil, err
	}
	crash.Go("voice.Listen turns", func() {
		t := first
		for {
			if t == nil {
				for RemoteHeld(dir) {
					select {
					case <-ctx.Done():
						finish(nil)
						return
					case <-time.After(lockPoll):
					}
				}
				var err error
				if t, err = startTurn(ctx, dir, argv); err != nil {
					finish(err)
					return
				}
				if t == nil {
					continue // a device took its turn first
				}
			}
			yielded := t.run(ctx, outer.events, dir)
			if !yielded || ctx.Err() != nil {
				finish(t.l.Err())
				return
			}
			t = nil
		}
	})
	return outer, nil
}

// turn is one run of the laptop's listen program, with the mic lock.
type turn struct {
	l   *Listener
	mic *EngineLock
}

// startTurn takes the mic lock and starts argv; nil, nil: a device
// streams now.
func startTurn(ctx context.Context, dir string, argv []string) (*turn, error) {
	mic, ok := lockMic(dir)
	if !ok {
		return nil, nil
	}
	l, _, err := runListen(ctx, argv, false)
	if err != nil {
		mic.Release()
		return nil, err
	}
	return &turn{l: l, mic: mic}, nil
}

// run forwards the events until the program ends; yielded: it was
// stopped for a device's stream.
func (t *turn) run(ctx context.Context, out chan<- Event, dir string) (yielded bool) {
	defer t.mic.Release()
	var gave atomic.Bool
	done := make(chan struct{})
	defer close(done)
	crash.Go("voice.Listen watch", func() {
		tk := time.NewTicker(lockPoll)
		defer tk.Stop()
		for {
			select {
			case <-done:
				return
			case <-tk.C:
				if RemoteHeld(dir) {
					gave.Store(true)
					t.l.Stop()
					return
				}
			}
		}
	})
	for ev := range t.l.Events() {
		select {
		case out <- ev:
		case <-ctx.Done():
		}
	}
	return gave.Load()
}

// parseEvent reads one line; ok is false for anything else.
func parseEvent(line []byte) (Event, bool) {
	var ev Event
	if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil {
		return Event{}, false
	}
	switch ev.Type {
	case EventReady, EventInterrupt:
		return Event{Type: ev.Type}, true
	case EventWake, EventSpeech, EventPartial:
		return Event{Type: ev.Type, Text: Clean(ev.Text)}, true
	case EventError:
		return Event{Type: ev.Type, Message: Clean(ev.Message)}, true
	}
	return Event{}, false
}

// Events are the program's events, closed when it ended.
func (l *Listener) Events() <-chan Event { return l.events }

// terminate asks the program to end (SIGTERM: a shell in a loop ends on
// it everywhere, unlike an interrupt); where that does not exist it is
// ended at once.
func terminate(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}

// Stop ends the program (SIGTERM, then for good after a grace).
// It is not an error.
func (l *Listener) Stop() {
	l.mu.Lock()
	l.stopped = true
	l.mu.Unlock()
	l.cancel()
}

// Err is why the program ended (nil for a clean end or Stop). Read it
// after Events is closed.
func (l *Listener) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

var (
	answerYes = map[string]bool{
		"yes": true, "yeah": true, "yep": true, "yup": true, "yes please": true, "sure": true,
		"ok": true, "okay": true, "send": true, "send it": true, "yes send": true, "yes send it": true, "yeah send it": true,
		"بله": true, "بلی": true, "آره": true, "باشه": true, "بفرست": true, "ارسال": true, "ارسال کن": true,
		"بله بفرست": true, "آره بفرست": true, "بله ارسال کن": true,
	}
	answerNo = map[string]bool{
		"no": true, "nope": true, "cancel": true, "stop": true, "dont": true, "dont send": true, "dont send it": true,
		"no cancel": true, "no thanks": true, "no dont": true, "no dont send it": true,
		"نه": true, "نخیر": true, "خیر": true, "لغو": true, "نفرست": true, "لغو کن": true,
		"نه نفرست": true, "نه لغو کن": true,
	}
)

// Answer reads a spoken answer to "Send?": yes ("yes", "بله") or no
// ("no", "نه"). Anything longer or else is neither.
func Answer(text string) (yes, no bool) {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == '\'' || r == '’' || r == '‌':
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	key := strings.Join(strings.Fields(b.String()), " ")
	key = strings.NewReplacer("ي", "ی", "ك", "ک").Replace(key)
	return answerYes[key], answerNo[key]
}
