package app

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/amin-jalali/termocode/internal/ai"
	"github.com/amin-jalali/termocode/internal/toast"
	"github.com/amin-jalali/termocode/internal/voice"
)

// Read aloud: the AI's reply to a message sent by voice ("hi termo",
// then yes) shows in the chat and is also read aloud by the "speak"
// program of voice.json. Typed messages are never read aloud. The next
// "hi termo", or turning voice wake off, stops the reading.

// aiWakeSpeaker is one reading (*voice.Speaker).
type aiWakeSpeaker interface {
	Done() <-chan error
	Stop()
}

// aiWakeSpeak starts a reading; tests replace it.
var aiWakeSpeak = func(ctx context.Context, s voice.Settings, text string) (aiWakeSpeaker, error) {
	return voice.Speak(ctx, s, text)
}

type aiSpeaking struct {
	id uint64
	sp aiWakeSpeaker
}

type aiSpeakDoneMsg struct {
	id  uint64
	err error
}

var aiSpeakSeq uint64

// aiWakeAfterTurn reads the reply aloud when the turn was sent by voice.
func (m *Model) aiWakeAfterTurn() tea.Cmd {
	s := m.aiS()
	if !s.wakeSpeak {
		return nil
	}
	s.wakeSpeak = false
	n := len(s.conv.Messages)
	if n == 0 || s.conv.Messages[n-1].Role != ai.StoredAssistant {
		return nil
	}
	text := voice.SpokenText(s.conv.Messages[n-1].Text)
	if strings.TrimSpace(text) == "" {
		return nil
	}
	set, err := aiDictateLoad()
	if err != nil || !set.SpeakReady() {
		return nil
	}
	m.stopAISpeak()
	sp, err := aiWakeSpeak(context.Background(), set, text)
	if err != nil {
		var c tea.Cmd
		m.toast, c = m.toast.PushDetail(toast.Warn, "Read aloud did not start", err.Error())
		return c
	}
	aiSpeakSeq++
	s.speaking = &aiSpeaking{id: aiSpeakSeq, sp: sp}
	return m.aiSpeakWait()
}

// aiSpeakWait waits for the reading to end.
func (m *Model) aiSpeakWait() tea.Cmd {
	r := m.aiS().speaking
	if r == nil {
		return nil
	}
	id, sp := r.id, r.sp
	return func() tea.Msg { return aiSpeakDoneMsg{id: id, err: <-sp.Done()} }
}

func (m *Model) onAISpeakDone(msg aiSpeakDoneMsg) tea.Cmd {
	s := m.aiS()
	if s.speaking == nil || s.speaking.id != msg.id {
		return nil
	}
	s.speaking = nil
	if msg.err == nil {
		return nil
	}
	var c tea.Cmd
	m.toast, c = m.toast.PushDetail(toast.Warn, "Read aloud failed", msg.err.Error())
	return c
}

// stopAISpeak ends a reading.
func (m *Model) stopAISpeak() {
	s := m.aiS()
	if s.speaking != nil {
		s.speaking.sp.Stop()
		s.speaking = nil
	}
}
