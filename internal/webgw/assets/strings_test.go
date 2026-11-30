package assets

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/amin-jalali/termocode/internal/webproto"
)

// Lint of src/strings.ts (web UX 7.4, P6): every user-facing string in
// one file, short, calm, unique, no other product named, and every key
// the code uses exists.

type entry struct {
	key, text string
	line      int
	// phone: an English-only phone app string (strings.phone.ts, or a
	// page key with a phone prefix, englishOnly).
	phone bool
}

var entryRe = regexp.MustCompile(`^\s*"([^"]+)":\s*"((?:[^"\\]|\\.)*)",\s*$`)

// parseStrings reads the entries of the exported object `name` in file.
func parseStrings(t *testing.T, file, name string) []entry {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "export const "+name+" ") || strings.HasPrefix(l, "export const "+name+":") {
			start = i
			break
		}
	}
	if start < 0 {
		t.Fatalf("%s has no export const %s", file, name)
	}
	var out []entry
	for i := start + 1; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if strings.HasPrefix(l, "}") {
			return out
		}
		if l == "" || strings.HasPrefix(l, "//") {
			continue
		}
		m := entryRe.FindStringSubmatch(lines[i])
		if m == nil {
			t.Errorf("%s:%d: not one `\"key\": \"text\",` entry: %q", file, i+1, l)
			continue
		}
		out = append(out, entry{key: m[1], text: m[2], line: i + 1, phone: name == "SP" || englishOnly(m[1])})
	}
	t.Fatalf("%s: %s is not closed", file, name)
	return nil
}

// englishStrings are all English strings: the page's (strings.ts), the
// ones only the desktop workbench shows (strings.desk.ts, bundled into
// workbench.js so the phone never loads them) and the phone views'
// (strings.phone.ts, bundled into phone.js).
func englishStrings(t *testing.T) []entry {
	t.Helper()
	return append(translatedStrings(t), parseStrings(t, "src/strings.phone.ts", "SP")...)
}

// translatedStrings are the English strings that have a Persian text:
// all but the phone views' (the phone app is English only). The AI
// chat's extras ship theirs in aictx.js (src/aictx/strings.ts), the
// phone remote's queue in queue.js (src/queue/strings.ts), "hi termo" in
// voice.js (src/voice/strings.ts).
func translatedStrings(t *testing.T) []entry {
	t.Helper()
	out := append(parseStrings(t, "src/strings.ts", "S"), parseStrings(t, "src/strings.desk.ts", "SD")...)
	out = append(out, parseStrings(t, "src/aictx/strings.ts", "AS")...)
	out = append(out, parseStrings(t, "src/queue/strings.ts", "QS")...)
	out = append(out, parseStrings(t, "src/voice/strings.ts", "VS")...)
	return append(out, parseStrings(t, "src/picker/strings.ts", "PS")...)
}

// allEnglishStrings adds the phone app's lazy views' strings
// (strings.phone.ts). They follow the same voice and key rules but are
// English only (owner 2026-11-07), so the Persian tests use
// englishStrings.
func allEnglishStrings(t *testing.T) []entry {
	t.Helper()
	return englishStrings(t) // englishStrings has strings.phone.ts already
}

// bodyKeys may run to 40 words; every other string stays at 12 (P6).
func isBody(key string) bool {
	if strings.HasPrefix(key, "e.") || strings.HasPrefix(key, "err.") || strings.Contains(key, "body") {
		return true
	}
	switch key {
	case "firstrun", "chat.empty", "term.info", "term.screen_banner", "file.big", "edit.conflict",
		"card.viewonly", "runs.stop_confirm", "wait.e14",
		// notes and asks that explain what happens next (MOB-11, MOB-60, MOB-65, MOBUX-10)
		"chat.comment_note", "runs.message_hint", "wf.dry_note", "lane.what", "lane.sign_note", "lane.ask", "lane.ask_from",
		"ph.not_paired", "ph.race.merge_note":
		return true
	}
	return false
}

// otherProducts must never appear in the UI (owner rule): editors, IDEs,
// terminals and AI products. Matched as whole words, case-insensitive,
// except names that are also plain words, matched with their capital.
var otherProducts = regexp.MustCompile(`(?i)\b(vs ?code|visual studio|vim|neovim|nvim|emacs|sublime|jetbrains|intellij|goland|webstorm|xcode|eclipse|zed|copilot|chatgpt|openai|claude|anthropic|gemini|windsurf|replit|codespaces|gitpod|iterm2?|tmux|warp|termius|wezterm|alacritty|kitty|ghostty)\b`)

// otherProductsCased are names that are also plain words ("the cursor").
var otherProductsCased = regexp.MustCompile(`\b(Cursor|Atom|Helix)\b`)

func namesProduct(s string) string {
	if m := otherProducts.FindString(s); m != "" {
		return m
	}
	return otherProductsCased.FindString(s)
}

var calmBanned = regexp.MustCompile(`(?i)!|\boops\b|went wrong|\bsorry\b|\bplease\b|\berror\b|\bfailed to\b`)

func lintEntries(entries []entry) []string {
	var bad []string
	keys, texts := map[string]int{}, map[string]string{}
	keyRe := regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)*$`)
	for _, e := range entries {
		where := e.key
		if !keyRe.MatchString(e.key) {
			bad = append(bad, where+": key is not lower-case dotted words")
		}
		if _, dup := keys[e.key]; dup {
			bad = append(bad, where+": key listed twice")
		}
		keys[e.key] = e.line
		// One text, one key, within the translated strings and within the
		// English-only phone strings: a phone view may not borrow a
		// translated key (its words stay English), so the same word may
		// be in both.
		tk := e.text
		if e.phone {
			tk = "phone\x00" + e.text
		}
		if other, dup := texts[tk]; dup {
			bad = append(bad, where+": same text as "+other+"; use one key")
		}
		texts[tk] = e.key
		if strings.TrimSpace(e.text) == "" {
			bad = append(bad, where+": empty")
		}
		if m := calmBanned.FindString(e.text); m != "" {
			bad = append(bad, where+": calm copy has "+m)
		}
		if m := namesProduct(e.text); m != "" {
			bad = append(bad, where+": names another product: "+m)
		}
		words, max := len(strings.Fields(e.text)), 12
		if isBody(e.key) {
			max = 40
		}
		if words > max {
			bad = append(bad, where+": "+strconv.Itoa(words)+" words, max "+strconv.Itoa(max))
		}
		if len(e.text) > 240 {
			bad = append(bad, where+": longer than 240 bytes")
		}
		for _, ph := range regexp.MustCompile(`\{([^}]*)\}`).FindAllStringSubmatch(e.text, -1) {
			if !regexp.MustCompile(`^[a-z_]+$`).MatchString(ph[1]) {
				bad = append(bad, where+": bad placeholder {"+ph[1]+"}")
			}
		}
	}
	return bad
}

func TestStringsLintCatchesEachRule(t *testing.T) {
	for _, bad := range [][]entry{
		{{key: "a", text: "Saved!"}},
		{{key: "a", text: "Oops, something went wrong."}},
		{{key: "a", text: "Open in VS Code"}},
		{{key: "a", text: "Ask Copilot"}},
		{{key: "a", text: "Move the Cursor"}},
		{{key: "a", text: "one two three four five six seven eight nine ten eleven twelve thirteen"}},
		{{key: "a", text: "x"}, {key: "a", text: "y"}},
		{{key: "a", text: "x"}, {key: "b", text: "x"}},
		{{key: "a", text: "x", phone: true}, {key: "b", text: "x", phone: true}},
		{{key: "A.b", text: "x"}},
		{{key: "a", text: "Hi {Name}"}},
		{{key: "a", text: ""}},
	} {
		if len(lintEntries(bad)) == 0 {
			t.Errorf("lint passed %+v", bad)
		}
	}
	if got := lintEntries([]entry{{key: "x.y", text: "The cursor moves; no product here."}}); len(got) != 0 {
		t.Errorf("lint refused clean text: %v", got)
	}
}

func TestStringsFollowTheVoice(t *testing.T) {
	entries := allEnglishStrings(t)
	if len(entries) < 150 {
		t.Fatalf("only %d strings; web UX 7.4 lists more", len(entries))
	}
	for _, bad := range lintEntries(entries) {
		t.Error(bad)
	}
}

// keyLiteral is a string literal shaped like a key ("tab.chat").
var keyLiteral = regexp.MustCompile(`"([a-z][a-z0-9_]*(?:\.[a-z0-9_]+)+)"`)
var tCall = regexp.MustCompile(`\btn?\(\s*"([^"]+)"`)

func TestEveryUsedStringKeyExists(t *testing.T) {
	entries := allEnglishStrings(t)
	keys, spaces := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		keys[e.key] = true
		spaces[strings.Split(e.key, ".")[0]] = true
	}
	// The feature-local English tables (the Home MOB-4, saved views
	// MOB-71, MCP views, races) hold keys of their own; a literal may name
	// one of them. Their keys do not open a namespace of the page's.
	for _, l := range []struct{ file, name string }{{"src/home/strings.ts", "HS"}, {"src/home/savedstrings.ts", "SV"}, {"src/phone/mcp/strings.ts", "MS"}, {"src/phone/races/strings.ts", "RS"}, {"src/device/strings.ts", "PS"}, {"src/pages/strings.ts", "PG"}} {
		for _, e := range parseStrings(t, l.file, l.name) {
			keys[e.key] = true
		}
	}
	exists := func(k string) bool { return keys[k] || (keys[k+".one"] && keys[k+".other"]) }
	n := 0
	err := filepath.WalkDir("src", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Base(path) == "strings.ts" || filepath.Base(path) == "strings.desk.ts" || filepath.Base(path) == "strings.phone.ts" || !strings.HasSuffix(path, "x") && !strings.HasSuffix(path, ".ts") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range tCall.FindAllStringSubmatch(string(b), -1) {
			n++
			if !exists(m[1]) {
				t.Errorf("%s: t(%q): no such string", path, m[1])
			}
		}
		for _, m := range keyLiteral.FindAllStringSubmatch(string(b), -1) {
			if _, op := webproto.Lookup(m[1]); op {
				continue // an op name ("chat.send"), not a string key
			}
			if _, isEv := webproto.EventDataOf(m[1]); isEv {
				continue // an event kind ("search.batch")
			}
			if spaces[strings.Split(m[1], ".")[0]] && !exists(m[1]) && !strings.HasPrefix(path, "src/kit/") { // the kit's sample data names view ids
				t.Errorf("%s: %q looks like a string key but is not one", path, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no t() calls found")
	}
}

// englishOnly keys belong to the phone app, which is English only (owner
// 2026-11-07, MOBUX rules): they have no Persian text. One rule for every
// MOB/MOBUX branch: ph.* (phone shell, This phone), chips.* (Home chips),
// cust.* (Customize), item.* (Home item sheets), tools.* (All tools),
// race.* and more.races (the phone's race compare, MOB-61), lane.*
// (New lane, MOB-65), board.* and more.board (live board, MOB-18).
// strings.ts PhoneOnlyKey lists the same prefixes.
func englishOnly(key string) bool {
	if key == "more.races" || key == "more.board" {
		return true
	}
	for _, p := range []string{"ph.", "chips.", "cust.", "item.", "tools.", "race.", "lane.", "board."} {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

// The Persian file (WEB-UX-5 fills it) has exactly the English keys, so
// a new string cannot be forgotten there.
func TestPersianStringsHaveTheSameKeys(t *testing.T) {
	en := translatedStrings(t)
	fa := parseStrings(t, "src/strings.fa.ts", "FA")
	enKeys := map[string]bool{}
	for _, e := range en {
		enKeys[e.key] = true
	}
	faKeys := map[string]bool{}
	for _, e := range fa {
		faKeys[e.key] = true
		if !enKeys[e.key] {
			t.Errorf("strings.fa.ts:%d: %s is not an English key", e.line, e.key)
		}
		if strings.Contains(e.text, "!") || namesProduct(e.text) != "" {
			t.Errorf("strings.fa.ts:%d: %s breaks the voice rules", e.line, e.key)
		}
	}
	for k := range enKeys {
		if !faKeys[k] && !englishOnly(k) {
			t.Errorf("strings.fa.ts has no %s", k)
		}
	}
}

// No user-facing text hides in the components: JSX text and text-like
// attributes must come from strings.ts. The dev-only kit page (src/kit)
// shows sample data and is exempt.
var (
	jsxText  = regexp.MustCompile(`>([^<>{}]*[A-Za-z]{2,}[^<>{}]*)<`)
	jsxAttrs = regexp.MustCompile(`\b(aria-label|title|placeholder|alt|aria-description)="([^"]*[A-Za-z][^"]*)"`)
)

func hardcodedText(src string) []string {
	// Drop comments and type-only generic angle brackets on one line.
	src = regexp.MustCompile(`(?m)//.*$|(?s)/\*.*?\*/`).ReplaceAllString(src, "")
	var out []string
	for _, ix := range jsxText.FindAllStringSubmatchIndex(src, -1) {
		m := []string{src[ix[0]:ix[1]], src[ix[2]:ix[3]]}
		if ix[0] > 0 && (src[ix[0]-1] == '=' || src[ix[0]-1] == '"') {
			continue // the > of an arrow (=> Promise<T>) or of a string (">"), not a tag's end
		}
		txt := strings.TrimSpace(m[1])
		// Generic type arguments like Segmented<Theme> look like text between > and <.
		if txt == "" || regexp.MustCompile(`^[A-Za-z_][\w.]*$`).MatchString(txt) && !strings.Contains(m[0], " ") {
			continue
		}
		if strings.ContainsAny(txt, "=;(&|") {
			continue // code between comparison operators, not JSX text
		}
		out = append(out, txt)
	}
	for _, m := range jsxAttrs.FindAllStringSubmatch(src, -1) {
		out = append(out, m[1]+"="+m[2])
	}
	return out
}

func TestHardcodedTextCatches(t *testing.T) {
	for _, bad := range []string{`<p>Saved the file</p>`, `<button aria-label="Close this">x</button>`, `<input placeholder="Type here" />`} {
		if len(hardcodedText(bad)) == 0 {
			t.Errorf("passed %q", bad)
		}
	}
	for _, ok := range []string{`<p>{t("x.y")}</p>`, `<span>✦</span>`, `<span>×</span>`, `<Segmented<Theme> label={t("theme")} />`, `if (a > b && c < d) {}`, "run: (s: Spec) => Promise<Block>;", "const OPS = { gt: \">\",\n  lt: \"<\" };"} {
		if got := hardcodedText(ok); len(got) != 0 {
			t.Errorf("refused %q: %v", ok, got)
		}
	}
}

func TestComponentsHaveNoHardcodedText(t *testing.T) {
	err := filepath.WalkDir("src", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "kit" {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(path) != ".tsx" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, txt := range hardcodedText(string(b)) {
			t.Errorf("%s: text %q belongs in strings.ts", path, txt)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// phoneEnglishOnly are the mobile app's strings (Group MOB): the app is
// English only (owner 2026-11-07), so strings.fa.ts keeps their English
// text, only to have the same keys.
var phoneEnglishOnly = map[string]bool{
	"coord.title": true, "coord.task": true, "coord.profile": true, "coord.plan": true, "coord.until_done": true,
	"coord.note": true, "coord.next": true, "coord.ask": true,
	"runs.message": true, "runs.message_hint": true, "runs.to_step": true, "runs.sent": true,
	// workflows from the phone (MOB-60) and typed card forms (MOB-12)
	"wf.dry_run": true, "wf.dry_confirm": true, "wf.dry_note": true, "wf.dry_started": true,
	"wf.run_label": true, "wf.run_body": true, "wf.trust_laptop": true, "wf.broken": true,
	"card.form_required": true, "card.form_missing": true, "card.form_yes": true,
	"card.form_no": true, "card.form_pick": true, "toast.sent": true,
}

// Every Persian text is filled in, is Persian (but for the few that are
// key names, symbols or names that stay as they are), and keeps exactly
// the placeholders of its English text, so t() fills the same values.
func TestPersianStringsAreCompleteAndKeepPlaceholders(t *testing.T) {
	en := map[string]string{}
	for _, e := range englishStrings(t) {
		en[e.key] = e.text
	}
	same := map[string]bool{"connect.title": true, "toast.more": true, "more.lang.en": true, "more.lang.fa": true}
	persian := regexp.MustCompile(`[\x{0600}-\x{06FF}]`)
	ph := regexp.MustCompile(`\{[a-z_]+\}`)
	for _, e := range parseStrings(t, "src/strings.fa.ts", "FA") {
		if strings.TrimSpace(e.text) == "" {
			t.Errorf("strings.fa.ts:%d: %s is empty", e.line, e.key)
			continue
		}
		if !same[e.key] && !phoneEnglishOnly[e.key] && !strings.HasPrefix(e.key, "key.") && !persian.MatchString(e.text) {
			t.Errorf("strings.fa.ts:%d: %s is not Persian: %q", e.line, e.key, e.text)
		}
		got, want := ph.FindAllString(e.text, -1), ph.FindAllString(en[e.key], -1)
		sort.Strings(got)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("strings.fa.ts:%d: %s has placeholders %v, English has %v", e.line, e.key, got, want)
		}
	}
}

// Every "Web: …" command a string tells the user to run is a real
// palette command of the laptop (internal/app/web_tui.go), in English
// and Persian alike: a name that does not exist leaves the user stuck.
func TestStringsNameRealWebCommands(t *testing.T) {
	b, err := os.ReadFile("../../app/web_tui.go")
	if err != nil {
		t.Fatal(err)
	}
	real := map[string]bool{}
	for _, m := range regexp.MustCompile(`Title: "(Web: [^"]+)"`).FindAllStringSubmatch(string(b), -1) {
		real[m[1]] = true
	}
	if len(real) == 0 {
		t.Fatal("no Web: palette commands found in web_tui.go")
	}
	named := regexp.MustCompile(`Web: [A-Z]\w*(?: (?:in|on|to|[A-Z]\w*))*`)
	for _, f := range []struct{ file, name string }{{"src/strings.ts", "S"}, {"src/strings.desk.ts", "SD"}, {"src/strings.phone.ts", "SP"}, {"src/strings.fa.ts", "FA"}} {
		for _, e := range parseStrings(t, f.file, f.name) {
			for _, cmd := range named.FindAllString(e.text, -1) {
				if !real[cmd] {
					t.Errorf("%s:%d: %s names %q, not a palette command (have %v)", f.file, e.line, e.key, cmd, real)
				}
			}
		}
	}
}

// The phone app's strings are English only: strings.fa.ts has none of
// them, and none is also a page or workbench key.
func TestPhoneStringsAreEnglishOnly(t *testing.T) {
	phone := parseStrings(t, "src/strings.phone.ts", "SP")
	if len(phone) == 0 {
		t.Fatal("strings.phone.ts has no strings")
	}
	other := map[string]bool{}
	for _, e := range translatedStrings(t) { // strings.ts and strings.desk.ts
		other[e.key] = true
	}
	for _, e := range parseStrings(t, "src/strings.fa.ts", "FA") {
		other["fa:"+e.key] = true
	}
	for _, e := range phone {
		if other[e.key] {
			t.Errorf("strings.phone.ts:%d: %s is also in strings.ts or strings.desk.ts", e.line, e.key)
		}
		if other["fa:"+e.key] {
			t.Errorf("strings.fa.ts translates the phone string %s; the phone app is English only", e.key)
		}
	}
}
