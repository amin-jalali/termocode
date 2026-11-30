//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// "hi termo" on the real binary: voice.json turns wake on; the listen
// program is a script fed through a FIFO (the real s2t needs whisper
// models; TestVoiceWakeS2T runs it when they are here). The words go into
// the chat input, a Send? card asks, and only a yes or Enter sends. The
// reply is shown and handed to the speak program.

func voiceHome(t *testing.T, listen []string) (home, said string) {
	t.Helper()
	home = t.TempDir()
	said = filepath.Join(home, "said.txt")
	cfg := filepath.Join(home, ".config", "termocode")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{
		"wake":     true,
		"listen":   listen,
		"speak":    []string{"sh", "-c", `cat >> "$0"; echo >> "$0"`, said},
		"language": "en",
	})
	if err := os.WriteFile(filepath.Join(cfg, "voice.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return home, said
}

// fifoListen is a listen program that prints what the test writes.
func fifoListen(t *testing.T) (argv []string, say func(evs ...string)) {
	t.Helper()
	fifo := filepath.Join(t.TempDir(), "events")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	say = func(evs ...string) {
		t.Helper()
		if err := os.WriteFile(fifo, []byte(strings.Join(evs, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"sh", "-c", `while :; do cat "$0"; done`, fifo}, say
}

// sendCard is a line only the Send? card shows (the home screen's hint
// "✦ Send?" matched a bare "Send?" before any card was there).
const sendCard = `Say "yes" or press Enter`

func readSaid(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

func TestVoiceWakeSendsOnlyAfterYes(t *testing.T) {
	listen, say := fifoListen(t)
	home, said := voiceHome(t, listen)
	rm := newReplyModel(t)
	tm := startWindow(t, home, NewRepo(t), rm.env())
	tm.WaitText("hi termo", bootTimeout)
	say(`{"type":"ready"}`, `{"type":"wake","text":"list my branches"}`)
	tm.WaitText(sendCard, uiTimeout)
	if !tm.Has("list my branches") {
		t.Fatalf("the words are not shown:\n%s", tm.Screen())
	}
	time.Sleep(time.Second)
	if tm.Has("reply-") {
		t.Fatalf("sent without a yes:\n%s", tm.Screen())
	}

	// "no": not sent, the card goes, the words stay
	say(`{"type":"speech","text":"No."}`)
	tm.WaitGone(sendCard, uiTimeout)
	time.Sleep(time.Second)
	if tm.Has("reply-") {
		t.Fatalf("sent after no:\n%s", tm.Screen())
	}
	// a stray yes with no question sends nothing
	say(`{"type":"speech","text":"yes"}`)
	time.Sleep(time.Second)
	if tm.Has("reply-") {
		t.Fatalf("a yes without a question sent:\n%s", tm.Screen())
	}

	// a bare "hi termo", then the words, then "بله"
	say(`{"type":"wake","text":""}`)
	tm.WaitText("Listening", uiTimeout)
	say(`{"type":"speech","text":"show the diff"}`)
	tm.WaitText(sendCard, uiTimeout)
	say(`{"type":"speech","text":"بله"}`)
	tm.WaitText("reply-list my branches show the diff", 20*time.Second)
	waitUntil(t, "the reply read aloud", 15*time.Second, func() bool {
		return strings.Contains(readSaid(said), "reply-list my branches show the diff")
	})
	if strings.Count(readSaid(said), "reply-") != 1 {
		t.Fatalf("read aloud %q", readSaid(said))
	}

	// Enter on the card sends too
	say(`{"type":"wake","text":"run the tests"}`)
	tm.WaitText(sendCard, uiTimeout)
	tm.settle()
	tm.Send(KeyEnter)
	tm.WaitText("reply-run the tests", 20*time.Second)
}

func TestVoiceWakeCrashShowsWhy(t *testing.T) {
	home, _ := voiceHome(t, []string{"sh", "-c", `echo '{"type":"ready"}'; sleep 1; echo 'no microphone found' >&2; exit 3`})
	tm := startWindow(t, home, NewRepo(t), nil)
	tm.WaitText("no microphone found", bootTimeout)
	tm.WaitGone("hi termo", uiTimeout)
}

// TestVoiceWakeS2T runs the real s2t on its sound files (local only):
// S2T_BIN=/path/to/s2t/.venv/bin/s2t S2T_FIXTURES=/path/to/s2t/tests/fixtures
func TestVoiceWakeS2T(t *testing.T) {
	bin, fix := os.Getenv("S2T_BIN"), os.Getenv("S2T_FIXTURES")
	if bin == "" || fix == "" {
		t.Skip("S2T_BIN / S2T_FIXTURES not set")
	}
	dev := os.Getenv("S2T_DEVICE")
	if dev == "" {
		dev = "cpu"
	}
	// the whisper models stay in the real cache; HOME is a temp folder
	hf := os.Getenv("HF_HOME")
	if hf == "" {
		real, _ := os.UserHomeDir()
		hf = filepath.Join(real, ".cache", "huggingface")
	}
	run := func(wav string) (*Term, string) {
		home, said := voiceHome(t, []string{bin, "listen", "--input", filepath.Join(fix, wav), "--lang", "{lang}", "--device", dev})
		rm := newReplyModel(t)
		tm := startWindow(t, home, NewRepo(t), append(rm.env(), "HF_HUB_OFFLINE=1", "HF_HOME="+hf))
		return tm, said
	}
	t.Run("words then yes", func(t *testing.T) {
		tm, said := run("hi_termo_list_yes.wav")
		// whisper may write "List My Branches"
		waitUntil(t, "the reply", 3*time.Minute, func() bool {
			return strings.Contains(strings.ToLower(tm.Screen()), "reply-list my branches")
		})
		waitUntil(t, "the reply read aloud", 30*time.Second, func() bool {
			return strings.Contains(strings.ToLower(readSaid(said)), "reply-list my branches")
		})
	})
	t.Run("words, no yes", func(t *testing.T) {
		tm, _ := run("hi_termo_list_my_branches.wav")
		tm.WaitText(sendCard, 3*time.Minute)
		tm.WaitText("Voice wake stopped", 2*time.Minute) // the file ended
		if tm.Has("reply-") {
			t.Fatalf("sent without a yes:\n%s", tm.Screen())
		}
	})
	t.Run("noise", func(t *testing.T) {
		tm, _ := run("noise.wav")
		tm.WaitText("Voice wake stopped", 3*time.Minute)
		if tm.Has(sendCard) || tm.Has("reply-") {
			t.Fatalf("noise did something:\n%s", tm.Screen())
		}
	})
}
