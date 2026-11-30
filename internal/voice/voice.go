// Package voice turns speech into text with a program the user chose
// (CMP-48). termocode records nothing itself: the program named in
// voice.json listens on the microphone and prints the words on stdout;
// this package starts it, asks it to stop, and cleans what it printed.
// The caller puts the text into an input box; nothing is sent on its own.
//
// Any local speech-to-text program works: it must print the words (plain
// text, or timestamped lines) and finish on its own after {seconds}, or
// when it gets an interrupt (Ctrl+C), printing what it heard so far.
package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/amin-jalali/termocode/internal/crash"
	"github.com/amin-jalali/termocode/internal/jsonc"
	"github.com/amin-jalali/termocode/internal/lazyre"
	"github.com/amin-jalali/termocode/internal/spawn"
)

// FileName is the settings file in termocode's config folder.
const FileName = "voice.json"

const (
	DefaultMaxSeconds = 60
	MaxMaxSeconds     = 600
	// MaxTranscript caps the text one dictation adds (runes).
	MaxTranscript = 8000
	// maxOut caps what is read from the program's stdout / stderr.
	maxOut = 256 << 10
	// stopGrace is how long a stopped program may take to print its words.
	stopGrace = 10 * time.Second
	// overrun is how long past {seconds} the program may run before it is
	// stopped for it.
	overrun = 15 * time.Second
	// transcribeWait caps the speech-to-text step of the pipeline.
	transcribeWait = 5 * time.Minute
)

// Settings is voice.json.
type Settings struct {
	// Command is the program and its arguments, run without a shell.
	// {lang} becomes Language ("auto" when empty), {seconds} the limit.
	Command []string `json:"command"`
	// Record and Transcribe are the offline pipeline (G-VOC), used when
	// Command is empty: Record writes the sound to {wav} (it stops by
	// itself after {seconds}, or on an interrupt), then Transcribe reads
	// {wav} and prints the words. The recording is deleted after.
	Record     []string `json:"record,omitempty"`
	Transcribe []string `json:"transcribe,omitempty"`
	Language   string   `json:"language,omitempty"`
	MaxSeconds int      `json:"max_seconds,omitempty"`
	// Wake turns on "hi termo" (off by default): Listen is the program
	// that listens for it and prints JSON lines (wake.go). {lang} is
	// filled in.
	Wake   bool     `json:"wake,omitempty"`
	Listen []string `json:"listen,omitempty"`
	// Speak reads the AI's reply to a spoken message aloud (speak.go):
	// the words on stdin, or as {text}; {lang} is filled in.
	Speak []string `json:"speak,omitempty"`
	// ListenStream and SpeakStream are "hi termo" on a device (the web
	// page, the phone app; stream.go): ListenStream reads raw 16 kHz mono
	// s16le PCM on stdin and prints the events of Listen; SpeakStream
	// writes raw 24 kHz mono s16le PCM on stdout. Empty: when Listen /
	// Speak run s2t, the same with --input - / --player stdout.
	ListenStream []string `json:"listen_stream,omitempty"`
	SpeakStream  []string `json:"speak_stream,omitempty"`

	// Dir is the folder voice.json was read from (Load): the laptop's
	// listen program and a device's stream take turns by lock files
	// there (lock.go). "": no turns.
	Dir string `json:"-"`
}

// ConfigDir is termocode's config folder, where voice.json is
// ($XDG_CONFIG_HOME/termocode, else ~/.config/termocode), as the UI
// process reads it.
func ConfigDir() (string, error) {
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, "termocode"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "termocode"), nil
}

// Load reads dir/voice.json (comments allowed). A missing file is not an
// error: the settings are then not set up.
func Load(dir string) (Settings, error) {
	var s Settings
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(jsonc.Strip(b), &s); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", FileName, err)
	}
	s.Dir = dir
	return s, nil
}

// Configured reports whether a program is named.
func (s Settings) Configured() bool {
	return named(s.Command) || s.pipeline()
}

// pipeline reports a recorder and a transcriber with no Command.
func (s Settings) pipeline() bool {
	return !named(s.Command) && named(s.Record) && named(s.Transcribe)
}

func named(argv []string) bool { return len(argv) > 0 && strings.TrimSpace(argv[0]) != "" }

// Show is what the card shows: the command, or both pipeline commands.
func (s Settings) Show() string {
	if s.pipeline() {
		const wav = "<recording>.wav"
		return strings.Join(s.fill(s.Record, wav), " ") + "  →  " + strings.Join(s.fill(s.Transcribe, wav), " ")
	}
	return strings.Join(s.Argv(), " ")
}

// Seconds is the recording limit.
func (s Settings) Seconds() int {
	switch {
	case s.MaxSeconds <= 0:
		return DefaultMaxSeconds
	case s.MaxSeconds > MaxMaxSeconds:
		return MaxMaxSeconds
	}
	return s.MaxSeconds
}

// Argv is the command with its placeholders filled in.
func (s Settings) Argv() []string { return s.fill(s.Command, "") }

// fill puts {lang}, {seconds} and {wav} into argv.
func (s Settings) fill(argv []string, wav string) []string {
	lang := strings.TrimSpace(s.Language)
	if lang == "" {
		lang = "auto"
	}
	r := strings.NewReplacer("{lang}", lang, "{seconds}", strconv.Itoa(s.Seconds()), "{wav}", wav)
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = r.Replace(a)
	}
	return out
}

// DefaultBody is the voice.json a first "Open voice.json" writes. Its
// command is empty, so nothing runs until the user names a program.
func DefaultBody() string {
	return `{
  // Voice input (AI: Dictate into Chat…). Name a local speech-to-text
  // program that listens on the microphone and prints the words. It runs
  // without a shell; {seconds} and {lang} are filled in. It should stop
  // by itself after {seconds}, or on Ctrl+C (interrupt), and print what
  // it heard. Example: ["my-dictate", "--seconds", "{seconds}", "--language", "{lang}"]
  // Or, offline in two steps: a recorder writes {wav}, then a local
  // speech-to-text program reads it (used while "command" is empty):
  //   "record": ["arecord", "-q", "-f", "S16_LE", "-r", "16000", "-c", "1", "-d", "{seconds}", "{wav}"],
  //   "transcribe": ["whisper-cli", "-nt", "-l", "{lang}", "-m", "/path/to/ggml-base.bin", "-f", "{wav}"],
  "command": [],
  "language": "",
  "max_seconds": 60,
  // "hi termo": with "wake": true termocode starts "listen" (or use AI:
  // Voice Wake). It listens on the microphone, waits for "hi termo" and
  // prints one JSON line per event. The words go into the chat input and
  // termocode asks "Send?": say "yes" (بله) or press Enter to send.
  // Example (the offline s2t tool):
  //   "listen": ["/path/to/s2t/.venv/bin/s2t", "listen", "--lang", "{lang}"],
  "wake": false,
  "listen": [],
  // The reply to a spoken message is also read aloud by "speak": it gets
  // the words on stdin (or as {text}). No sound file is kept. Examples:
  //   "speak": ["/path/to/s2t/.venv/bin/s2t", "speak", "--lang", "{lang}"],
  //   "speak": ["spd-say", "--wait", "{text}"],
  "speak": []
  // "hi termo" on the web page or the phone app uses the same engine:
  // the phone sends its microphone here. With s2t above nothing more is
  // needed (s2t listen --input -, s2t speak --player stdout). Another
  // program can be named: "listen_stream" reads raw 16 kHz mono 16-bit
  // sound on stdin; "speak_stream" writes raw 24 kHz mono 16-bit sound.
}
`
}

var (
	stampRe  = lazyre.New(`\[\d{1,2}:\d{2}(?::\d{2})?(?:[.,]\d+)?\s*-->\s*\d{1,2}:\d{2}(?::\d{2})?(?:[.,]\d+)?\]`)
	markerRe = lazyre.New(`(?i)\[(?:blank_audio|silence|music|noise|inaudible|no speech)\]|\((?:silence|music|noise|inaudible)\)`)
	ansiRe   = lazyre.New(`\x1b\[[0-9;?]*[A-Za-z]`)
)

// Clean turns what the program printed into one paragraph of words:
// timestamps, silence markers, terminal colours and control characters
// go; spaces fold; the text is capped at MaxTranscript runes.
func Clean(out string) string {
	out = ansiRe.ReplaceAllString(out, "")
	out = stampRe.ReplaceAllString(out, " ")
	out = markerRe.ReplaceAllString(out, " ")
	var b strings.Builder
	for _, r := range out {
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		b.WriteRune(r)
	}
	text := strings.Join(strings.Fields(b.String()), " ")
	if rs := []rune(text); len(rs) > MaxTranscript {
		text = strings.TrimSpace(string(rs[:MaxTranscript]))
	}
	return text
}

// Result is how a dictation ended.
type Result struct {
	Text     string // the cleaned words ("" when canceled)
	Err      error
	Canceled bool // Cancel: the words were thrown away
}

// Session is one running dictation.
type Session struct {
	cmd    *exec.Cmd
	out    *capped
	errOut *capped
	done   chan struct{}
	ctx    context.Context
	res    Result

	mu       sync.Mutex
	canceled bool
	stopped  bool
	cancel   context.CancelFunc

	// The pipeline (G-VOC): the recording and the transcriber's argv.
	wav        string
	transcribe []string
	tcancel    context.CancelFunc // ends the transcriber (nil until it runs)
}

// Start runs the program. It stops by itself after Seconds plus a short
// overrun, or when ctx ends.
func Start(ctx context.Context, s Settings) (*Session, error) {
	if !s.Configured() {
		return nil, errors.New("voice input is not set up: name a program in " + FileName)
	}
	argv := s.Argv()
	var wav string
	if s.pipeline() {
		dir, err := os.MkdirTemp("", "tc-voice-")
		if err != nil {
			return nil, err
		}
		wav = filepath.Join(dir, "recording.wav")
		argv = s.fill(s.Record, wav)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.Seconds())*time.Second+overrun)
	cmd := spawn.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Cancel = func() error { return interrupt(cmd) }
	cmd.WaitDelay = stopGrace
	x := &Session{cmd: cmd, out: &capped{}, errOut: &capped{}, done: make(chan struct{}), ctx: ctx, cancel: cancel}
	if wav != "" {
		x.wav, x.transcribe = wav, s.fill(s.Transcribe, wav)
	}
	cmd.Stdout, cmd.Stderr = x.out, x.errOut
	if err := cmd.Start(); err != nil {
		cancel()
		x.removeWav()
		return nil, err
	}
	crash.Go("voice.Start", func() { x.wait() })
	return x, nil
}

func (x *Session) wait() {
	err := x.cmd.Wait()
	timedOut := errors.Is(x.ctx.Err(), context.DeadlineExceeded)
	x.cancel()
	x.mu.Lock()
	canceled, stopped := x.canceled, x.stopped || timedOut
	x.mu.Unlock()
	if x.wav != "" {
		x.res = x.afterRecording(err, canceled, stopped)
		x.removeWav()
		close(x.done)
		return
	}
	switch {
	case canceled:
		x.res = Result{Canceled: true}
	case err != nil && !(stopped && x.out.Len() > 0):
		msg := strings.TrimSpace(Clean(x.errOut.String()))
		if msg == "" {
			msg = err.Error()
		}
		x.res = Result{Err: errors.New(msg)}
	default:
		x.res = Result{Text: Clean(x.out.String())}
	}
	close(x.done)
}

// afterRecording runs the transcriber on the recording.
func (x *Session) afterRecording(recErr error, canceled, stopped bool) Result {
	if canceled {
		return Result{Canceled: true}
	}
	fi, statErr := os.Stat(x.wav)
	if statErr != nil || fi.Size() == 0 || (recErr != nil && !stopped) {
		msg := strings.TrimSpace(Clean(x.errOut.String()))
		switch {
		case msg != "":
		case recErr != nil:
			msg = recErr.Error()
		default:
			msg = "the recorder saved nothing"
		}
		return Result{Err: errors.New(msg)}
	}
	x.mu.Lock()
	if x.canceled {
		x.mu.Unlock()
		return Result{Canceled: true}
	}
	tctx, tcancel := context.WithTimeout(context.Background(), transcribeWait)
	x.tcancel = tcancel
	x.mu.Unlock()
	defer tcancel()
	out, errOut := &capped{}, &capped{}
	cmd := spawn.CommandContext(tctx, x.transcribe[0], x.transcribe[1:]...)
	cmd.Stdout, cmd.Stderr = out, errOut
	cmd.WaitDelay = stopGrace
	err := cmd.Run()
	x.mu.Lock()
	canceled = x.canceled
	x.mu.Unlock()
	switch {
	case canceled:
		return Result{Canceled: true}
	case err != nil:
		msg := strings.TrimSpace(Clean(errOut.String()))
		if msg == "" {
			msg = err.Error()
		}
		return Result{Err: errors.New(msg)}
	}
	return Result{Text: Clean(out.String())}
}

// transcribing reports a running transcriber (tests).
func (x *Session) transcribing() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.tcancel != nil
}

// removeWav deletes the recording and its folder.
func (x *Session) removeWav() {
	if x.wav != "" {
		_ = os.RemoveAll(filepath.Dir(x.wav))
	}
}

// Stop asks the program to finish and print what it heard: an
// interrupt (ended at once where there is none), and ended for good when
// it is still running stopGrace later.
func (x *Session) Stop() {
	x.mu.Lock()
	x.stopped = true
	x.mu.Unlock()
	x.cancel() // cmd.Cancel interrupts; WaitDelay ends it after stopGrace
}

// Cancel ends the program; its words are thrown away.
func (x *Session) Cancel() {
	x.mu.Lock()
	x.canceled = true
	if x.tcancel != nil {
		x.tcancel()
	}
	x.mu.Unlock()
	if x.cmd.Process != nil {
		_ = x.cmd.Process.Kill()
	}
	x.cancel()
}

// Wait blocks until the program ended.
func (x *Session) Wait() Result {
	<-x.done
	return x.res
}

// interrupt sends Ctrl+C to the program; where that does not exist
// (Windows) it is ended.
func interrupt(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}

// capped is a safe buffer that keeps the first maxOut bytes.
type capped struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := maxOut - c.b.Len(); room > 0 {
		if len(p) > room {
			c.b.Write(p[:room])
		} else {
			c.b.Write(p)
		}
	}
	return len(p), nil
}

func (c *capped) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.String()
}

func (c *capped) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.Len()
}
