package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/amin-jalali/termocode/internal/voice"
)

// Read aloud: the reply to a message sent by voice is also spoken with
// the "speak" program. Typed messages are not read aloud.

type fakeSpeaker struct {
	text    string
	done    chan error
	stopped bool
}

func (f *fakeSpeaker) Done() <-chan error { return f.done }
func (f *fakeSpeaker) Stop()              { f.stopped = true }

func speakModel(t *testing.T, s voice.Settings) (*Model, *[]*fakeSpeaker) {
	t.Helper()
	m, _ := wakeModel(t, s)
	var said []*fakeSpeaker
	old := aiWakeSpeak
	aiWakeSpeak = func(_ context.Context, _ voice.Settings, text string) (aiWakeSpeaker, error) {
		f := &fakeSpeaker{text: text, done: make(chan error, 1)}
		said = append(said, f)
		return f, nil
	}
	t.Cleanup(func() { aiWakeSpeak = old })
	return m, &said
}

var speakSetUp = voice.Settings{Wake: true, Listen: wakeSetUp.Listen, Speak: []string{"s2t", "speak"}}

// voiceTurn says "hi termo …", then "yes", and runs the AI turn.
func voiceTurn(t *testing.T, m *Model, words string) {
	t.Helper()
	wakeOn(t, m)
	hear(t, m, voice.Event{Type: voice.EventWake, Text: words})
	w := m.aiS().wake
	w.l.(*fakeWake).ch <- voice.Event{Type: voice.EventSpeech, Text: "yes"}
	cmd, _ := m.handleAIMsg(m.aiWakeWait()())
	driveAITurn(t, m, cmd)
	if m.ai.streaming {
		t.Fatal("still streaming")
	}
}

func TestSpeakReadsTheVoiceReply(t *testing.T) {
	m, said := speakModel(t, speakSetUp)
	voiceTurn(t, m, "list my branches")
	if len(*said) != 1 || (*said)[0].text != "You have 3 branches." {
		t.Fatalf("said %+v", *said)
	}
	// the reply is in the chat as text too
	last := m.ai.conv.Messages[len(m.ai.conv.Messages)-1]
	if !strings.Contains(last.Text, "You have 3 branches.") {
		t.Fatalf("chat %q", last.Text)
	}
}

func TestSpeakNotForTypedMessages(t *testing.T) {
	m, said := speakModel(t, speakSetUp)
	wakeOn(t, m)
	m.aiSetInput("list my branches")
	driveAITurn(t, m, m.submitAIInput())
	if len(*said) != 0 {
		t.Fatalf("a typed message was read aloud: %+v", *said)
	}
}

func TestSpeakNeedsAProgram(t *testing.T) {
	m, said := speakModel(t, wakeSetUp) // no "speak"
	voiceTurn(t, m, "list my branches")
	if len(*said) != 0 {
		t.Fatal("spoke without a speak program")
	}
}

func TestSpeakFailureShowsAToast(t *testing.T) {
	m, said := speakModel(t, speakSetUp)
	voiceTurn(t, m, "list my branches")
	sp := (*said)[0]
	sp.done <- errors.New("no voice model")
	m.handleAIMsg(m.aiSpeakWait()())
	if !strings.Contains(wakeToast(m), "no voice model") {
		t.Fatalf("toast %q", wakeToast(m))
	}
}

func TestSpeakStopsOnTheNextWake(t *testing.T) {
	m, said := speakModel(t, speakSetUp)
	voiceTurn(t, m, "list my branches")
	hear(t, m, voice.Event{Type: voice.EventWake})
	if !(*said)[0].stopped {
		t.Fatal("hi termo did not stop the reading")
	}
}

func TestSpeakStopsWhenWakeTurnsOff(t *testing.T) {
	m, said := speakModel(t, speakSetUp)
	voiceTurn(t, m, "list my branches")
	m.dispatchAIPalette(aiWakePaletteID)
	if !(*said)[0].stopped {
		t.Fatal("off did not stop the reading")
	}
}
