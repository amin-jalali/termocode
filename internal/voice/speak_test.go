//go:build unix

package voice

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Read aloud: the "speak" program gets the reply's words ({text}, or on
// stdin) and plays them. termocode writes no sound file.

func waitSpeak(t *testing.T, sp *Speaker) error {
	t.Helper()
	select {
	case err := <-sp.Done():
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the speak program did not end")
	}
	return nil
}

func TestSpeakGetsTheTextOnStdin(t *testing.T) {
	unixOnly(t)
	out := filepath.Join(t.TempDir(), "said")
	sp, err := Speak(context.Background(), Settings{Speak: []string{"sh", "-c", `cat > "$0"; echo "$1" >> "$0"`, out, "{lang}"}}, "You have 3 branches.")
	if err != nil {
		t.Fatal(err)
	}
	if err := waitSpeak(t, sp); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if string(b) != "You have 3 branches.auto\n" {
		t.Fatalf("said %q", b)
	}
}

func TestSpeakTextPlaceholder(t *testing.T) {
	unixOnly(t)
	out := filepath.Join(t.TempDir(), "said")
	sp, err := Speak(context.Background(), Settings{Speak: []string{"sh", "-c", `printf %s "$1" > "$0"`, out, "{text}"}}, "Hello there.")
	if err != nil {
		t.Fatal(err)
	}
	if err := waitSpeak(t, sp); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != "Hello there." {
		t.Fatalf("said %q", b)
	}
}

func TestSpeakFailureIsAnError(t *testing.T) {
	unixOnly(t)
	sp, err := Speak(context.Background(), Settings{Speak: []string{"sh", "-c", `echo "no voice model" >&2; exit 2`}}, "hi")
	if err != nil {
		t.Fatal(err)
	}
	if err := waitSpeak(t, sp); err == nil || !strings.Contains(err.Error(), "no voice model") {
		t.Fatalf("err %v", err)
	}
}

func TestSpeakStopEndsIt(t *testing.T) {
	unixOnly(t)
	pidFile := filepath.Join(t.TempDir(), "pid")
	sp, err := Speak(context.Background(), Settings{Speak: []string{"sh", "-c", `echo $$ > "$0"; while :; do sleep 0.05; done`, pidFile}}, "a long answer")
	if err != nil {
		t.Fatal(err)
	}
	var pid int
	for i := 0; i < 200 && pid == 0; i++ {
		b, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		time.Sleep(10 * time.Millisecond)
	}
	sp.Stop()
	if err := waitSpeak(t, sp); err != nil {
		t.Fatalf("Stop is no error: %v", err)
	}
	if syscall.Kill(pid, 0) == nil {
		t.Fatal("the speak program still runs")
	}
}

func TestSpeakNotSetUp(t *testing.T) {
	if (Settings{}).SpeakReady() {
		t.Fatal("no speak program, but ready")
	}
	if _, err := Speak(context.Background(), Settings{}, "hi"); err == nil {
		t.Fatal("started without a program")
	}
}

func TestSpeakLeavesNoFiles(t *testing.T) {
	unixOnly(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	sp, err := Speak(context.Background(), Settings{Speak: []string{"sh", "-c", `cat > /dev/null`}}, "words")
	if err != nil {
		t.Fatal(err)
	}
	if err := waitSpeak(t, sp); err != nil {
		t.Fatal(err)
	}
	if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
		t.Fatalf("files left: %v", ents)
	}
}

func TestSpokenText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"You have **3** branches: `main`, `dev` and `fix`.", "You have 3 branches: main, dev and fix."},
		{"## Done\n\nThe tests pass.", "Done. The tests pass."},
		{"Here is the fix:\n\n```go\nfunc main() {}\n```\n\nIt builds now.", "Here is the fix: (code) It builds now."},
		{"See [the docs](https://example.com/x) or https://example.com/y now.", "See the docs or link now."},
		{"- one\n- two\n* three", "one. two. three."},
		{"| a | b |\n|---|---|\n| 1 | 2 |", "a b. 1 2."},
		{"همه تست‌ها قبول شدند.", "همه تست‌ها قبول شدند."},
		{"", ""},
	}
	for _, c := range cases {
		if got := SpokenText(c.in); got != c.want {
			t.Errorf("SpokenText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	long := strings.Repeat("This is a sentence. ", 200)
	got := SpokenText(long)
	if n := len([]rune(got)); n > MaxSpoken || !strings.HasSuffix(got, ".") {
		t.Fatalf("long text: %d runes, %q…", n, got[len(got)-20:])
	}
}
