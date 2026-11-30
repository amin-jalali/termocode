package assets

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The in-page editor (WEB-39) is its own file, loaded on first edit.

// Budgets of the editor, gzipped: the editor file alone, and the whole
// page once the editor is loaded (web design open question 5: vendor the
// editor only if the page stays at most 350 KiB).
const (
	budgetEditor   = 100 << 10
	budgetWithEdit = 350 << 10
)

func TestPerfGuardEditorBudget(t *testing.T) {
	ed := gzSize(t, "editor.js")
	all := ed + gzPage(t) + gzSize(t, "app.css") + gzSize(t, "index.html")
	t.Logf("gzipped: editor.js %d B, page with the editor %d B", ed, all)
	if ed > budgetEditor {
		t.Errorf("editor.js is %d B gzipped, budget %d B", ed, budgetEditor)
	}
	if all > budgetWithEdit {
		t.Errorf("the page with the editor is %d B gzipped, budget %d B", all, budgetWithEdit)
	}
}

// The page's only dynamic imports are the editor file, the desktop
// workbench, the phone views (home.js: Home, This phone, All tools) and the Persian strings, each by a fixed path, all in
// lib/lazy.ts; the desktop editor's frame has one, its Vim mode
// (monaco-vim.js, WEBP-1); the workbench has three, Export as Parquet (parquet.js, lib/parquet.ts), Add to AI Chat
// (aictx.js, lib/aictx.ts) and This device with Pair a Device… and
// Devices… (device.js, lib/device.tsx); an editor loads live editing
// together (coedit.js, lib/coedit.ts).
func TestTheOnlyDynamicImportsAreTheEditorAndTheWorkbench(t *testing.T) {
	re := regexp.MustCompile(`\bimport\s*\(([^)]*)\)`)
	var found []string
	err := filepath.WalkDir("src", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		code := regexp.MustCompile(`(?m)//.*$|(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
		for _, m := range re.FindAllStringSubmatch(code, -1) {
			found = append(found, filepath.ToSlash(p)+" "+m[1])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(found)
	want := []string{`src/home/Home.tsx "/assets/now.js"`, `src/lib/aictx.ts "/assets/aictx.js"`, `src/lib/coedit.ts "/assets/coedit.js"`, `src/lib/device.tsx "/assets/device.js"`, `src/lib/gitphone.ts "/assets/gitphone.js"`, `src/lib/lazy.ts "/assets/editor.js"`, `src/lib/lazy.ts "/assets/home.js"`, `src/lib/lazy.ts "/assets/picker.js"`, `src/lib/lazy.ts "/assets/strings-fa.js"`, `src/lib/lazy.ts "/assets/workbench.js"`, `src/lib/links.ts "/assets/link.js"`, `src/lib/pages.ts "/assets/pages.js"`, `src/lib/parquet.ts "/assets/parquet.js"`, `src/lib/pterm.ts "/assets/pterm.js"`, `src/lib/queue.ts "/assets/queue.js"`, `src/lib/radial.ts "/assets/radial.js"`, `src/lib/tactile.ts "/assets/tactile.js"`, `src/lib/xterm.ts "/assets/term.js"`, `src/monaco/frame.ts "/assets/monaco-vim.js"`, `src/voice/boot.ts "/assets/voice.js"`, `src/voice/main.ts "/assets/strings-fa.js"`}
	if strings.Join(found, "\n") != strings.Join(want, "\n") {
		t.Errorf("dynamic imports %q, want only home/Home.tsx loading /assets/now.js (the phone's Now), lib/lazy.ts loading /assets/editor.js, /assets/home.js, /assets/picker.js, /assets/strings-fa.js and /assets/workbench.js, lib/aictx.ts loading /assets/aictx.js, lib/coedit.ts loading /assets/coedit.js (live editing together, G-COL), lib/device.tsx loading /assets/device.js, lib/gitphone.ts loading /assets/gitphone.js (the phone's Git pages), lib/links.ts loading /assets/link.js, lib/parquet.ts loading /assets/parquet.js, lib/pterm.ts loading /assets/pterm.js (the phone Term page's AI parts), lib/queue.ts loading /assets/queue.js, lib/radial.ts loading /assets/radial.js (the floating radial menu), lib/tactile.ts loading /assets/tactile.js, lib/xterm.ts loading /assets/term.js (the terminal engine), monaco/frame.ts loading /assets/monaco-vim.js, voice/boot.ts loading /assets/voice.js (\"hi termo\") and voice/main.ts the page's own /assets/strings-fa.js", found)
	}
}

// The editor's syntax classes (inside its shadow root) are the read
// view's: same classes, same properties, same tokens.
func TestEditorHlStylesMatchTheReadView(t *testing.T) {
	css, err := os.ReadFile("src/styles/hl.css")
	if err != nil {
		t.Fatal(err)
	}
	ts, err := os.ReadFile("src/editor/hlstyle.ts")
	if err != nil {
		t.Fatal(err)
	}
	var a, b []string
	for _, m := range regexp.MustCompile(`(\.hl-[a-z]+)\s*\{([^}]*)\}`).FindAllStringSubmatch(string(css), -1) {
		for _, d := range strings.Split(m[2], ";") {
			if kv := strings.SplitN(strings.TrimSpace(d), ":", 2); len(kv) == 2 {
				a = append(a, m[1]+" "+strings.TrimSpace(kv[0])+"="+strings.TrimSpace(kv[1]))
			}
		}
	}
	camel := regexp.MustCompile(`[A-Z]`)
	for _, m := range regexp.MustCompile(`"(\.hl-[a-z]+)":\s*\{([^}]*)\}`).FindAllStringSubmatch(string(ts), -1) {
		for _, kv := range regexp.MustCompile(`(\w+):\s*"([^"]*)"`).FindAllStringSubmatch(m[2], -1) {
			prop := camel.ReplaceAllStringFunc(kv[1], func(s string) string { return "-" + strings.ToLower(s) })
			b = append(b, m[1]+" "+prop+"="+kv[2])
		}
	}
	sort.Strings(a)
	sort.Strings(b)
	if len(a) == 0 || strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Errorf("hl.css and editor/hlstyle.ts differ:\ncss:\n%s\nts:\n%s", strings.Join(a, "\n"), strings.Join(b, "\n"))
	}
}
