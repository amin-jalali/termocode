package assets

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The browser code never builds HTML from strings and never runs code
// from strings (never-do 20). These rules scan our own sources; the built
// bundle gets the rules that still hold with the vendored library in it.

type rule struct {
	name  string
	re    *regexp.Regexp
	allow map[string]bool // source files (relative to src/) that may match, with a reason in the comment
}

var sourceRules = []rule{
	{name: "innerHTML and friends", re: regexp.MustCompile(`\b(innerHTML|outerHTML|insertAdjacentHTML|createContextualFragment|DOMParser)\b`)},
	// The one file that may name the prop is the guard that throws on it.
	{name: "dangerouslySetInnerHTML", re: regexp.MustCompile(`dangerouslySetInnerHTML`), allow: map[string]bool{"lib/safety.ts": true}},
	{name: "eval", re: regexp.MustCompile(`\beval\s*\(`)},
	{name: "Function constructor", re: regexp.MustCompile(`\bFunction\s*\(`)},
	{name: "document.write", re: regexp.MustCompile(`document\.write`)},
	{name: "string timer", re: regexp.MustCompile(`set(Timeout|Interval)\s*\(\s*["'\x60]`)},
	{name: "javascript: URL", re: regexp.MustCompile(`(?i)javascript:`)},
	{name: "external URL", re: regexp.MustCompile(`(?i)\b(https?|wss?)://`)},
	// The page's dynamic imports (lib/lazy.ts) load the editor file
	// (WEB-39), the desktop workbench, the Persian strings, the phone's
	// Home (MOB-4) and a link's sheet (link.js,
	// lib/links.ts, WEB-54); the desktop
	// editor's frame loads its Vim mode (monaco-vim.js, WEBP-1); the workbench
	// loads Add to AI Chat (aictx.js, lib/aictx.ts) and This device, Pair
	// a Device… and Devices… (device.js, lib/device.tsx). Each is a
	// fixed path.
	{name: "dynamic import", re: regexp.MustCompile(`\bimport\s*\(`), allow: map[string]bool{"lib/lazy.ts": true, "monaco/frame.ts": true, "lib/device.tsx": true, "lib/aictx.ts": true, "lib/links.ts": true, "lib/coedit.ts": true, "lib/parquet.ts": true, "lib/queue.ts": true, "lib/xterm.ts": true, "lib/tactile.ts": true, "lib/radial.ts": true, "lib/pages.ts": true, "lib/gitphone.ts": true, "lib/pterm.ts": true, "home/Home.tsx": true, "voice/boot.ts": true, "voice/main.ts": true}}, // voice/boot.ts loads voice.js, voice/main.ts the page's strings-fa.js ("hi termo")
	{name: "remote script/style", re: regexp.MustCompile(`(?i)@import|url\(\s*["']?(https?:)?//`)},
	// Only the prefs module touches localStorage, and it never holds a
	// secret; and the bookmark key of a remembered browser (WEBP-12), the
	// one secret kept past the tab, in net/devicekey.ts alone.
	// lib/tactileprefs.ts keeps the Tactile keyboard's three settings
	// (on, sound, vibration) apart, so tactile.js reads them without the page.
	{name: "localStorage", re: regexp.MustCompile(`\blocalStorage\b`), allow: map[string]bool{"lib/prefs.ts": true, "lib/tactileprefs.ts": true, "net/devicekey.ts": true, "relay/main.ts": true, "radial.ts": true, "voice/boot.ts": true, "voice/main.ts": true}}, // radial.ts: the radial's favourites and its button's spot (RM-2); voice/: "hi termo" on or off
	// Only the auth module keeps the session token, in sessionStorage.
	{name: "sessionStorage", re: regexp.MustCompile(`\bsessionStorage\b`), allow: map[string]bool{"net/auth.ts": true, "relay/main.ts": true}},
	// Network: only the auth module fetches (POST /auth), only the link opens a socket.
	{name: "fetch", re: regexp.MustCompile(`\bfetch\s*\(`), allow: map[string]bool{"net/auth.ts": true, "relay/main.ts": true}},
	{name: "WebSocket", re: regexp.MustCompile(`\bnew\s+(this\.)?(WebSocket|WS)\b|\bWebSocket\s*\(`), allow: map[string]bool{"net/link.ts": true}},
	{name: "cookies", re: regexp.MustCompile(`document\.cookie`)},
	// The terminal's paste sheet takes the browser's own paste; the page
	// never reads the clipboard (web UX 6.3).
	{name: "clipboard read", re: regexp.MustCompile(`\bclipboard\.read(Text)?\b`)},
	// OS notifications come only from lib/notify.ts, which shows fixed
	// texts from a closed list (WEB-37, never-do 14).
	{name: "notifications", re: regexp.MustCompile(`\bNotification\b|\brequestPermission\b|\bshowNotification\b`), allow: map[string]bool{"lib/notify.ts": true}},
	// No service worker of the page (WEB-35): no code of the page may
	// outlive it in the browser, so an old or poisoned copy can never run.
	// The one exception is lib/push.ts (MOB-30): it registers the
	// gateway's push-only /sw.js, which serves nothing and keeps nothing
	// (webgw/sw.js, TestServiceWorkerIsPushOnly).
	{name: "service worker", re: regexp.MustCompile(`\bserviceWorker\b|\bServiceWorker\b|\bPushManager\b`), allow: map[string]bool{"lib/push.ts": true, "lib/pushtap.ts": true}},
	// Messages only between the page and the desktop editor's frame, both
	// sides checking the other's origin and window (monaco/protocol.ts).
	// lib/popout.ts opens this page's own terminal route in a new window
	// (WEBP-13): a fixed same-origin path, no message.
	{name: "postMessage/window.open", re: regexp.MustCompile(`\b(postMessage|window\.open)\s*\(`), allow: map[string]bool{"lib/deskeditor.ts": true, "monaco/frame.ts": true, "lib/popout.ts": true, "voice/worklet.ts": true}}, // voice/worklet.ts: the mic worklet posts to its own port
	// Names from the hub or the URL (folders, topics, query keys) are never
	// keys of a plain object: "__proto__" would swap its prototype and
	// "constructor" would read Object's. Tables built from data are a Map
	// or a dict (state/dict.ts, no prototype), read with own/has (T49).
	{name: "plain object as a table", re: regexp.MustCompile(`Record<string,[^=;]*>\s*=\s*\{\s*(\}|\.\.\.)|\{\s*\[\w+:\s*string\]:[^=;]*\}\s*=\s*\{\s*(\}|\.\.\.)`)},
	{name: "the in operator on a table", re: regexp.MustCompile(`[(!&|]\s*[A-Za-z_$][\w$]*\s+in\s+[A-Za-z_$][\w$.]*\s*\)|\bfor\s*\(\s*(const|let|var)\s+[\w$]+\s+in\s`)},
}

// lintSource returns the rules text breaks; rel is the path under src/.
func lintSource(rel, text string) []string {
	var bad []string
	for _, r := range sourceRules {
		if r.allow[rel] {
			continue
		}
		if loc := r.re.FindStringIndex(text); loc != nil {
			line := strings.Count(text[:loc[0]], "\n") + 1
			bad = append(bad, rel+":"+strconv.Itoa(line)+": "+r.name)
		}
	}
	return bad
}

// lintSVG keeps static icons inert: no script, no handlers, no links,
// no foreign content; the svg namespace is the only URL.
func lintSVG(text string) string {
	text = strings.Replace(text, `xmlns="http://www.w3.org/2000/svg"`, "", 1)
	for _, r := range []*regexp.Regexp{
		regexp.MustCompile(`(?i)<script|<foreignObject|<use\b|<image\b|\bon[a-z]+\s*=|href|(?:https?|data|javascript):|@import|url\(`),
	} {
		if m := r.FindString(text); m != "" {
			return "svg has " + m
		}
	}
	return ""
}

func TestLintSVG(t *testing.T) {
	for _, bad := range []string{`<svg><script>x</script></svg>`, `<svg onload="x()"/>`, `<svg><use href="#a"/></svg>`, `<svg><image href="data:x"/></svg>`} {
		if lintSVG(bad) == "" {
			t.Errorf("lintSVG passed %q", bad)
		}
	}
}

func TestLintCatchesEachRule(t *testing.T) {
	for _, bad := range []string{
		`el.innerHTML = x`, `<div dangerouslySetInnerHTML={{__html: x}} />`, `eval("1")`,
		`new Function("return 1")`, `document.write("x")`, `setTimeout("go()", 1)`,
		`a.href = "javascript:void 0"`, `fetch("https://example.com")`, `await import("./x")`,
		`@import "x.css";`, `localStorage.setItem("t", tok)`, `sessionStorage.x = 1`,
		`document.cookie = "a=b"`, `window.open("/")`, `new DOMParser()`,
		`navigator.serviceWorker.register("/sw.js")`, `new PushManager()`,
		`new Notification("x", {body: msg})`, `Notification.requestPermission()`, `reg.showNotification("x")`,
		`fetch("/x")`, `new WebSocket("/ws")`, `navigator.clipboard.readText()`,
		`const dirs: Record<string, TreeDir> = { ...s.dirs };`, `const q: Record<string, string> = {};`,
		`const o: { [k: string]: number } = {};`, `if (p in dirs) x();`, `return !(t in seqs);`, `for (const k in obj) f(k);`,
	} {
		if len(lintSource("views/x.tsx", bad)) == 0 {
			t.Errorf("lint passed %q", bad)
		}
	}
	if got := lintSource("views/x.tsx", "const a = h(\"p\", null, text);\nel.textContent = s;\nconst d = dict<number>();\nif (!(\"data\" in v)) f();\nconst t: Record<string, number> = { \"--x\": 1 };"); len(got) != 0 {
		t.Errorf("lint refused clean code: %v", got)
	}
}

func TestSourcesFollowTheBrowserRules(t *testing.T) {
	n := 0
	err := filepath.WalkDir("src", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch filepath.Ext(path) {
		case ".ts", ".tsx", ".css", ".html", ".webmanifest":
		case ".svg":
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if bad := lintSVG(string(b)); bad != "" {
				t.Errorf("%s: %s", path, bad)
			}
			return nil
		default:
			t.Errorf("%s: unexpected file kind in src", path)
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("src", path)
		for _, bad := range lintSource(filepath.ToSlash(rel), string(b)) {
			t.Error(bad)
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no sources scanned")
	}
}

// The vendored library names a few XML namespaces; they are identifiers,
// never fetched.
var namespaceURL = regexp.MustCompile(`http://www\.w3\.org/(1998/Math/MathML|1999/xhtml|2000/svg|1999/xlink|XML/1998/namespace)`)

func TestBundleRunsNoStringCodeAndFetchesNothing(t *testing.T) {
	for _, e := range Lock() {
		if filepath.Ext(e.Path) != ".js" && filepath.Ext(e.Path) != ".css" {
			continue
		}
		b, err := os.ReadFile(e.Path) // the committed files, the kit included
		if err != nil {
			t.Fatal(err)
		}
		text := namespaceURL.ReplaceAllString(string(b), "")
		if strings.HasPrefix(e.Path, "monaco/") {
			// The vendored desktop editor, byte for byte (vendor.json). Its
			// help texts name web pages and its worker starter (a text it
			// never runs here) imports a script; its frame's policy
			// (webgw.FrameCSP) has no network and no workers, so neither can
			// load anything. The other rules hold for it too.
			text = regexp.MustCompile(`(?i)(https?|wss?):\/\/|\bimport\s*\(`).ReplaceAllString(text, "")
		}
		// The page's dynamic imports (lib/lazy.ts, lib/links.ts), fixed
		// paths; the dev-only kit shows the page's views, so it carries
		// lib/lazy.ts too (views/Chat.tsx loads home.js through it).
		if pageFile(e.Path) || e.Path == "kit.js" {
			text = strings.Replace(text, `import("/assets/editor.js")`, "", 1)
			text = strings.Replace(text, `import("/assets/workbench.js")`, "", 1)
			text = strings.Replace(text, `import("/assets/strings-fa.js")`, "", 1)
			text = strings.Replace(text, `import("/assets/home.js")`, "", 1)
			text = strings.Replace(text, `import("/assets/picker.js")`, "", 1)  // the session picker (WEB-55)
			text = strings.Replace(text, `import("/assets/link.js")`, "", 1)    // a link's sheet (WEB-54)
			text = strings.Replace(text, `import("/assets/coedit.js")`, "", 1)  // live editing together (lib/coedit.ts), a fixed path
			text = strings.Replace(text, `import("/assets/queue.js")`, "", 1)   // the phone remote's queue (lib/queue.ts), a fixed path
			text = strings.Replace(text, `import("/assets/radial.js")`, "", 1)  // the floating radial menu (lib/radial.ts), a fixed path
			text = strings.Replace(text, `import("/assets/tactile.js")`, "", 1) // the Tactile keyboard (lib/tactile.ts), a fixed path
			text = strings.Replace(text, `import("/assets/pages.js")`, "", 1)   // the phone's tool pages (lib/pages.ts), a fixed path
		}
		if pageFile(e.Path) || e.Path == "home.js" || e.Path == "workbench.js" { // the terminal engine (lib/xterm.ts), a fixed path
			text = strings.Replace(text, `import("/assets/term.js")`, "", 1)
		}
		if e.Path == "home.js" { // the phone's Git pages (lib/gitphone.ts), a fixed path
			text = strings.Replace(text, `import("/assets/gitphone.js")`, "", 1)
			text = strings.Replace(text, `import("/assets/pterm.js")`, "", 1) // the phone Term page's AI parts (lib/pterm.ts)
			text = strings.Replace(text, `import("/assets/now.js")`, "", 1)   // the phone's Now (home/Home.tsx NowSlot)
		}
		if e.Path == "kit.js" { // the kit's chat links load the link sheet as the page does (lib/links.ts)
			text = strings.Replace(text, `import("/assets/link.js")`, "", 1)
		}
		if pageFile(e.Path) || e.Path == "home.js" { // lib/push.ts (in home.js), lib/pushtap.ts: the push-only worker (MOB-30)
			text = strings.ReplaceAll(text, "navigator.serviceWorker", "")
		}
		if e.Path == "workbench.js" { // the workbench's one dynamic import: This device, Pair a Device… and Devices… (lib/device.tsx), a fixed path
			text = strings.Replace(text, `import("/assets/device.js")`, "", 1)
			text = strings.Replace(text, `import("/assets/aictx.js")`, "", 1)   // Add to AI Chat (lib/aictx.ts), a fixed path
			text = strings.Replace(text, `import("/assets/parquet.js")`, "", 1) // Export as Parquet (lib/parquet.ts), a fixed path
		}
		if e.Path == "applayout.js" || e.Path == "relay.js" { // "hi termo"'s loader (voice/boot.ts), a fixed path
			text = strings.Replace(text, `import("/assets/voice.js")`, "", 1)
		}
		if e.Path == "voice.js" { // the page's own Persian strings, a fixed path
			text = strings.Replace(text, `import("/assets/strings-fa.js")`, "", 1)
		}
		if e.Path == "monaco-frame.js" { // the frame's one dynamic import: Vim mode (WEBP-1), a fixed path
			text = strings.Replace(text, `import("/assets/monaco-vim.js")`, "", 1)
		}
		for _, r := range []*regexp.Regexp{
			regexp.MustCompile(`\beval\s*\(`), regexp.MustCompile(`\bnew Function\b|\bFunction\s*\(\s*["'\x60]`),
			regexp.MustCompile(`document\.write`), regexp.MustCompile(`\bimport\s*\(`),
			regexp.MustCompile(`(?i)(https?|wss?):\/\/`), regexp.MustCompile(`(?i)@import`),
			regexp.MustCompile(`(?i)sourceMappingURL`), regexp.MustCompile(`\bserviceWorker\b`),
		} {
			if loc := r.FindStringIndex(text); loc != nil {
				lo, hi := max(0, loc[0]-40), min(len(text), loc[1]+40)
				t.Errorf("%s matches %s near %q", e.Path, r, text[lo:hi])
			}
		}
	}
}

func TestPagesHaveNoInlineCodeOrStyle(t *testing.T) {
	scriptTag := regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
	for _, e := range Lock() {
		if filepath.Ext(e.Path) != ".html" {
			continue
		}
		b, err := os.ReadFile(e.Path) // the committed files, the kit included
		if err != nil {
			t.Fatal(err)
		}
		html := string(b)
		tags := scriptTag.FindAllStringSubmatch(html, -1)
		if len(tags) == 0 {
			t.Errorf("%s has no script tag", e.Path)
		}
		for _, m := range tags {
			if strings.TrimSpace(m[2]) != "" || !strings.Contains(m[1], `src="/assets/`) || !strings.Contains(m[1], `integrity="sha384-`) {
				t.Errorf("%s: script tag %q is inline or has no SRI", e.Path, m[0])
			}
		}
		for _, r := range []*regexp.Regexp{
			regexp.MustCompile(`(?i)<style\b`), regexp.MustCompile(`(?i)\sstyle\s*=`),
			regexp.MustCompile(`(?i)\son[a-z]+\s*=`), regexp.MustCompile(`(?i)(https?|wss?):\/\/`),
			regexp.MustCompile(`(?i)<(iframe|object|embed|base|form)\b`),
		} {
			if r.MatchString(html) {
				t.Errorf("%s matches %s", e.Path, r)
			}
		}
	}
}

// esbuild drops type-only imports without reading them and does not type
// check, so a wrong path would pass the build silently. Every relative
// import must name a real file; leaving src/ is allowed only for the
// generated protocol types, and only as a type import.
func TestRelativeImportsResolve(t *testing.T) {
	imp := regexp.MustCompile(`(?m)^\s*(import\s+type\b)?[^"'\n]*?\bfrom\s+["'](\.[^"']+)["']|^\s*import\s+["'](\.[^"']+)["']`)
	srcAbs, _ := filepath.Abs("src")
	protoAbs, _ := filepath.Abs("../../webproto/proto")
	// The page's own packages (web/packages/<name>/src) may be imported:
	// framework-free code with its own tests, bundled into a chunk.
	pkgsAbs, _ := filepath.Abs("../../../web/packages")
	err := filepath.WalkDir("src", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || (filepath.Ext(path) != ".ts" && filepath.Ext(path) != ".tsx") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// Multi-line import lists: join each import statement onto one line.
		text := regexp.MustCompile(`(?s)import\s*(type\s*)?\{[^}]*\}`).ReplaceAllStringFunc(string(b), func(s string) string {
			return strings.Join(strings.Fields(s), " ")
		})
		for _, m := range imp.FindAllStringSubmatch(text, -1) {
			spec := m[2] + m[3]
			target, _ := filepath.Abs(filepath.Join(filepath.Dir(path), spec))
			found := false
			for _, ext := range []string{"", ".ts", ".tsx", ".d.ts"} {
				if st, err := os.Stat(target + ext); err == nil && !st.IsDir() {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: import %q names no file", path, spec)
			}
			inside := strings.HasPrefix(target, srcAbs+string(filepath.Separator))
			// The Tactile keyboard is its own package (owner): tactile.js
			// (src/tactile/main.ts) alone bundles it.
			pkg := filepath.ToSlash(path) == "src/tactile/main.ts" && strings.HasPrefix(target, tactileAbs()+string(filepath.Separator))
			if rel, err := filepath.Rel(pkgsAbs, target); err == nil && !strings.HasPrefix(rel, "..") && strings.Contains(filepath.ToSlash(rel), "/src/") {
				inside = true
			}
			if !inside && !pkg && (target != protoAbs || m[1] == "") {
				t.Errorf("%s: import %q leaves src/ (only `import type` of webproto/proto may)", path, spec)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The store and the guard are pure logic: no DOM, no timers, no network.
// That keeps them replayable against the Go goldens in any JS engine
// (TestStoreReplayMatchesGo) and keeps time and I/O in one place (net/).
func TestStoreAndGuardArePure(t *testing.T) {
	impure := regexp.MustCompile(`\b(window|document|navigator|location|history|localStorage|sessionStorage|WebSocket|fetch|setTimeout|setInterval|requestAnimationFrame|Date\.now|performance|Math\.random)\b`)
	for _, dir := range []string{"src/state", "src/proto"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			// Comments may name these words.
			code := regexp.MustCompile(`(?m)//.*$|(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
			if m := impure.FindString(code); m != "" {
				t.Errorf("%s/%s uses %s; keep state and proto pure", dir, e.Name(), m)
			}
		}
	}
}

// The phone's Home (home.js, MOB-4) is built alone and gets Preact, the
// signals, the link and the page's views from the page (src/home/api.ts):
// a second Preact or a second session would split the page's state. So
// its sources import types only from the page, and code only from each
// other and from the pure helpers below.
var homePure = map[string]bool{"state/home.ts": true, "state/dict.ts": true, "state/cards.ts": true, "state/tasks.ts": true, "state/git.ts": true, "state/route.ts": true, "lib/actions.ts": true}

// homeShared are the phone views that came into src/home with the merge
// into one home.js (All tools MOBUX-5, context chips MOBUX-3, Customize
// MOBUX-16, Research MOB-11, the view preview MOBUX-15). home.js now
// shares the page's modules through its shared chunks (cmd/webbuild
// TestBuild*HomeChunk: one Preact, one session), so these may import the
// page's code; the MOB-4 Home itself still goes through its host.
var homeShared = map[string]bool{"home/AllTools.tsx": true, "home/AllToolsView.tsx": true, "home/ChipRow.tsx": true,
	"home/CustomizeSheet.tsx": true, "home/ResearchSources.tsx": true, "home/ViewPreview.tsx": true}

var importLine = regexp.MustCompile(`(?m)^\s*(import|export)\s+(type\s+)?[^;]*?\bfrom\s+"([^"]+)"`)

// homeImportsBad returns the code imports of a Home source (rel, under
// src/) that are not allowed.
func homeImportsBad(rel, text string) []string {
	var bad []string
	if homeShared[rel] {
		return nil
	}
	for _, m := range importLine.FindAllStringSubmatch(text, -1) {
		if m[2] != "" {
			continue // types only: nothing of the page's code comes along
		}
		target := m[3]
		if !strings.HasPrefix(target, ".") {
			bad = append(bad, rel+": imports "+target)
			continue
		}
		to := filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(rel), target)))
		to = strings.TrimSuffix(strings.TrimSuffix(to, ".ts"), ".tsx")
		if strings.HasPrefix(to, "home/") || homePure[to+".ts"] {
			continue
		}
		bad = append(bad, rel+": imports "+target)
	}
	return bad
}

func TestHomeImportsCatch(t *testing.T) {
	for _, bad := range []string{`import { h } from "preact";`, `import { signal } from "@preact/signals";`, `import { link } from "../session";`, `import { t } from "../strings";`, `export { x } from "../lib/router";`} {
		if len(homeImportsBad("home/x.tsx", bad)) == 0 {
			t.Errorf("passed %q", bad)
		}
	}
	for _, ok := range []string{`import type { HomeHost } from "./api";`, `import type { Card } from "../../../../webproto/proto";`, `import { h, H } from "./jsx";`, `import { mergeStream } from "../state/home";`, `import { dict } from "../state/dict";`} {
		if got := homeImportsBad("home/x.tsx", ok); len(got) != 0 {
			t.Errorf("refused %q: %v", ok, got)
		}
	}
}

func TestHomeChunkImportsNoState(t *testing.T) {
	n := 0
	err := filepath.WalkDir("src/home", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("src", path)
		for _, bad := range homeImportsBad(filepath.ToSlash(rel), string(b)) {
			t.Error(bad)
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for f := range homePure {
		b, err := os.ReadFile(filepath.Join("src", f))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range importLine.FindAllStringSubmatch(string(b), -1) {
			if m[2] == "" && !homePure[filepath.ToSlash(filepath.Join(filepath.Dir(f), m[3]))+".ts"] {
				t.Errorf("%s: a pure helper of the Home imports %s", f, m[3])
			}
		}
	}
	if n == 0 {
		t.Fatal("no Home sources scanned")
	}
}

// The page registers one worker only, the gateway's push-only /sw.js
// (MOB-30), with the site as its scope; ?l= is the page's language
// (NEW-9), nothing else. Under Trusted Types the URL comes from the one
// policy "sw", which passes only /sw.js?l=en or ?l=fa (WEBP-10 finding).
func TestPushRegistersOnlyTheGatewayWorker(t *testing.T) {
	b, err := os.ReadFile("src/lib/push.ts")
	if err != nil {
		t.Fatal(err)
	}
	reg := regexp.MustCompile(`\.register\((.*)\)`).FindAllStringSubmatch(string(b), -1)
	if len(reg) != 1 || reg[0][1] != `swURL("/sw.js?l=" + lang.value), { scope: "/" }` {
		t.Errorf("lib/push.ts registers %v, want only /sw.js through swURL", reg)
	}
	for _, want := range []string{`createPolicy("sw"`, "SW_URL.test(u)", `const SW_URL = /^\/sw\.js\?l=(en|fa)$/;`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("lib/push.ts has no %s", want)
		}
	}
}

// pageFile is one of the page's first files: app.js and its shared
// chunks (app-chunk.js, app-chunk-2.js, …: the build may split the shared
// code in more than one, cmd/webbuild sharedChunkNames).
func pageFile(p string) bool {
	return p == "app.js" || regexp.MustCompile(`^app-chunk(-[0-9]+)?\.js$`).MatchString(p)
}
