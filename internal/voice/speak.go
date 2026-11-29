package voice

// Read aloud: the "speak" program in voice.json gets the words of an AI
// reply and plays them (for example s2t speak with Piper, or spd-say).
// The words go on stdin, or in place of {text}; {lang} is filled in.
// termocode writes no sound file; the program should not either.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/amin-jalali/termocode/internal/crash"
	"github.com/amin-jalali/termocode/internal/lazyre"
	"github.com/amin-jalali/termocode/internal/spawn"
)

// MaxSpoken caps the words read aloud (runes).
const MaxSpoken = 1200

// speakWait caps one reading.
const speakWait = 5 * time.Minute

// SpeakReady reports a speak program is named.
func (s Settings) SpeakReady() bool { return named(s.Speak) }

// Speaker is one reading.
type Speaker struct {
	done   chan error
	cancel context.CancelFunc

	mu      sync.Mutex
	stopped bool
}

// Speak starts the speak program with text.
func Speak(ctx context.Context, s Settings, text string) (*Speaker, error) {
	if !s.SpeakReady() {
		return nil, errors.New(`read aloud is not set up: name a "speak" program in ` + FileName)
	}
	argv := s.fill(s.Speak, "")
	stdin := !slices.ContainsFunc(argv, func(a string) bool { return strings.Contains(a, "{text}") })
	arg := text
	if strings.HasPrefix(arg, "-") {
		arg = " " + arg // never read as an option of the program
	}
	for i, a := range argv {
		argv[i] = strings.ReplaceAll(a, "{text}", arg)
	}
	ctx, cancel := context.WithTimeout(ctx, speakWait)
	cmd := spawn.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Cancel = func() error { return interrupt(cmd) }
	cmd.WaitDelay = 2 * time.Second
	dieWithParent(cmd)
	if stdin {
		cmd.Stdin = strings.NewReader(text)
	}
	errOut := &capped{}
	cmd.Stderr = errOut
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	sp := &Speaker{done: make(chan error, 1), cancel: cancel}
	crash.Go("voice.Speak", func() {
		err := cmd.Wait()
		cancel()
		sp.mu.Lock()
		stopped := sp.stopped
		sp.mu.Unlock()
		if err != nil && !stopped {
			msg := strings.TrimSpace(Clean(errOut.String()))
			if msg == "" {
				msg = err.Error()
			}
			err = errors.New(msg)
		} else {
			err = nil
		}
		sp.done <- err
	})
	return sp, nil
}

// Done gets nil when the reading ended (or was stopped), else why it
// failed.
func (sp *Speaker) Done() <-chan error { return sp.done }

// Stop ends the reading.
func (sp *Speaker) Stop() {
	sp.mu.Lock()
	sp.stopped = true
	sp.mu.Unlock()
	sp.cancel()
}

var (
	spokenLinkRe  = lazyre.New(`\[([^\]]*)\]\([^)]*\)`)
	spokenURLRe   = lazyre.New(`https?://\S+`)
	spokenListRe  = lazyre.New(`^(?:[-*+]|\d+[.)])\s+`)
	spokenTableRe = lazyre.New(`^\|?[\s:|-]*-[\s:|-]*\|?$`)
	spokenMarkRe  = lazyre.New("\\*\\*|__|~~|`|\\*")
)

// SpokenText turns a markdown reply into words to read aloud: code
// blocks become "(code)", links their text, markup goes, each line ends
// as a sentence. It is capped at MaxSpoken runes, at a sentence end.
func SpokenText(md string) string {
	var parts []string
	inCode := false
	for _, line := range strings.Split(md, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			if !inCode {
				parts = append(parts, "(code)")
			}
			inCode = !inCode
			continue
		}
		if inCode || t == "" || spokenTableRe.MatchString(t) {
			continue
		}
		if strings.HasPrefix(t, "|") {
			t = strings.Join(strings.Fields(strings.ReplaceAll(t, "|", " ")), " ")
		}
		t = strings.TrimSpace(strings.TrimLeft(t, "#>"))
		t = spokenListRe.ReplaceAllString(t, "")
		t = spokenLinkRe.ReplaceAllString(t, "$1")
		t = spokenURLRe.ReplaceAllString(t, "link")
		t = spokenMarkRe.ReplaceAllString(t, "")
		t = strings.Join(strings.Fields(t), " ")
		if t == "" {
			continue
		}
		if !strings.ContainsRune(".!?:;,،؟…", []rune(t)[len([]rune(t))-1]) {
			t += "."
		}
		parts = append(parts, t)
	}
	out := strings.Join(parts, " ")
	rs := []rune(out)
	if len(rs) <= MaxSpoken {
		return out
	}
	cut := string(rs[:MaxSpoken])
	if i := strings.LastIndexAny(cut, ".!?؟"); i > 0 {
		return cut[:i+1]
	}
	return strings.TrimSpace(cut)
}
