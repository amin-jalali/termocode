package assets

import (
	"io/fs"
	"strings"
	"testing"
)

// budgetVoice is "hi termo", the voice wake (voice.js and voice.css),
// gzipped. Only a page with the voice wake on loads it.
const budgetVoice = 6 << 10

// Spec ("hi termo", owner 2026-11-29): the voice wake is voice.js and
// voice.css alone. voice/boot.ts, run by applayout.js and relay.js before
// app.js, loads it only when it is on; the page's first files, the
// workbench and home.js never carry it, and voice.js imports no value of
// the page (only the page's own strings-fa.js, by its fixed path).
func TestVoiceChunkStandsAlone(t *testing.T) {
	for _, f := range []string{"voice.js", "voice.css"} {
		if _, err := fs.Stat(FS(), f); err != nil {
			t.Fatalf("no %s: %v", f, err)
		}
	}
	js := readBuilt(t, "voice.js")
	for _, want := range []string{"/assets/voice.css", "/assets/voicemic.js", "getUserMedia", "Send?", "termocode.voice"} {
		if !strings.Contains(js, want) {
			t.Errorf("voice.js lacks %q", want)
		}
	}
	// owner 2026-11-30: the laptop's engine hears, not the browser's or
	// the phone's own speech input
	for _, bad := range []string{"SpeechRecognition", "speechSynthesis", "TermocodeSpeech"} {
		if strings.Contains(js, bad) {
			t.Errorf("voice.js still uses %q", bad)
		}
	}
	if mic := readBuilt(t, "voicemic.js"); !strings.Contains(mic, `registerProcessor("tc-mic"`) || strings.Contains(mic, "import") {
		t.Error("voicemic.js is not the mic worklet alone")
	}
	if strings.Count(js, "import(") != 1 || !strings.Contains(js, `import("/assets/strings-fa.js")`) {
		t.Error(`voice.js imports something besides the page's own strings-fa.js`)
	}
	for _, bad := range []string{"import ", "app-chunk"} {
		if strings.Contains(js, bad) {
			t.Errorf("voice.js imports something (%q): it needs no value of the page", bad)
		}
	}
	for _, f := range append(pageNames(t), "workbench.js", "home.js", "radial.js", "index.html") {
		if b := readBuilt(t, f); strings.Contains(b, "voice.js") || strings.Contains(b, "voicemic.js") {
			t.Errorf("%s names voice.js or carries its code", f)
		}
	}
	for _, f := range []string{"applayout.js", "relay.js"} {
		if !strings.Contains(readBuilt(t, f), `import("/assets/voice.js")`) {
			t.Errorf("%s does not load /assets/voice.js", f)
		}
	}
	// The toggles only send the event: the ✦ menu's "hi termo" and the
	// workbench's command.
	if !strings.Contains(readBuilt(t, "radial.js"), `"termocode-voice"`) || !strings.Contains(readBuilt(t, "workbench.js"), `"termocode-voice"`) {
		t.Error("the ✦ menu or the workbench's command does not turn hi termo on")
	}
	if css := readBuilt(t, "voice.css"); !strings.Contains(css, "data-voice") || !strings.Contains(css, ".rm-fab") || !strings.Contains(css, ".voice-bubble") {
		t.Error("voice.css does not mark the ✦ button or draw the bubble")
	}
	n := gzSize(t, "voice.js") + gzSize(t, "voice.css")
	if n > budgetVoice {
		t.Errorf("voice.js + voice.css is %d B gzipped, budget %d B", n, budgetVoice)
	} else {
		t.Logf("gzipped: voice.js + voice.css %d B (when hi termo is on)", n)
	}
}

// Spec ("hi termo"): the wake phrase opens what was heard (within its
// first three words), in the spellings speech input writes, English and
// Persian; the words after it are the message. Words that only look like
// it do not wake it.
func TestVoiceWakePhrase(t *testing.T) {
	out := runJS(t, `
import { wake } from "../voice/wake";
function eq(a: unknown, b: unknown, what: string) {
  const x = JSON.stringify(a), y = JSON.stringify(b);
  if (x !== y) throw new Error(what + ": got " + x + ", want " + y);
}
const rest = (s: string) => wake(s)?.rest ?? null;
eq(rest("hi termo"), "", "bare");
eq(rest("Hi, Termo."), "", "punctuation");
eq(rest("hey thermo"), "", "hey thermo");
eq(rest("hitermo"), "", "one word");
eq(rest("hi term o"), "", "three words");
eq(rest("Hi termo, list my branches"), "list my branches", "with a message");
eq(rest("hey Thermo: run the tests."), "run the tests.", "message keeps its case");
eq(rest("ok so hi termo what changed"), "what changed", "third word");
eq(rest("های ترمو"), "", "fa hi");
eq(rest("هی ترمو"), "", "fa hey");
eq(rest("سلام ترمو، شاخه‌ها را نشان بده"), "شاخه‌ها را نشان بده", "fa hello + message");
eq(rest("سلام ترمو"), "", "fa hello");
for (const no of ["the thermostat", "hi team", "hi there", "termination", "ترمینال", "سلام ترمینال", "I said that hi termo", "", "termo"]) eq(rest(no), null, "no wake: " + no);
console.log("ok");
`, nil)
	if !strings.Contains(out, "ok") {
		t.Fatalf("harness: %s", out)
	}
}

// Spec ("hi termo"): only a short yes sends; a no (anywhere in it)
// cancels; anything else is no answer.
func TestVoiceYesNo(t *testing.T) {
	out := runJS(t, `
import { yesNo } from "../voice/wake";
function eq(a: unknown, b: unknown, what: string) {
  if (a !== b) throw new Error(what + ": got " + a + ", want " + b);
}
for (const y of ["yes", "Yes.", "yeah", "OK", "okay", "send it", "Send it!", "yes please", "بله", "آره", "بفرست"]) eq(yesNo(y), "yes", y);
for (const n of ["no", "No.", "cancel", "no thanks", "don't send", "yes no", "نه", "نفرست"]) eq(yesNo(n), "no", n);
for (const x of ["list my branches", "maybe", "", "what did you say", "yes I think we should do that now"]) eq(yesNo(x), null, x);
console.log("ok");
`, nil)
	if !strings.Contains(out, "ok") {
		t.Fatalf("harness: %s", out)
	}
}

// Spec ("hi termo"): the answer is said without its marks: a code block
// is "(code)", a link its text; a long answer stops at a sentence's end
// near 1200 letters. The voice follows the script: Persian letters are
// said in Persian.
func TestVoiceSpokenText(t *testing.T) {
	out := runJS(t, `
import { langOf, speakText } from "../voice/wake";
function eq(a: unknown, b: unknown, what: string) {
  if (a !== b) throw new Error(what + ": got " + JSON.stringify(a) + ", want " + JSON.stringify(b));
}
eq(speakText("# Branches\n\n- **main** is *clean*\n- see [the docs](http://x.test/d) and `+"`git log`"+`"), "Branches main is clean see the docs and git log", "marks");
eq(speakText("Run this:\n`+"```"+`sh\ngo test ./...\n`+"```"+`\nDone."), "Run this: (code) Done.", "code block");
eq(speakText("> quoted\n1. one\n2. two"), "quoted one two", "quote and list");
eq(speakText("keep my_var_name as is"), "keep my_var_name as is", "snake case");
const long = Array.from({ length: 80 }, (_, i) => "Sentence number " + i + " is here.").join(" ");
const s = speakText(long);
if (s.length > 1200 || s.length < 600 || !s.endsWith(".")) throw new Error("long: " + s.length + " " + s.slice(-20));
const words = speakText("word ".repeat(400));
if (words.length > 1201 || !words.endsWith("…")) throw new Error("no sentence end: " + words.length);
eq(langOf("Hello there"), "en-US", "en");
eq(langOf("سلام، شاخه main تمیز است"), "fa-IR", "fa");
console.log("ok");
`, nil)
	if !strings.Contains(out, "ok") {
		t.Fatalf("harness: %s", out)
	}
}
