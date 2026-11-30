package app

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/amin-jalali/termocode/internal/confirm"
	"github.com/amin-jalali/termocode/internal/theme"
	"github.com/amin-jalali/termocode/internal/toast"
	"github.com/amin-jalali/termocode/internal/voice"
)

// Voice wake ("hi termo"): off by default. With "wake": true in
// voice.json (or AI: Voice Wake) termocode runs the "listen" program,
// which listens on the microphone and prints what it heard as JSON
// lines (voice/wake.go). After "hi termo" the words go into the chat
// input and a Send? card asks. Only a spoken "yes" / "بله", or Enter on
// the card, sends; "no" / "نه" or Esc keeps the words in the input.
// Risky AI actions keep their own cards. While it listens, the status
// bar shows a small mark. The AI can never turn it on.

const (
	aiWakePaletteID                      = "ai-voice-wake"
	confirmKindAIWakeAsk confirmKindEnum = 4851 // Send? (spoken yes / Enter)
	// aiWakeCommandWait is how long after a bare "hi termo" the next
	// speech is taken as the words. The listen program sends the wake at
	// once and the words when the speech ends: it waits up to 10 s for
	// them to start and takes up to 20 s of them.
	aiWakeCommandWait = 35 * time.Second
)

// aiWakeListener is a running listen program (*voice.Listener).
type aiWakeListener interface {
	Events() <-chan voice.Event
	Stop()
	Err() error
}

// Tests replace these.
var (
	aiWakeListen = func(ctx context.Context, s voice.Settings) (aiWakeListener, error) {
		return voice.Listen(ctx, s)
	}
	aiWakeNow = time.Now
)

type aiWakePhase int

const (
	aiWakeIdle    aiWakePhase = iota // waiting for "hi termo"
	aiWakeCommand                    // heard a bare "hi termo": the next speech is the words
	aiWakeAsking                     // the Send? card asks
)

// aiWake is the running voice wake.
type aiWake struct {
	id    uint64
	l     aiWakeListener
	ready bool
	phase aiWakePhase
	until time.Time // aiWakeCommand ends then
}

type aiWakeBootMsg struct{ on bool }

type aiWakeEventMsg struct {
	id uint64
	ev voice.Event
	ok bool // false: the program ended
	l  aiWakeListener
}

var aiWakeSeq uint64

// aiWakeBootCmd starts voice wake at launch when voice.json turns it on.
func (m Model) aiWakeBootCmd() tea.Cmd {
	return func() tea.Msg {
		s, err := aiDictateLoad()
		return aiWakeBootMsg{on: err == nil && s.Wake && s.WakeReady()}
	}
}

// toggleAIWake is AI: Voice Wake.
func (m *Model) toggleAIWake() tea.Cmd {
	s := m.aiS()
	if s.wake != nil {
		m.stopAIWake()
		return m.aiInfo("Voice wake is off")
	}
	set, err := aiDictateLoad()
	if err != nil {
		return m.aiToastErr("Voice wake", err)
	}
	if !set.WakeReady() {
		m.confirm = confirm.New(aiSpark()+" Voice wake is not set up",
			"Name a \"listen\" program in "+voice.FileName+": it listens on the microphone for \"hi termo\" and prints the words. "+
				"They go into the chat input; termocode asks \"Send?\" and sends only after you say yes or press Enter.",
			[]confirm.Button{
				{ID: "close", Title: "Close", Style: confirm.StylePrimary},
				{ID: "config", Title: "Open " + voice.FileName},
			}).WithWideText()
		m.confirm.SetSize(m.w, m.h)
		m.confirmOpen = true
		m.confirmKind = confirmKindAIDictateSetup
		return nil
	}
	return m.startAIWake(set)
}

func (m *Model) startAIWake(set voice.Settings) tea.Cmd {
	s := m.aiS()
	if s.wake != nil {
		return nil
	}
	l, err := aiWakeListen(context.Background(), set)
	if err != nil {
		var c tea.Cmd
		m.toast, c = m.toast.PushDetail(toast.Warn, "Voice wake did not start", err.Error())
		return c
	}
	aiWakeSeq++
	s.wake = &aiWake{id: aiWakeSeq, l: l}
	return tea.Batch(m.aiWakeWait(), m.aiInfo("Voice wake is on: say \"hi termo\", then what you want"))
}

// stopAIWake ends the listen program.
func (m *Model) stopAIWake() {
	s := m.aiS()
	if s.wake == nil {
		return
	}
	s.wake.l.Stop()
	s.wake = nil
	m.stopAISpeak()
}

// aiWakeWait waits for the next event of the running program.
func (m *Model) aiWakeWait() tea.Cmd {
	w := m.aiS().wake
	if w == nil {
		return nil
	}
	id, l := w.id, w.l
	return func() tea.Msg {
		ev, ok := <-l.Events()
		return aiWakeEventMsg{id: id, ev: ev, ok: ok, l: l}
	}
}

// onAIWakeEvent handles one event; an event of an old program is
// dropped.
func (m *Model) onAIWakeEvent(msg aiWakeEventMsg) tea.Cmd {
	s := m.aiS()
	w := s.wake
	if w == nil || w.id != msg.id {
		return nil
	}
	if !msg.ok {
		s.wake = nil
		why := "the listen program ended"
		if err := msg.l.Err(); err != nil {
			why = err.Error()
		}
		var c tea.Cmd
		m.toast, c = m.toast.PushDetail(toast.Warn, "Voice wake stopped", why)
		return c
	}
	next := m.aiWakeWait()
	ev := msg.ev
	switch ev.Type {
	case voice.EventReady:
		w.ready = true
		return next
	case voice.EventError:
		var c tea.Cmd
		m.toast, c = m.toast.PushDetail(toast.Warn, "Voice wake", ev.Message)
		return tea.Batch(next, c)
	case voice.EventWake:
		w.ready = true
		m.stopAISpeak() // "hi termo" talks over the reading
		if w.phase == aiWakeAsking {
			return next // the card asks already: answer it first
		}
		if ev.Text == "" {
			w.phase, w.until = aiWakeCommand, aiWakeNow().Add(aiWakeCommandWait)
			return next
		}
		return tea.Batch(next, m.aiWakeAsk(ev.Text))
	case voice.EventSpeech:
		switch w.phase {
		case aiWakeCommand:
			if aiWakeNow().After(w.until) {
				w.phase = aiWakeIdle // too late: plain speech
				return next
			}
			if ev.Text == "" {
				return next
			}
			return tea.Batch(next, m.aiWakeAsk(ev.Text))
		case aiWakeAsking:
			yes, no := voice.Answer(ev.Text)
			switch {
			case yes:
				return tea.Batch(next, m.answerAIWakeAsk("send"))
			case no:
				return tea.Batch(next, m.answerAIWakeAsk("keep"))
			}
		}
	}
	return next
}

// aiWakeAsk puts the words into the chat input at the caret and shows
// the Send? card. Nothing is sent here.
func (m *Model) aiWakeAsk(text string) tea.Cmd {
	s := m.aiS()
	s.wake.phase = aiWakeAsking
	m.aiInsert([]rune(aiDictateJoin(s.input, s.caret, text)))
	open := m.openAIPanel(true)
	m.confirm = confirm.New(aiSpark()+" Send?",
		text+"\n\nSay \"yes\" or press Enter to send. Say \"no\" or press Esc to keep it in the chat input.",
		[]confirm.Button{
			{ID: "send", Title: "Send", Style: confirm.StylePrimary},
			{ID: "keep", Title: "Keep in input"},
		}).WithWideText()
	m.confirm.SetSize(m.w, m.h)
	m.confirmOpen = true
	m.confirmKind = confirmKindAIWakeAsk
	return open
}

// answerAIWakeAsk is a button of the Send? card ("" = Esc: keep).
func (m *Model) answerAIWakeAsk(id string) tea.Cmd {
	s := m.aiS()
	if s.wake != nil {
		s.wake.phase = aiWakeIdle
	}
	if m.confirmOpen && m.confirmKind == confirmKindAIWakeAsk {
		m.confirmOpen = false
	}
	if id != "send" {
		return m.aiInfo("Not sent: the words stay in the chat input")
	}
	cmd := m.submitAIInput()
	s.wakeSpeak = s.streaming // sent: read the reply aloud (ai_voice_speak.go)
	return cmd
}

// aiWakeStatusTexts is the status bar's listening mark.
func (m Model) aiWakeStatusTexts() []string {
	if m.ai == nil || m.ai.wake == nil {
		return nil
	}
	g := "●"
	if theme.CurrentIconMode == theme.IconModeASCII {
		g = "*"
	}
	w := m.ai.wake
	switch {
	case w.phase == aiWakeCommand:
		return []string{"{{warning}}" + g + "{{/}} Listening…"}
	case !w.ready:
		return []string{"{{muted}}" + g + "{{/}} hi termo…"}
	}
	return []string{"{{accent}}" + g + "{{/}} hi termo"}
}
