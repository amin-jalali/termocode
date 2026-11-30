//go:build unix

package voice

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Streaming "hi termo" (the web page and the phone app): the gateway
// feeds a device's microphone to the listen program on stdin and reads
// the reply's sound from the speak program's stdout. Fake programs only.

func TestStreamArgvFromTheS2tPrograms(t *testing.T) {
	s := Settings{Language: "en", Listen: []string{"/opt/s2t/bin/s2t", "listen", "--lang", "{lang}"}, Speak: []string{"s2t", "speak", "--lang", "{lang}"}}
	if got := strings.Join(s.StreamListenArgv("fa"), " "); got != "/opt/s2t/bin/s2t listen --lang fa --input -" {
		t.Fatalf("listen %q", got)
	}
	if got := strings.Join(s.StreamSpeakArgv("fa"), " "); got != "s2t speak --lang fa --player stdout" {
		t.Fatalf("speak %q", got)
	}
	// a language the page may not name falls back to voice.json's
	if got := strings.Join(s.StreamListenArgv("--rm"), " "); got != "/opt/s2t/bin/s2t listen --lang en --input -" {
		t.Fatalf("listen %q", got)
	}
	// another program cannot take a stream unless voice.json names one
	o := Settings{Listen: []string{"my-wake"}, Speak: []string{"spd-say", "{text}"}}
	if o.StreamListenArgv("en") != nil || o.StreamSpeakArgv("en") != nil {
		t.Fatal("a program that is not s2t got a stream argv")
	}
	o.ListenStream = []string{"my-wake", "--stdin", "--lang", "{lang}"}
	o.SpeakStream = []string{"my-tts", "--raw"}
	if got := strings.Join(o.StreamListenArgv("en"), " "); got != "my-wake --stdin --lang en" {
		t.Fatalf("listen_stream %q", got)
	}
	if got := strings.Join(o.StreamSpeakArgv("en"), " "); got != "my-tts --raw" {
		t.Fatalf("speak_stream %q", got)
	}
}

func TestLoadReadsStreamSettingsAndDir(t *testing.T) {
	dir := t.TempDir()
	body := `{"listen_stream": ["x", "-"], "speak_stream": ["y"]}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil || len(s.ListenStream) != 2 || len(s.SpeakStream) != 1 || s.Dir != dir {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestPartialAndInterruptEvents(t *testing.T) {
	for _, c := range []struct {
		line string
		want Event
	}{
		{`{"type":"partial","text":" list my "}`, Event{Type: EventPartial, Text: "list my"}},
		{`{"type":"interrupt"}`, Event{Type: EventInterrupt}},
	} {
		got, ok := parseEvent([]byte(c.line))
		if !ok || got != c.want {
			t.Fatalf("%s: %+v %v", c.line, got, ok)
		}
	}
}

func streamSh(t *testing.T, script string) *Stream {
	t.Helper()
	st, err := StreamListen(context.Background(), Settings{ListenStream: []string{"sh", "-c", script}}, "en")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Stop)
	return st
}

func next(t *testing.T, ch <-chan Event) Event {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("events ended")
		}
		return ev
	case <-time.After(10 * time.Second):
		t.Fatal("no event")
	}
	return Event{}
}

func TestStreamListenFeedsStdinAndReadsEvents(t *testing.T) {
	st := streamSh(t, `echo '{"type":"ready"}'
n=$(head -c 5120 | wc -c)
echo "{\"type\":\"speech\",\"text\":\"got $n\"}"
cat > /dev/null`)
	if ev := next(t, st.Events()); ev.Type != EventReady {
		t.Fatalf("%+v", ev)
	}
	frame := make([]byte, 2560) // 80 ms
	for range 2 {
		if err := st.Write(frame); err != nil {
			t.Fatal(err)
		}
	}
	if ev := next(t, st.Events()); ev.Type != EventSpeech || strings.TrimSpace(ev.Text) != "got 5120" {
		t.Fatalf("%+v", ev)
	}
}

func TestStreamListenStopKillsTheProgram(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	st := streamSh(t, `echo $$ > "`+pidFile+`"; echo '{"type":"ready"}'; trap '' INT; while :; do sleep 0.05; done`)
	next(t, st.Events())
	b, _ := os.ReadFile(pidFile)
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	st.Stop()
	for range st.Events() {
	}
	if err := st.Err(); err != nil {
		t.Fatalf("Stop is no error: %v", err)
	}
	if pid == 0 || syscall.Kill(pid, 0) == nil {
		t.Fatalf("the listen program %d still runs", pid)
	}
	if err := st.Write(make([]byte, 2)); err == nil {
		t.Fatal("a write after Stop went through")
	}
}

func TestStreamListenCrashIsAnError(t *testing.T) {
	st := streamSh(t, `echo 'no cuda' >&2; exit 2`)
	for range st.Events() {
	}
	if err := st.Err(); err == nil || !strings.Contains(err.Error(), "no cuda") {
		t.Fatalf("err %v", err)
	}
}

func TestStreamListenNotSetUp(t *testing.T) {
	if _, err := StreamListen(context.Background(), Settings{Listen: []string{"my-wake"}}, "en"); err == nil {
		t.Fatal("started without a stream program")
	}
}

func TestStreamSpeakGivesTheSound(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	got := filepath.Join(t.TempDir(), "text")
	sp, err := StreamSpeak(context.Background(), Settings{SpeakStream: []string{"sh", "-c", `cat > "` + got + `"; head -c 12000 /dev/zero`}}, "Hello there.", "en")
	if err != nil {
		t.Fatal(err)
	}
	var all bytes.Buffer
	for b := range sp.Audio() {
		if len(b) == 0 || len(b) > SpeakChunk || len(b)%2 != 0 {
			t.Fatalf("chunk of %d bytes", len(b))
		}
		all.Write(b)
	}
	if all.Len() != 12000 || sp.Err() != nil {
		t.Fatalf("%d bytes, err %v", all.Len(), sp.Err())
	}
	if b, _ := os.ReadFile(got); string(b) != "Hello there." {
		t.Fatalf("text %q", b)
	}
	if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
		t.Fatalf("files left: %v", ents)
	}
}

func TestStreamSpeakStop(t *testing.T) {
	sp, err := StreamSpeak(context.Background(), Settings{SpeakStream: []string{"sh", "-c", `cat >/dev/null; while :; do head -c 4800 /dev/zero; sleep 0.05; done`}}, "x", "en")
	if err != nil {
		t.Fatal(err)
	}
	<-sp.Audio()
	sp.Stop()
	done := make(chan struct{})
	go func() {
		for range sp.Audio() {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("speak did not stop")
	}
	if sp.Err() != nil {
		t.Fatalf("Stop is no error: %v", sp.Err())
	}
}

// One engine at a time: a device's stream takes the remote lock; the
// laptop's own "hi termo" stops its program while it is held and starts
// it again after.

func TestRemoteLockIsOneAtATime(t *testing.T) {
	dir := t.TempDir()
	a, ok := TryRemoteLock(dir)
	if !ok {
		t.Fatal("first lock refused")
	}
	if _, ok := TryRemoteLock(dir); ok {
		t.Fatal("a second stream got the lock")
	}
	if !RemoteHeld(dir) {
		t.Fatal("held lock not seen")
	}
	a.Release()
	b, ok := TryRemoteLock(dir)
	if !ok {
		t.Fatal("lock not free after Release")
	}
	b.Release()
	if RemoteHeld(dir) {
		t.Fatal("free lock seen as held")
	}
}

func TestLaptopListenYieldsToARemoteStream(t *testing.T) {
	dir := t.TempDir()
	runs := filepath.Join(t.TempDir(), "runs")
	l, err := Listen(context.Background(), Settings{Dir: dir, Listen: []string{"sh", "-c",
		`echo $$ >> "` + runs + `"; echo '{"type":"ready"}'; while :; do sleep 0.05; done`}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Stop)
	if ev := next(t, l.Events()); ev.Type != EventReady {
		t.Fatalf("%+v", ev)
	}
	lock, ok := TryRemoteLock(dir)
	if !ok {
		t.Fatal("remote lock refused")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !WaitMicFree(ctx, dir) {
		t.Fatal("the laptop's program did not stop for the stream")
	}
	pid := lastPid(t, runs)
	if syscall.Kill(pid, 0) == nil {
		t.Fatalf("the laptop's listen program %d still runs", pid)
	}
	lock.Release()
	if ev := next(t, l.Events()); ev.Type != EventReady {
		t.Fatalf("after the stream: %+v", ev)
	}
	if p2 := lastPid(t, runs); p2 == pid {
		t.Fatal("not started again")
	}
	l.Stop()
	for range l.Events() {
	}
	if err := l.Err(); err != nil {
		t.Fatalf("Stop is no error: %v", err)
	}
}

func lastPid(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Fields(string(b))
	pid, _ := strconv.Atoi(f[len(f)-1])
	return pid
}

func TestALockFileWeCannotOpenIsNotHeld(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root opens anything")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "voice-remote.lock"), nil, 0o000); err != nil {
		t.Fatal(err)
	}
	if RemoteHeld(dir) {
		t.Fatal("an unreadable lock file reads as a stream for ever")
	}
}

func TestProbingTheMicDoesNotTakeIt(t *testing.T) {
	// the stream's check must never make the laptop's lockMic fail
	dir := t.TempDir()
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				WaitMicFree(context.Background(), dir)
			}
		}
	}()
	defer close(stop)
	for range 300 {
		l, ok := lockMic(dir)
		if !ok || l.f == nil {
			t.Fatal("the laptop got no real mic lock while a stream checked")
		}
		l.Release()
	}
}
