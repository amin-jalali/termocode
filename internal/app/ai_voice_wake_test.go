package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/amin-jalali/termocode/internal/ai"
	"github.com/amin-jalali/termocode/internal/statusbar"
	"github.com/amin-jalali/termocode/internal/theme"
	"github.com/amin-jalali/termocode/internal/voice"
)

// Voice wake: the user says "hi termo" and then what they want. The
// words go into the chat input and a Send? card asks; only a spoken
// "yes" / "بله" or Enter sends. "no" / "نه" or Esc keeps the words.

// fakeWake stands in for the listen program.
type fakeWake struct {
	ch      chan voice.Event
	stopped bool
	err     error
}

func (f *fakeWake) Events() <-chan voice.Event { return f.ch }
func (f *fakeWake) Stop()                      { f.stopped = true }
func (f *fakeWake) Err() error                 { return f.err }

var wakeSetUp = voice.Settings{Wake: true, Listen: []string{"s2t", "listen", "--lang", "{lang}"}}

// wakeModel is a chat with a fake AI and a fake listen program.
func wakeModel(t *testing.T, s voice.Settings) (*Model, *[]*fakeWake) {
	t.Helper()
	m := aiTestModel(t)
	m.ai.provider = fakeAIProvider{reply: "You have 3 branches."}
	var started []*fakeWake
	oldLoad, oldListen, oldNow := aiDictateLoad, aiWakeListen, aiWakeNow
	aiDictateLoad = func() (voice.Settings, error) { return s, nil }
	aiWakeListen = func(_ context.Context, _ voice.Settings) (aiWakeListener, error) {
		f := &fakeWake{ch: make(chan voice.Event, 8)}
		started = append(started, f)
		return f, nil
	}
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	aiWakeNow = func() time.Time { return now }
	t.Cleanup(func() { aiDictateLoad, aiWakeListen, aiWakeNow = oldLoad, oldListen, oldNow })
	return &m, &started
}

// hear hands the model one event from the listen program.
func hear(t *testing.T, m *Model, ev voice.Event) {
	t.Helper()
	w := m.aiS().wake
	if w == nil {
		t.Fatal("not listening")
	}
	w.l.(*fakeWake).ch <- ev
	msg := m.aiWakeWait()()
	if _, ok := m.handleAIMsg(msg); !ok {
		t.Fatalf("message %T not routed", msg)
	}
}

func wakeOn(t *testing.T, m *Model) *fakeWake {
	t.Helper()
	m.dispatchAIPalette(aiWakePaletteID)
	w := m.aiS().wake
	if w == nil {
		t.Fatal("wake did not turn on")
	}
	return w.l.(*fakeWake)
}

func sent(m *Model) bool {
	for _, msg := range m.ai.conv.Messages {
		if msg.Role == ai.StoredUser {
			return true
		}
	}
	return m.ai.streaming
}

func TestWakeIsOffUntilTurnedOn(t *testing.T) {
	m, started := wakeModel(t, voice.Settings{Listen: wakeSetUp.Listen})
	m.handleAIMsg(m.aiWakeBootCmd()())
	if len(*started) != 0 || m.aiS().wake != nil {
		t.Fatal("wake started while voice.json has it off")
	}
	if wakeMark(m) != "" {
		t.Fatal("a listening mark without listening")
	}
}

func TestWakeStartsAtBootWhenOn(t *testing.T) {
	m, started := wakeModel(t, wakeSetUp)
	msg := m.aiWakeBootCmd()()
	m.handleAIMsg(msg)
	if len(*started) != 1 || m.aiS().wake == nil {
		t.Fatal("wake: true did not start the listen program")
	}
	if !strings.Contains(wakeMark(m), "hi termo") {
		t.Fatalf("mark %q", wakeMark(m))
	}
}

func TestWakeNotSetUpOffersTheConfig(t *testing.T) {
	m, started := wakeModel(t, voice.Settings{})
	m.dispatchAIPalette(aiWakePaletteID)
	if len(*started) != 0 || !m.confirmOpen || m.confirmKind != confirmKindAIDictateSetup {
		t.Fatal("no set-up card")
	}
}

func TestWakePutsWordsInTheInputAndAsks(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	wakeOn(t, m)
	hear(t, m, voice.Event{Type: voice.EventReady})
	hear(t, m, voice.Event{Type: voice.EventWake, Text: "list my branches"})
	if got := string(m.ai.input); got != "list my branches" {
		t.Fatalf("input %q", got)
	}
	if !m.confirmOpen || m.confirmKind != confirmKindAIWakeAsk {
		t.Fatal("no Send? card")
	}
	if b := m.confirm.Buttons(); len(b) != 2 || b[0].ID != "send" || b[1].ID != "keep" {
		t.Fatalf("buttons %+v", b)
	}
	if sent(m) {
		t.Fatal("sent without a yes")
	}
}

func TestWakeSpokenYesSends(t *testing.T) {
	for _, yes := range []string{"yes", "Yes.", "بله"} {
		m, _ := wakeModel(t, wakeSetUp)
		wakeOn(t, m)
		hear(t, m, voice.Event{Type: voice.EventWake, Text: "list my branches"})
		hear(t, m, voice.Event{Type: voice.EventSpeech, Text: yes})
		if !sent(m) {
			t.Fatalf("%q did not send", yes)
		}
		if m.confirmOpen && m.confirmKind == confirmKindAIWakeAsk {
			t.Fatalf("%q: the card stays", yes)
		}
		if len(m.ai.input) != 0 {
			t.Fatalf("%q: input %q", yes, string(m.ai.input))
		}
	}
}

func TestWakeSpokenNoKeepsTheWords(t *testing.T) {
	for _, no := range []string{"no", "No!", "نه"} {
		m, _ := wakeModel(t, wakeSetUp)
		wakeOn(t, m)
		hear(t, m, voice.Event{Type: voice.EventWake, Text: "delete the branch"})
		hear(t, m, voice.Event{Type: voice.EventSpeech, Text: no})
		if sent(m) {
			t.Fatalf("%q sent", no)
		}
		if m.confirmOpen && m.confirmKind == confirmKindAIWakeAsk {
			t.Fatalf("%q: the card stays", no)
		}
		if got := string(m.ai.input); got != "delete the branch" {
			t.Fatalf("%q: input %q", no, got)
		}
		// a later yes does not send what was canceled
		hear(t, m, voice.Event{Type: voice.EventSpeech, Text: "yes"})
		if sent(m) {
			t.Fatal("a yes after no sent")
		}
	}
}

func TestWakeEnterSendsAndEscKeeps(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	wakeOn(t, m)
	hear(t, m, voice.Event{Type: voice.EventWake, Text: "run the tests"})
	m.confirmOpen = false
	m.onAIConfirmClosed() // Esc
	if sent(m) || string(m.ai.input) != "run the tests" {
		t.Fatalf("Esc: sent %v, input %q", sent(m), string(m.ai.input))
	}

	m2, _ := wakeModel(t, wakeSetUp)
	wakeOn(t, m2)
	hear(t, m2, voice.Event{Type: voice.EventWake, Text: "run the tests"})
	if m2.confirm.Buttons()[0].Style != "primary" {
		t.Fatal("Enter must press Send")
	}
	m2.confirmOpen = false
	m2.handleConfirmSelect("send") // Enter on the focused Send
	if !sent(m2) {
		t.Fatal("Enter did not send")
	}
}

func TestWakeOtherSpeechNeverSends(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	wakeOn(t, m)
	hear(t, m, voice.Event{Type: voice.EventSpeech, Text: "yes"}) // no question asked
	if sent(m) || m.confirmOpen || len(m.ai.input) != 0 {
		t.Fatal("speech without the wake word did something")
	}
	hear(t, m, voice.Event{Type: voice.EventWake, Text: "show the diff"})
	hear(t, m, voice.Event{Type: voice.EventSpeech, Text: "what time is it"})
	if sent(m) {
		t.Fatal("not a yes, but sent")
	}
	if !m.confirmOpen || m.confirmKind != confirmKindAIWakeAsk {
		t.Fatal("the card must still ask")
	}
}

func TestWakeBareThenCommand(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	wakeOn(t, m)
	hear(t, m, voice.Event{Type: voice.EventWake})
	if !strings.Contains(wakeMark(m), "Listening") {
		t.Fatalf("mark %q", wakeMark(m))
	}
	hear(t, m, voice.Event{Type: voice.EventSpeech, Text: "list my branches"})
	if string(m.ai.input) != "list my branches" || m.confirmKind != confirmKindAIWakeAsk || !m.confirmOpen {
		t.Fatalf("input %q", string(m.ai.input))
	}
	if sent(m) {
		t.Fatal("sent without a yes")
	}
}

func TestWakeBareTimesOut(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	wakeOn(t, m)
	hear(t, m, voice.Event{Type: voice.EventWake})
	later := aiWakeNow().Add(aiWakeCommandWait + time.Second)
	aiWakeNow = func() time.Time { return later }
	hear(t, m, voice.Event{Type: voice.EventSpeech, Text: "list my branches"})
	if len(m.ai.input) != 0 || m.confirmOpen {
		t.Fatal("speech long after hi termo was taken")
	}
}

// The listen program sends the wake at once and the words only when the
// speech ends: "hi termo", a pause, then a long command still counts.
func TestWakeBareThenLongCommandStillTaken(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	wakeOn(t, m)
	hear(t, m, voice.Event{Type: voice.EventWake})
	later := aiWakeNow().Add(30 * time.Second) // a 10 s pause, then 20 s of words
	aiWakeNow = func() time.Time { return later }
	hear(t, m, voice.Event{Type: voice.EventSpeech, Text: "list my branches and then show the diff of the last commit"})
	if !m.confirmOpen || m.confirmKind != confirmKindAIWakeAsk {
		t.Fatal("the words after a pause and a long command were dropped")
	}
}

func TestWakeOffStopsTheProgram(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	f := wakeOn(t, m)
	m.dispatchAIPalette(aiWakePaletteID)
	if !f.stopped || m.aiS().wake != nil {
		t.Fatal("off did not stop the listen program")
	}
	if wakeMark(m) != "" {
		t.Fatal("the mark stays")
	}
}

func TestWakeCrashShowsAnError(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	f := wakeOn(t, m)
	f.err = errors.New("no microphone found")
	close(f.ch)
	m.handleAIMsg(m.aiWakeWait()())
	if m.aiS().wake != nil || wakeMark(m) != "" {
		t.Fatal("still listening after a crash")
	}
	if m.toast.Empty() || !strings.Contains(wakeToast(m), "no microphone found") {
		t.Fatalf("toast %q", wakeToast(m))
	}
}

func TestWakeErrorEventShowsIt(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	wakeOn(t, m)
	hear(t, m, voice.Event{Type: voice.EventError, Message: "model small not in the cache"})
	if !strings.Contains(wakeToast(m), "model small not in the cache") {
		t.Fatalf("toast %q", wakeToast(m))
	}
}

func TestWakeOldProgramIsIgnored(t *testing.T) {
	m, _ := wakeModel(t, wakeSetUp)
	f := wakeOn(t, m)
	old := m.aiWakeWait()
	m.dispatchAIPalette(aiWakePaletteID) // off
	wakeOn(t, m)                         // on again: a new program
	f.ch <- voice.Event{Type: voice.EventWake, Text: "old words"}
	m.handleAIMsg(old())
	if len(m.ai.input) != 0 || m.confirmOpen {
		t.Fatal("an event of the stopped program was used")
	}
}

func TestWakeIsNeverAnAIAction(t *testing.T) {
	p, ok := aiActionPolicies[aiWakePaletteID]
	if !ok || p.Gate != aiGateNever {
		t.Fatalf("policy %+v", p)
	}
}

func TestWakeTemplateHasTheSettings(t *testing.T) {
	m, _ := wakeModel(t, voice.Settings{})
	m.dispatchAIPalette(aiWakePaletteID)
	m.confirmOpen = false
	m.handleAIConfirm("config")
	dir, _ := configDir()
	b, err := os.ReadFile(filepath.Join(dir, voice.FileName))
	if err != nil || !strings.Contains(string(b), `"listen"`) || !strings.Contains(string(b), `"wake"`) {
		t.Fatalf("voice.json %q %v", b, err)
	}
}

func wakeToast(m *Model) string { return ansi.Strip(strings.Join(m.toast.View(120, 40), "\n")) }

// wakeMark is the plain text of the status bar's listening mark.
func wakeMark(m *Model) string {
	for _, it := range m.statusState().Ext {
		if p := ansi.Strip(it); strings.Contains(p, "hi termo") || strings.Contains(p, "Listening") {
			return p
		}
	}
	return ""
}

// Goldens: the status bar with the mark, and the Send? card at 80x24.
func TestWakeGoldens(t *testing.T) {
	statsIcons(t, theme.IconModeASCII)
	m, _ := wakeModel(t, wakeSetUp)
	m.w, m.h = 80, 24
	wakeOn(t, m)
	hear(t, m, voice.Event{Type: voice.EventReady})
	st := m.statusState()
	bar := statusbar.New()
	bar.SetWidth(120)
	idle := ansi.Strip(bar.View(statusbar.State{Ext: st.Ext, Project: "termocode"}))
	hear(t, m, voice.Event{Type: voice.EventWake})
	st = m.statusState()
	heard := ansi.Strip(bar.View(statusbar.State{Ext: st.Ext, Project: "termocode"}))
	hear(t, m, voice.Event{Type: voice.EventSpeech, Text: "list my branches"})
	card := ansi.Strip(m.confirm.Box())
	got := idle + "\n" + heard + "\n" + card + "\n"
	golden := filepath.Join("testdata", "voice_wake.golden")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("no golden %s: %v", golden, err)
	}
	if string(want) != got {
		t.Errorf("screen changed.\n--- want\n%s\n--- got\n%s", want, got)
	}
}
