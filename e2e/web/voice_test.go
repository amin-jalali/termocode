//go:build browser

package web

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/amin-jalali/termocode/internal/webproto"
)

// "hi termo" (owner 2026-11-29): the voice wake on the page, with a fake
// speech input and a fake voice (the test never opens a microphone). Off
// by default; on, it listens only while the page is open; "hi termo" and
// a message put the words in the chat box and ask "Send?"; only a yes
// sends; the answer to a message sent so is said aloud. The ✦ button
// (the strip's ✦ on a desktop) shows the mark.

// fakeSpeech is the browser's speech input and voice, faked:
// __voice.say(text) is one final transcript of the running recognizer,
// __voice.spoken what the page said.
const fakeSpeech = `(() => {
  const V = window.__voice = { recs: [], spoken: [], cancels: 0, starts: 0 };
  class Rec {
    constructor() { this.lang = ""; this.continuous = false; this.interimResults = true; this.onresult = this.onerror = this.onend = null; V.recs.push(this); }
    start() { V.starts++; this.live = true; }
    stop() { this.end(); }
    abort() { this.end(); }
    end() { if (!this.live) return; this.live = false; setTimeout(() => this.onend && this.onend(), 0); }
  }
  for (const k of ["SpeechRecognition", "webkitSpeechRecognition"]) Object.defineProperty(window, k, { value: Rec, configurable: true, writable: true });
  V.live = () => V.recs.filter((r) => r.live).pop() || null;
  V.say = (text) => { const r = V.live(); if (!r) return false; const res = [{ transcript: text }]; res.isFinal = true; r.onresult && r.onresult({ resultIndex: 0, results: [res] }); return true; };
  const synth = { speak(u) { V.spoken.push({ text: u.text, lang: u.lang }); setTimeout(() => u.onend && u.onend(), 0); }, cancel() { V.cancels++; } };
  Object.defineProperty(window, "speechSynthesis", { value: synth, configurable: true });
})();`

// fakeBridge is the termocode app's TermocodeSpeech bridge (Android's
// page has no speech input nor voice of its own), faked.
const fakeBridge = `(() => {
  const V = window.__voice = { spoken: [], starts: [], stops: 0, hush: 0, ls: {}, on: false, deny: false };
  for (const k of ["SpeechRecognition", "webkitSpeechRecognition", "speechSynthesis"]) Object.defineProperty(window, k, { value: undefined, configurable: true, writable: true });
  window.Capacitor = { Plugins: { TermocodeSpeech: {
    start(o) { V.starts.push(o.lang); if (V.deny) return Promise.reject({ message: "denied" }); V.on = true; return Promise.resolve(); },
    stop() { V.stops++; V.on = false; return Promise.resolve(); },
    speak(o) { V.spoken.push({ text: o.text, lang: o.lang }); return Promise.resolve(); },
    stopSpeaking() { V.hush++; return Promise.resolve(); },
    addListener(ev, cb) { V.ls[ev] = cb; return { remove() {} }; },
  } } };
  V.live = () => V.on;
  V.say = (text) => { if (!V.on || !V.ls.result) return false; V.ls.result({ text }); return true; };
})();`

// openVoice opens the chat on vp with script run before the page.
func openVoice(t *testing.T, vp Viewport, script string) (*Page, *HubConn) {
	t.Helper()
	s := StartServer(t)
	p := NewPage(t, s, vp)
	p.Do(chromedp.Func(func(ctx context.Context, tg *chromedp.Target) error {
		_, err := cdp.Call(ctx, tg, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: script})
		return err
	}))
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

// voiceSay is one thing the user says (once the page listens).
func voiceSay(p *Page, text string) {
	p.T.Helper()
	p.WaitJS(`!!window.__voice.live()`)
	if !Eval[bool](p, `window.__voice.say(`+jsq(text)+`)`) {
		p.T.Fatalf("the page does not listen: %q went nowhere", text)
	}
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

// The whole walk on a phone and a desktop: off by default; on, the mark;
// "hi termo, …" fills the box and asks; no keeps it unsent; a bare "hi
// termo" takes the next words; words that are no answer change nothing;
// yes sends and the answer is said; Enter on the ask sends too; Esc
// keeps; off takes the mark away and stops listening.
func TestVoiceWakeAsksBeforeSending(t *testing.T) {
	for _, vp := range Both {
		t.Run(vp.Name, func(t *testing.T) {
			p, c := openVoice(t, vp, fakeSpeech)
			for _, r := range p.Requests() {
				if strings.Contains(r, "voice.js") {
					t.Fatalf("voice.js loaded while hi termo is off: %s", r)
				}
			}
			if Eval[int](p, `window.__voice.starts`) != 0 || Eval[bool](p, `"voice" in document.documentElement.dataset`) {
				t.Fatal("the page listens before the user turned hi termo on")
			}

			voiceToggle(t, p, c, true)
			p.WaitJS(`document.documentElement.dataset.voice === "idle" && !!window.__voice.live()`)
			p.WaitJS(voiceMarked(vp))
			p.WaitJS(`document.querySelector(".voice-note")?.textContent.startsWith("Hi termo is on.")`)
			if got := Eval[string](p, `window.__voice.live().lang`); got != "en-US" {
				t.Errorf("the speech input listens in %q, want en-US", got)
			}
			if got := Eval[string](p, `localStorage.getItem("termocode.voice")`); got != "on" {
				t.Errorf("the choice is kept as %q, want on", got)
			}
			shotTo(t, p, "voice-"+vp.Name+"-on")

			// "hi termo, …": the words go in the box, the page asks.
			voiceSay(p, "Hi termo, list my branches")
			p.WaitJS(voiceBox + `.value === "list my branches" && document.querySelector(".voice-ask")?.textContent.includes("Send?")`)
			p.WaitJS(`document.documentElement.dataset.voice === "ask"`)
			// Just over the chat box, in its width, and never over the ✦ button.
			box := Eval[[6]float64](p, `(() => { const a = document.querySelector(".voice-ask").getBoundingClientRect(), b = `+composer+`.getBoundingClientRect(); return [a.top, a.bottom, a.left, a.right, b.top, b.left + b.width]; })()`)
			if box[1] > box[4] || box[1] < box[4]-120 || box[0] < 0 {
				t.Errorf("the ask (%.0f to %.0f) is not just over the chat box (top %.0f)", box[0], box[1], box[4])
			}
			if right := box[5]; box[3] > right+1 || box[2] < right-Eval[float64](p, composer+`.getBoundingClientRect().width`)-1 {
				t.Errorf("the ask (%.0f to %.0f) leaves the chat box's width (to %.0f)", box[2], box[3], right)
			}
			if vp.Mobile && Eval[bool](p, `(() => { const a = document.querySelector(".voice-ask").getBoundingClientRect(), f = document.querySelector(".rm-fab").getBoundingClientRect(); return a.bottom > f.top && a.top < f.bottom && a.right > f.left && a.left < f.right; })()`) {
				t.Error("the ask covers the ✦ button and its mark")
			}
			shotTo(t, p, "voice-"+vp.Name+"-ask")

			// Words that are no answer change nothing; "no" keeps the words unsent.
			voiceSay(p, "what time is it")
			noReq(t, c, 300*time.Millisecond)
			p.WaitJS(`!!document.querySelector(".voice-ask")`)
			voiceSay(p, "no")
			p.WaitJS(`!document.querySelector(".voice-ask") && document.querySelector(".voice-note")?.textContent.startsWith("Not sent.")`)
			noReq(t, c, 500*time.Millisecond)
			if got := Eval[string](p, voiceBox+`.value`); got != "list my branches" {
				t.Fatalf("after no the box holds %q", got)
			}

			// A bare "hi termo": the next words are the message.
			voiceSay(p, "hey thermo")
			p.WaitJS(`document.documentElement.dataset.voice === "hear" && document.querySelector(".voice-note")?.textContent.startsWith("Listening")`)
			voiceSay(p, "and the tags")
			p.WaitJS(voiceBox + `.value === "list my branches and the tags" && !!document.querySelector(".voice-ask")`)

			// Yes sends; the answer is said once it is whole.
			voiceSay(p, "yes")
			expectVoiceSend(t, c, "list my branches and the tags")
			p.WaitJS(voiceBox + `.value === ""`)
			var seq uint64 = 1
			block := md("codeblock")
			block["text"], block["lang"] = "git branch\n", "sh"
			voiceReply(t, c, &seq, 1, "list my branches and the tags", md("doc", mdPara("You have **two** branches:"), block, md("p", mdText("See "), map[string]any{"k": "link", "href": "https://x.test/b", "c": []any{mdText("the list")}}, mdText("."))))
			p.WaitJS(`window.__voice.spoken.length === 1`)
			said := Eval[map[string]string](p, `window.__voice.spoken[0]`)
			if said["text"] != "You have two branches: (code) See the list." || said["lang"] != "en-US" {
				t.Errorf("the page said %q", said)
			}

			// Enter on the ask sends; Esc keeps the words.
			voiceSay(p, "hi termo run the tests")
			p.WaitJS(voiceBox + `.value === "run the tests" && !!document.querySelector(".voice-ask")`)
			p.Key(kb.Enter)
			expectVoiceSend(t, c, "run the tests")
			p.WaitJS(`!document.querySelector(".voice-ask")`)
			voiceReply(t, c, &seq, 3, "run the tests", md("doc", mdPara("All tests pass.")))
			p.WaitJS(`window.__voice.spoken.length === 2 && window.__voice.spoken[1].text === "All tests pass."`)
			voiceSay(p, "hi termo commit it")
			p.WaitJS(voiceBox + `.value === "commit it" && !!document.querySelector(".voice-ask")`)
			p.Key(kb.Escape)
			p.WaitJS(`!document.querySelector(".voice-ask")`)
			noReq(t, c, 500*time.Millisecond)

			// The bubble's Send button sends too.
			voiceSay(p, "hi termo now")
			p.WaitJS(voiceBox + `.value === "commit it now" && !!document.querySelector(".voice-ask")`)
			p.TapJS(`document.querySelector(".voice-ask .btn-primary")`)
			expectVoiceSend(t, c, "commit it now")

			// Off: no mark, no listening, the choice is forgotten.
			voiceToggle(t, p, c, false)
			p.WaitJS(`!("voice" in document.documentElement.dataset) && !window.__voice.live() && !` + voiceMarked(vp))
			if got := Eval[bool](p, `localStorage.getItem("termocode.voice") === null`); !got {
				t.Error("off is not kept")
			}
			if probs := p.Problems(); len(probs) > 0 {
				t.Errorf("page problems (CSP, Trusted Types, errors): %q", probs)
			}
		})
	}
}

// On last time: the page listens again at load, before any tap, and
// shows the mark; a new "hi termo" stops the voice.
func TestVoiceWakeRemembered(t *testing.T) {
	p, c := openVoice(t, Phone, fakeSpeech)
	voiceToggle(t, p, c, true)
	p.WaitJS(`document.documentElement.dataset.voice === "idle"`)
	p.Reload()
	p.WaitJS(`document.documentElement.dataset.voice === "idle" && !!window.__voice.live()`)
	voiceSay(p, "hi termo")
	p.WaitJS(`document.documentElement.dataset.voice === "hear" && window.__voice.cancels > 0`)
}

// The termocode app's page (Android) has no speech input nor voice: the
// page uses the app's TermocodeSpeech bridge. A refused microphone turns
// hi termo off with a plain line.
func TestVoiceWakeUsesTheAppBridge(t *testing.T) {
	p, c := openVoice(t, Phone, fakeBridge)
	voiceToggle(t, p, c, true)
	p.WaitJS(`window.__voice.starts.length === 1 && window.__voice.starts[0] === "en-US" && document.documentElement.dataset.voice === "idle"`)
	p.WaitJS(voiceMarked(Phone))
	voiceSay(p, "Hi, Termo. List my branches.")
	p.WaitJS(voiceBox + `.value === "List my branches." && !!document.querySelector(".voice-ask")`)
	shotTo(t, p, "voice-app-ask")
	voiceSay(p, "send it")
	expectVoiceSend(t, c, "List my branches.")
	var seq uint64 = 1
	voiceReply(t, c, &seq, 1, "List my branches.", md("doc", mdPara("Two: main and dev.")))
	p.WaitJS(`window.__voice.spoken.length === 1 && window.__voice.spoken[0].text === "Two: main and dev." && window.__voice.spoken[0].lang === "en-US"`)

	voiceToggle(t, p, c, false)
	p.WaitJS(`window.__voice.stops > 0 && !("voice" in document.documentElement.dataset)`)
	Eval[bool](p, `(window.__voice.deny = true)`)
	voiceToggle(t, p, c, false)
	p.WaitJS(`document.querySelector(".voice-note")?.textContent.startsWith("The microphone is blocked.") && !("voice" in document.documentElement.dataset)`)
	if got := Eval[bool](p, `localStorage.getItem("termocode.voice") === null`); !got {
		t.Error("a refused microphone keeps hi termo on")
	}
}

// The app's bridge ends listening for good with "unavailable" (no
// recognizer on the device) or "network" (after its own retries): the
// page stops, says why and forgets the choice; it does not start again.
func TestVoiceWakeBridgeGivesUp(t *testing.T) {
	for _, why := range []string{"unavailable", "network"} {
		t.Run(why, func(t *testing.T) {
			p, c := openVoice(t, Phone, fakeBridge)
			voiceToggle(t, p, c, true)
			p.WaitJS(`window.__voice.starts.length === 1 && document.documentElement.dataset.voice === "idle"`)
			Eval[bool](p, `(window.__voice.on = false, window.__voice.ls.end({ error: `+jsq(why)+` }), true)`)
			p.WaitJS(`document.querySelector(".voice-note")?.textContent === "Listening stopped: ` + why + `" && !("voice" in document.documentElement.dataset)`)
			p.Holds(`window.__voice.starts.length === 1`, 1500*time.Millisecond)
			if got := Eval[bool](p, `localStorage.getItem("termocode.voice") === null`); !got {
				t.Error("hi termo stays on after the bridge gave up")
			}
		})
	}
}
