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

// Voice wake ("hi termo"): a listen program the user named in voice.json
// prints one JSON line per event; this package starts it, reads the
// events and stops it.

func TestLoadReadsWakeSettings(t *testing.T) {
	dir := t.TempDir()
	body := `{
  // hi termo
  "wake": true,
  "listen": ["s2t", "listen", "--lang", "{lang}"],
  "speak": ["s2t", "speak", "--lang", "{lang}"],
  "language": "fa"
}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Wake || !s.WakeReady() {
		t.Fatalf("wake not set up: %+v", s)
	}
	if got := strings.Join(s.ListenArgv(), " "); got != "s2t listen --lang fa" {
		t.Fatalf("listen argv %q", got)
	}
	if (Settings{Wake: true}).WakeReady() {
		t.Fatal("wake without a listen program is not set up")
	}
}

func TestWakeIsOffByDefault(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil || s.Wake || s.WakeReady() {
		t.Fatalf("%+v %v", s, err)
	}
	if !strings.Contains(DefaultBody(), `"wake": false`) {
		t.Fatal("the template must show wake off")
	}
}

func listenSh(t *testing.T, script string) *Listener {
	t.Helper()
	unixOnly(t)
	l, err := Listen(context.Background(), Settings{Listen: []string{"sh", "-c", script}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Stop)
	return l
}

func collect(t *testing.T, l *Listener) []Event {
	t.Helper()
	var evs []Event
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev, ok := <-l.Events():
			if !ok {
				return evs
			}
			evs = append(evs, ev)
		case <-timeout:
			t.Fatalf("events did not end: %+v", evs)
		}
	}
}

func TestListenReadsEvents(t *testing.T) {
	l := listenSh(t, `echo '{"type":"ready"}'
echo 'loading model...'
echo '{"type":"wake","text":" list  my branches "}'
echo '{"type":"speech","text":"بله"}'
echo '{"type":"nonsense"}'
echo '{"type":"wake","text":""}'`)
	evs := collect(t, l)
	want := []Event{{Type: EventReady}, {Type: EventWake, Text: "list my branches"}, {Type: EventSpeech, Text: "بله"}, {Type: EventWake}}
	if len(evs) != len(want) {
		t.Fatalf("events %+v", evs)
	}
	for i := range want {
		if evs[i] != want[i] {
			t.Fatalf("event %d: %+v, want %+v", i, evs[i], want[i])
		}
	}
	if err := l.Err(); err != nil {
		t.Fatalf("a clean exit is no error: %v", err)
	}
}

func TestListenCrashIsAnError(t *testing.T) {
	l := listenSh(t, `echo '{"type":"ready"}'; echo 'no microphone found' >&2; exit 3`)
	collect(t, l)
	err := l.Err()
	if err == nil || !strings.Contains(err.Error(), "no microphone found") {
		t.Fatalf("err %v", err)
	}
}

func TestListenErrorEventIsTheError(t *testing.T) {
	l := listenSh(t, `echo '{"type":"error","message":"model small not in the cache"}'; exit 1`)
	evs := collect(t, l)
	if len(evs) != 1 || evs[0].Type != EventError || evs[0].Message != "model small not in the cache" {
		t.Fatalf("events %+v", evs)
	}
	if err := l.Err(); err == nil || !strings.Contains(err.Error(), "model small not in the cache") {
		t.Fatalf("err %v", err)
	}
}

func TestListenStopEndsTheProgram(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	l := listenSh(t, `echo $$ > "`+pidFile+`"; echo '{"type":"ready"}'; while :; do sleep 0.05; done`)
	if ev := <-l.Events(); ev.Type != EventReady {
		t.Fatalf("first event %+v", ev)
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	l.Stop()
	collect(t, l)
	if err := l.Err(); err != nil {
		t.Fatalf("Stop is no error: %v", err)
	}
	if syscall.Kill(pid, 0) == nil {
		t.Fatalf("the listen program %d still runs", pid)
	}
}

func TestListenNotSetUp(t *testing.T) {
	if _, err := Listen(context.Background(), Settings{Wake: true}); err == nil {
		t.Fatal("no listen program, but it started")
	}
}

func TestListenLeavesNoFiles(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	l := listenSh(t, `echo '{"type":"wake","text":"hi"}'`)
	collect(t, l)
	if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
		t.Fatalf("files left: %v", ents)
	}
}

func TestAnswer(t *testing.T) {
	cases := []struct {
		text    string
		yes, no bool
	}{
		{"yes", true, false},
		{"Yes.", true, false},
		{"Yeah, send it.", true, false},
		{"ok", true, false},
		{"بله", true, false},
		{"بله.", true, false},
		{"آره بفرست", true, false},
		{"no", false, true},
		{"No!", false, true},
		{"no, cancel", false, true},
		{"نه", false, true},
		{"نه، نفرست", false, true},
		{"", false, false},
		{"list my branches", false, false},
		{"yes I think we should not", false, false},
		{"nobody", false, false},
		{"yesterday", false, false},
	}
	for _, c := range cases {
		y, n := Answer(c.text)
		if y != c.yes || n != c.no {
			t.Errorf("Answer(%q) = %v %v, want %v %v", c.text, y, n, c.yes, c.no)
		}
	}
}
