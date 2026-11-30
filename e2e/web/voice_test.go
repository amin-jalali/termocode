//go:build browser

package web

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/amin-jalali/termocode/internal/voice"
	"github.com/amin-jalali/termocode/internal/webgw"
	"github.com/amin-jalali/termocode/internal/webproto"
)

// "hi termo" (owner 2026-11-29/30): the voice wake on the page uses the
// laptop's engine. The page sends its microphone (Chrome's fake one,
// fed from a Piper wav) over its WebSocket; the fake hub plays the
// gateway with a real webgw.VoiceSession and a fake listen program
// (this test binary again) that the test tells what to "hear". Only a
// yes sends; the answer to a message sent so is read aloud by the fake
// speak program and played on the page.

// TestMain lets this test binary also be the fake engine programs.
func TestMain(m *testing.M) {
	switch os.Getenv("TC_FAKE_ENGINE") {
	case "listen":
		os.Exit(fakeListenMain())
	case "speak":
		os.Exit(fakeSpeakMain())
	}
	os.Exit(m.Run())
}

// fakeListenMain: ready, then each line of $TC_FAKE_DIR/cmd (a FIFO) is
// printed as an event; the sound on stdin is counted into stats.json.
func fakeListenMain() int {
	dir := os.Getenv("TC_FAKE_DIR")
	_ = os.WriteFile(filepath.Join(dir, "argv"), []byte(strings.Join(os.Args[1:], " ")), 0o600)
	var mu sync.Mutex
	st := map[string]any{"bytes": 0, "peak": 0, "pid": os.Getpid()}
	save := func() {
		b, _ := json.Marshal(st)
		_ = os.WriteFile(filepath.Join(dir, "stats.tmp"), b, 0o600)
		_ = os.Rename(filepath.Join(dir, "stats.tmp"), filepath.Join(dir, "stats.json"))
	}
	fmt.Println(`{"type":"ready"}`)
	go func() {
		f, err := os.OpenFile(filepath.Join(dir, "cmd"), os.O_RDWR, 0)
		if err != nil {
			return
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fmt.Println(sc.Text())
		}
	}()
	buf := make([]byte, 2560)
	n, peak := 0, 0
	for {
		k, err := os.Stdin.Read(buf)
		for i := 0; i+1 < k; i += 2 {
			v := int(int16(binary.LittleEndian.Uint16(buf[i:])))
			peak = max(peak, v, -v)
		}
		n += k
		mu.Lock()
		st["bytes"], st["peak"] = n, peak
		save()
		mu.Unlock()
		if err != nil {
			break
		}
	}
	return 0
}

// fakeSpeakMain appends the text to $TC_FAKE_DIR/said and gives 0.5 s of
// a 440 Hz tone at 24 kHz.
func fakeSpeakMain() int {
	dir := os.Getenv("TC_FAKE_DIR")
	text, _ := io.ReadAll(os.Stdin)
	f, err := os.OpenFile(filepath.Join(dir, "said"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		_, _ = fmt.Fprintf(f, "%s|%s\n", strings.Join(os.Args[1:], " "), text)
		_ = f.Close()
	}
	pcm := make([]byte, 0, 24000)
	for i := range 12000 {
		pcm = binary.LittleEndian.AppendUint16(pcm, uint16(int16(8000*math.Sin(2*math.Pi*440*float64(i)/24000))))
	}
	_, _ = os.Stdout.Write(pcm)
	return 0
}

// fakeEngine is the test's side of the fake programs.
type fakeEngine struct {
	t   *testing.T
	dir string
	cfg *webgw.VoiceStreams
}

func newFakeEngine(t *testing.T) *fakeEngine {
	t.Helper()
	e := &fakeEngine{t: t, dir: t.TempDir()}
	if err := syscall.Mkfifo(filepath.Join(e.dir, "cmd"), 0o600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TC_FAKE_DIR", e.dir)
	e.cfg = &webgw.VoiceStreams{Dir: t.TempDir(), Load: func() (voice.Settings, error) {
		return voice.Settings{
			ListenStream: []string{"env", "TC_FAKE_ENGINE=listen", exe, "--lang", "{lang}"},
			SpeakStream:  []string{"env", "TC_FAKE_ENGINE=speak", exe, "--lang", "{lang}"},
		}, nil
	}}
	return e
}

// hear makes the engine print ev (as when it heard something).
func (e *fakeEngine) hear(ev map[string]any) {
	e.t.Helper()
	b, _ := json.Marshal(ev)
	f, err := os.OpenFile(filepath.Join(e.dir, "cmd"), os.O_WRONLY, 0)
	if err != nil {
		e.t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		e.t.Fatal(err)
	}
}

func (e *fakeEngine) wake(text string)   { e.hear(map[string]any{"type": "wake", "text": text}) }
func (e *fakeEngine) speech(text string) { e.hear(map[string]any{"type": "speech", "text": text}) }

type engineStats struct {
	Bytes, Peak, Pid int
	Ended            bool // the program is gone
}

func (e *fakeEngine) stats() engineStats {
	var s engineStats
	b, _ := os.ReadFile(filepath.Join(e.dir, "stats.json"))
	_ = json.Unmarshal(b, &s)
	s.Ended = s.Pid != 0 && syscall.Kill(s.Pid, 0) != nil
	return s
}

// waitStats waits until ok holds for the engine's stats.
func (e *fakeEngine) waitStats(what string, ok func(engineStats) bool) engineStats {
	e.t.Helper()
	deadline := time.Now().Add(wait)
	for {
		s := e.stats()
		if ok(s) {
			return s
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("the engine: %s (stats %+v)", what, s)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (e *fakeEngine) said() string {
	b, _ := os.ReadFile(filepath.Join(e.dir, "said"))
	return string(b)
}

// fakeMic: Chrome's fake microphone plays wav (in a loop).
func fakeMic(t *testing.T, wav string) {
	t.Helper()
	old := chromeExtra
	chromeExtra = []chromedp.ExecAllocatorOption{
		chromedp.Flag("use-fake-device-for-media-stream", true),
		chromedp.Flag("use-fake-ui-for-media-stream", true),
		chromedp.Flag("use-file-for-fake-audio-capture", wav),
		chromedp.Flag("autoplay-policy", "no-user-gesture-required"),
	}
	t.Cleanup(func() { chromeExtra = old })
}

func testWav(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("testdata", "hi_termo_list_my_branches.wav"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// openVoice opens the chat on vp with the fake microphone and engine.
func openVoice(t *testing.T, vp Viewport, e *fakeEngine) (*Page, *HubConn) {
	t.Helper()
	fakeMic(t, testWav(t))
	s := StartServer(t)
	s.Hub.Voice = e.cfg
	p := NewPage(t, s, vp)
	p.Media(map[string]string{"prefers-reduced-motion": "reduce"})
	c := p.Login("c-1")
	c.Send(t, Snap("chat", 1, chatWith(false, userMsg(0, "hi"))))
	p.WaitJS(chatView + `?.querySelector(".msg")`)
	return p, c
}

// voiceToggle turns "hi termo" on or off as the user does: the ✦ menu's
// "hi termo" on a touch phone, the command list on a desktop.
func voiceToggle(t *testing.T, p *Page, c *HubConn, first bool) {
	t.Helper()
	if p.VP.Mobile {
		p.WaitJS(`document.querySelector(".rm-fab") && getComputedStyle(document.querySelector(".rm-fab")).position === "absolute"`)
		tapRadial(p)
		radialCat(p, "tools")
		x, y := radialItem(p, "tools-voice")
		p.Do(chromedp.TapXY(x, y))
		p.WaitJS(`!document.querySelector(".rm-overlay")`)
		return
	}
	runCmd(t, p, c, first, "hi termo", "AI: Toggle Hi Termo (voice wake)")
}

const voiceBox = composer + `.querySelector("textarea")`

// voiceMarked: the mark is on the ✦ button (a phone) or the status bar's
// ✦ (a desktop), and the button's name says it listens.
func voiceMarked(vp Viewport) string {
	if vp.Mobile {
		return `(() => { const b = document.querySelector(".rm-fab"); return !!b && getComputedStyle(b, "::before").backgroundColor !== "rgba(0, 0, 0, 0)" && getComputedStyle(b, "::before").width === "12px" && b.getAttribute("aria-label").endsWith("· hi termo listens"); })()`
	}
	return `(() => { const s = document.querySelector(".strip-item.ai > :first-child"); return !!s && getComputedStyle(s, "::after").content === '""' && getComputedStyle(s, "::after").width === "7px" && document.querySelector(".strip-item.ai").title === "hi termo listens"; })()`
}

// voiceReply plays the laptop's side of a send: the user's message, the
// AI busy, its answer, the AI done.
func voiceReply(t *testing.T, c *HubConn, seq *uint64, i int, text string, answer map[string]any) {
	t.Helper()
	next := func() uint64 { *seq++; return *seq }
	c.Send(t, Delta("chat", next(), map[string]any{"op": "message", "msg": userMsg(i, text)}))
	c.Send(t, Delta("chat", next(), map[string]any{"op": "state", "busy": true}))
	c.Send(t, Delta("chat", next(), map[string]any{"op": "message", "msg": aiMsg(i+1, answer)}))
	c.Send(t, Delta("chat", next(), map[string]any{"op": "state", "busy": false}))
}

func expectVoiceSend(t *testing.T, c *HubConn, text string) {
	t.Helper()
	r := expectReq(t, c, "chat.send")
	var a webproto.ChatSendArgs
	if err := json.Unmarshal(r.Args, &a); err != nil || a.Text != text || a.ChatID != "c-1" {
		t.Fatalf("chat.send args %s, want the text %q", r.Args, text)
	}
	c.Send(t, &webproto.Res{T: webproto.KindRes, ID: r.ID, Data: raw(map[string]any{"id": "c-1"})})
}

const voiceOn = `document.documentElement.dataset.voice === "idle" && window.__voiceStats?.open`

// The whole walk on a phone and a desktop: off by default; on, the page
// opens the microphone and its sound reaches the laptop's program; the
// mark; a wake shows "Listening", partial words show live in the box and
// the final words replace them and ask; no keeps it unsent; words that
// are no answer change nothing; yes sends and the answer is read aloud
// by the laptop and played here; Enter sends; Esc keeps; the bubble's
// Send sends; off closes the microphone and ends the program.
func TestVoiceWakeAsksBeforeSending(t *testing.T) {
	for _, vp := range Both {
		t.Run(vp.Name, func(t *testing.T) {
			e := newFakeEngine(t)
			p, c := openVoice(t, vp, e)
			for _, r := range p.Requests() {
				if strings.Contains(r, "voice.js") {
					t.Fatalf("voice.js loaded while hi termo is off: %s", r)
				}
			}
			if e.stats().Bytes != 0 || Eval[bool](p, `"voice" in document.documentElement.dataset`) {
				t.Fatal("the page listens before the user turned hi termo on")
			}

			voiceToggle(t, p, c, true)
			p.WaitJS(voiceOn)
			p.WaitJS(voiceMarked(vp))
			p.WaitJS(`document.querySelector(".voice-note")?.textContent.startsWith("Hi termo is on.")`)
			// the fake microphone's speech reaches the laptop's program
			e.waitStats("no sound from the microphone", func(s engineStats) bool { return s.Bytes > 16000 && s.Peak > 1000 })
			if b, _ := os.ReadFile(filepath.Join(e.dir, "argv")); string(b) != "--lang en" {
				t.Errorf("the program runs with %q, want --lang en", b)
			}
			if got := Eval[string](p, `localStorage.getItem("termocode.voice")`); got != "on" {
				t.Errorf("the choice is kept as %q, want on", got)
			}
			shotTo(t, p, "voice-"+vp.Name+"-on")

			// a wake: Listening; partial words live; the final words ask
			e.wake("")
			p.WaitJS(`document.documentElement.dataset.voice === "hear" && document.querySelector(".voice-note")?.textContent.startsWith("Listening")`)
			e.hear(map[string]any{"type": "partial", "text": "list my"})
			p.WaitJS(voiceBox + `.value === "list my"`)
			shotTo(t, p, "voice-"+vp.Name+"-partial")
			e.speech("list my branches")
			p.WaitJS(voiceBox + `.value === "list my branches" && document.querySelector(".voice-ask")?.textContent.includes("Send?")`)
			p.WaitJS(`document.documentElement.dataset.voice === "ask"`)
			box := Eval[[6]float64](p, `(() => { const a = document.querySelector(".voice-ask").getBoundingClientRect(), b = `+composer+`.getBoundingClientRect(); return [a.top, a.bottom, a.left, a.right, b.top, b.left + b.width]; })()`)
			if box[1] > box[4] || box[1] < box[4]-120 || box[0] < 0 {
				t.Errorf("the ask (%.0f to %.0f) is not just over the chat box (top %.0f)", box[0], box[1], box[4])
			}
			if vp.Mobile && Eval[bool](p, `(() => { const a = document.querySelector(".voice-ask").getBoundingClientRect(), f = document.querySelector(".rm-fab").getBoundingClientRect(); return a.bottom > f.top && a.top < f.bottom && a.right > f.left && a.left < f.right; })()`) {
				t.Error("the ask covers the ✦ button and its mark")
			}
			shotTo(t, p, "voice-"+vp.Name+"-ask")

			// Words that are no answer change nothing; "no" keeps the words unsent.
			e.speech("what time is it")
			noReq(t, c, 300*time.Millisecond)
			p.WaitJS(`!!document.querySelector(".voice-ask")`)
			e.speech("no")
			p.WaitJS(`!document.querySelector(".voice-ask") && document.querySelector(".voice-note")?.textContent.startsWith("Not sent.")`)
			noReq(t, c, 500*time.Millisecond)
			if got := Eval[string](p, voiceBox+`.value`); got != "list my branches" {
				t.Fatalf("after no the box holds %q", got)
			}

			// A wake with words: they join the box and ask; yes sends.
			e.wake("and the tags")
			p.WaitJS(voiceBox + `.value === "list my branches and the tags" && !!document.querySelector(".voice-ask")`)
			e.speech("بله")
			expectVoiceSend(t, c, "list my branches and the tags")
			p.WaitJS(voiceBox + `.value === ""`)
			var seq uint64 = 1
			block := md("codeblock")
			block["text"], block["lang"] = "git branch\n", "sh"
			voiceReply(t, c, &seq, 1, "list my branches and the tags", md("doc", mdPara("You have **two** branches:"), block, md("p", mdText("See "), map[string]any{"k": "link", "href": "https://x.test/b", "c": []any{mdText("the list")}}, mdText("."))))
			p.WaitJS(`window.__voiceStats.played > 0`)
			if got := e.said(); got != "--lang en|You have two branches: (code) See the list.\n" {
				t.Errorf("the laptop read %q", got)
			}

			// Enter on the ask sends; Esc keeps the words.
			e.wake("run the tests")
			p.WaitJS(voiceBox + `.value === "run the tests" && !!document.querySelector(".voice-ask")`)
			p.Key(kb.Enter)
			expectVoiceSend(t, c, "run the tests")
			p.WaitJS(`!document.querySelector(".voice-ask")`)
			e.wake("commit it")
			p.WaitJS(voiceBox + `.value === "commit it" && !!document.querySelector(".voice-ask")`)
			p.Key(kb.Escape)
			p.WaitJS(`!document.querySelector(".voice-ask")`)
			noReq(t, c, 500*time.Millisecond)

			// The bubble's Send button sends too.
			e.wake("now")
			p.WaitJS(voiceBox + `.value === "commit it now" && !!document.querySelector(".voice-ask")`)
			p.TapJS(`document.querySelector(".voice-ask .btn-primary")`)
			expectVoiceSend(t, c, "commit it now")

			// Off: no mark, the microphone closes, the program ends.
			voiceToggle(t, p, c, false)
			p.WaitJS(`!("voice" in document.documentElement.dataset) && !window.__voiceStats.open && !` + voiceMarked(vp))
			e.waitStats("the program still runs after off", func(s engineStats) bool { return s.Ended })
			if got := Eval[bool](p, `localStorage.getItem("termocode.voice") === null`); !got {
				t.Error("off is not kept")
			}
			if probs := p.Problems(); len(probs) > 0 {
				t.Errorf("page problems (CSP, Trusted Types, errors): %q", probs)
			}
		})
	}
}

// Silence goes as small gaps, not as sound: the Piper clip has speech
// and quiet; the page sends less than the raw 32 KB/s.
func TestVoiceSendsQuietAsGaps(t *testing.T) {
	e := newFakeEngine(t)
	p, c := openVoice(t, Phone, e)
	voiceToggle(t, p, c, true)
	p.WaitJS(voiceOn)
	time.Sleep(6 * time.Second)
	st := Eval[map[string]float64](p, `(() => { const s = window.__voiceStats; return { sound: s.sound, gaps: s.gaps, bytes: s.bytes, secs: (performance.now() - s.t0) / 1000 }; })()`)
	raw := st["secs"] * 32000
	t.Logf("bandwidth: %.0f sound frames, %.0f gaps in %.1f s: %.1f KB/s sent (raw PCM %.1f KB/s)", st["sound"], st["gaps"], st["secs"], st["bytes"]/st["secs"]/1000, raw/st["secs"]/1000)
	if st["gaps"] == 0 || st["bytes"] >= raw {
		t.Errorf("quiet was sent as sound: %v", st)
	}
	// the laptop still hears the whole time (gaps are silence there)
	got := e.stats().Bytes
	if float64(got) < raw*0.7 {
		t.Errorf("the program got %d bytes for %.1f s", got, st["secs"])
	}
}

// Hidden: the microphone closes at once and the program ends; shown
// again, it listens again.
func TestVoiceStopsWhenHidden(t *testing.T) {
	e := newFakeEngine(t)
	p, c := openVoice(t, Phone, e)
	voiceToggle(t, p, c, true)
	p.WaitJS(voiceOn)
	e.waitStats("no sound", func(s engineStats) bool { return s.Bytes > 0 })
	Eval[bool](p, `(Object.defineProperty(document, "hidden", { configurable: true, get: () => true }), document.dispatchEvent(new Event("visibilitychange")), true)`)
	p.WaitJS(`!window.__voiceStats.open && document.documentElement.dataset.voice === "wait"`)
	e.waitStats("the program runs while the page is hidden", func(s engineStats) bool { return s.Ended })
	Eval[bool](p, `(Object.defineProperty(document, "hidden", { configurable: true, get: () => false }), document.dispatchEvent(new Event("visibilitychange")), true)`)
	p.WaitJS(voiceOn)
}

// The link drops: the microphone closes at once; back online, the page
// listens again on the new socket.
func TestVoiceStopsWhenTheLinkDrops(t *testing.T) {
	e := newFakeEngine(t)
	p, c := openVoice(t, Phone, e)
	voiceToggle(t, p, c, true)
	p.WaitJS(voiceOn)
	old := e.waitStats("no sound", func(s engineStats) bool { return s.Pid != 0 }).Pid
	c.Drop()
	p.WaitJS(`!window.__voiceStats.open`)
	c2 := p.S.Hub.Accept(t)
	c2.Handshake(t, "c-1")
	deadline := time.Now().Add(wait)
	for syscall.Kill(old, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatal("the program runs after the link dropped")
		}
		time.Sleep(50 * time.Millisecond)
	}
	p.WaitJS(voiceOn)
	e.waitStats("no sound after the link came back", func(s engineStats) bool { return s.Pid != old && !s.Ended && s.Bytes > 0 })
}

// Another device streams: the page says so and turns hi termo off.
func TestVoiceInUseOnAnotherDevice(t *testing.T) {
	e := newFakeEngine(t)
	lock, ok := voice.TryRemoteLock(e.cfg.Dir)
	if !ok {
		t.Fatal("lock")
	}
	defer lock.Release()
	p, c := openVoice(t, Phone, e)
	voiceToggle(t, p, c, true)
	p.WaitJS(`document.querySelector(".voice-note")?.textContent === "Hi termo is in use on another device." && !("voice" in document.documentElement.dataset) && !window.__voiceStats.open`)
	shotTo(t, p, "voice-phone-busy")
}

// On last time: the page listens again at load and shows the mark; a
// new wake stops the reading.
func TestVoiceWakeRemembered(t *testing.T) {
	e := newFakeEngine(t)
	p, c := openVoice(t, Phone, e)
	voiceToggle(t, p, c, true)
	p.WaitJS(voiceOn)
	p.Reload()
	c2 := p.S.Hub.Accept(t)
	c2.Handshake(t, "c-1")
	p.WaitJS(voiceOn)
	e.wake("")
	p.WaitJS(`document.documentElement.dataset.voice === "hear"`)
}

// One run with the real engine (not on CI: S2T_BIN names the s2t
// program, S2T_WAV the clip for the fake microphone, default the s2t
// fixture "Hi termo, list my branches … yes"). The page streams the clip
// in a loop; the laptop's s2t hears it; the spoken yes sends; the
// answer is read by the real s2t speak and played. It logs the wake and
// text latency from the end of "termo" / of the words in the clip.
func TestVoiceRealEngine(t *testing.T) {
	bin := os.Getenv("S2T_BIN")
	if bin == "" {
		t.Skip("S2T_BIN is not set (the real s2t on this laptop)")
	}
	wav := os.Getenv("S2T_WAV")
	if wav == "" {
		wav = filepath.Join(filepath.Dir(filepath.Dir(bin)), "..", "tests", "fixtures", "hi_termo_list_yes.wav")
	}
	// the clip's times (s2t fixture hi_termo_list_yes.align.json), after
	// pad s of silence (the engine loads meanwhile); played once
	const pad, wakeEnd, wordsEnd = 12.0, 1.46, 2.5
	fakeMic(t, padWav(t, wav, pad)+"%noloop")
	s := StartServer(t)
	s.Hub.Voice = &webgw.VoiceStreams{Dir: t.TempDir(), Load: func() (voice.Settings, error) {
		return voice.Settings{Listen: []string{bin, "listen", "--lang", "{lang}"}, Speak: []string{bin, "speak", "--lang", "{lang}"}}, nil
	}}
	p := NewPage(t, s, Phone)
	c := p.Login("c-1")
	c.Send(t, Snap("chat", 1, chatWith(false, userMsg(0, "hi"))))
	p.WaitJS(chatView + `?.querySelector(".msg")`)
	voiceToggle(t, p, c, true)
	slow := func(js string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Minute)
		for !Eval[bool](p, js) {
			if time.Now().After(deadline) {
				t.Fatalf("timed out: %s", js)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	slow(voiceOn)
	slow(`/list my branches/i.test(` + voiceBox + `.value) && !!document.querySelector(".voice-ask")`)
	shotTo(t, p, "voice-real-ask")
	r := expectReqWithin(t, c, "chat.send", 2*time.Minute)
	var a webproto.ChatSendArgs
	_ = json.Unmarshal(r.Args, &a)
	t.Logf("sent by the spoken yes: %q", a.Text)
	c.Send(t, &webproto.Res{T: webproto.KindRes, ID: r.ID, Data: raw(map[string]any{"id": "c-1"})})
	var seq uint64 = 1
	sentAt := time.Now()
	voiceReply(t, c, &seq, 1, a.Text, md("doc", mdPara("You have two branches, main and dev.")))
	slow(`window.__voiceStats.played > 0`)
	t.Logf("reply: first sound played %.0f ms after the answer came", float64(time.Since(sentAt).Milliseconds()))
	shotTo(t, p, "voice-real-reply")
	// latency: events on the page against the clip's timeline (the fake
	// microphone plays it from when the page opened it)
	st := Eval[map[string]any](p, `window.__voiceStats`)
	t0 := st["t0"].(float64)
	var ready, wakeAt, speechAt float64
	for _, x := range st["ev"].([]any) {
		e := x.([]any)
		typ, at := e[0].(string), (e[1].(float64)-t0)/1000
		switch {
		case typ == "ready" && ready == 0:
			ready = at
		case typ == "wake" && wakeAt == 0:
			wakeAt = at
		case typ == "speech" && wakeAt != 0 && speechAt == 0:
			speechAt = at
		}
	}
	lat := func(at, mark float64) float64 { return (at - pad - mark) * 1000 }
	t.Logf("real engine: ready %.1f s after the mic opened; wake %.0f ms after \"termo\" ended; words %.0f ms after they ended", ready, lat(wakeAt, wakeEnd), lat(speechAt, wordsEnd))
	voiceToggle(t, p, c, false)
}

// padWav writes wav (16-bit PCM) with pad s of silence before it.
func padWav(t *testing.T, wav string, pad float64) string {
	t.Helper()
	b, err := os.ReadFile(wav)
	if err != nil || len(b) < 44 {
		t.Fatalf("read %s: %v", wav, err)
	}
	rate := binary.LittleEndian.Uint32(b[24:])
	ch := binary.LittleEndian.Uint16(b[22:])
	i := 12
	for i+8 <= len(b) && string(b[i:i+4]) != "data" {
		i += 8 + int(binary.LittleEndian.Uint32(b[i+4:]))
	}
	if i+8 > len(b) {
		t.Fatal("no data chunk")
	}
	data := b[i+8:]
	sil := make([]byte, int(pad*float64(rate))*int(ch)*2)
	out := append([]byte{}, b[:i]...)
	out = append(out, "data"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(sil)+len(data)))
	out = append(append(out, sil...), data...)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	p := filepath.Join(t.TempDir(), "padded.wav")
	if err := os.WriteFile(p, out, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// expectReqWithin is expectReq with a longer wait (the real engine).
func expectReqWithin(t *testing.T, c *HubConn, op string, d time.Duration) *webproto.Req {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case m := <-c.in:
			if r, ok := m.(*webproto.Req); ok && r.Op == op {
				return r
			}
		case <-deadline:
			t.Fatalf("no %s within %s", op, d)
			return nil
		}
	}
}
