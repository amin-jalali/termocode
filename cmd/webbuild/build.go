package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"github.com/amin-jalali/termocode/internal/webgw/assets/manifest"
)

// page is one HTML page and its bundle: src/<Entry> is bundled into
// <Name>.js (and <Name>.css when it imports CSS), src/<Template> becomes
// <HTML> with the SRI values filled in.
type page struct {
	Name     string
	Entry    string
	Template string
	HTML     string
	// CSSOnly: the entry only gathers stylesheets; only <Name>.css is kept.
	CSSOnly bool
	// With are more entries built in the same split build: the modules
	// they share with this one go to <Name>-chunk.js, loaded once, so a
	// module (Preact, the session, the strings) has one copy in the page.
	With []page
}

// workbenchChunk is the desktop workbench (workbench.js): its layout and
// the views only a wide screen shows (debug, testing, services, the
// commit graph, merge and rebase editors, pull requests, agent
// worktrees, the data grid, settings). app.js loads it with its second
// dynamic import (lib/lazy.ts) on a desktop only, so a phone never
// waits for it nor counts it in its budget. It shares app.js's modules
// through app-chunk.js, which index.html preloads with its SRI.
var workbenchChunk = page{Name: "workbench", Entry: "workbench.tsx"}

// homeChunk is the phone's own views (home.js, mobile plan Q4): This
// phone (MOBUX-20) and the Home (MOB-4). app.js loads it with a dynamic
// import (lib/lazy.ts) on a phone only, when one of them opens, so the
// desktop never requests it and app.js does not grow. It shares the
// page's modules through app-chunk.js, like the workbench. MOB-4's Home
// (src/home/) and the All tools menu (MOBUX-5, once its own phone.js)
// are in it too: one phone chunk. The Home still gets its views through
// init(host).
var homeChunk = page{Name: "home", Entry: "home.tsx"}

// pickerChunk is the session picker (picker.js, WEB-55): the list of
// running sessions shown once after a passkey sign-in. app.js loads it
// with a dynamic import (lib/lazy.ts) only in that step, so the page's
// first files do not carry it. It shares the page's modules through
// app-chunk.js.
var pickerChunk = page{Name: "picker", Entry: "picker/main.tsx"}

// pagesChunk is the phone's tool pages redrawn from the page sheets
// (pages.js and pages.css, UI pages: Settings, Run and Debug), built
// alone: the page loads it with its one dynamic import (lib/pages.ts) on
// a phone or tablet, when one opens, links pages.css first, and gives it
// Preact, the session and its views through init (pages/host.ts). It
// imports no value of the page, so the page's first files, its shared
// chunks and home.js do not grow.
var pagesChunk = page{Name: "pages", Entry: "pages/main.tsx"}

var appPage = page{Name: "app", Entry: "main.tsx", Template: "index.html", HTML: "index.html", With: []page{workbenchChunk, homeChunk}}

// editorChunk is the in-page editor (WEB-39): CodeMirror and its glue,
// built alone (no Preact) into editor.js. app.js loads it with its one
// dynamic import, only when the user starts editing.
var editorChunk = page{Name: "editor", Entry: "editor/main.ts"}

// persianChunk is the Persian strings (strings-fa.js), built alone: the
// page loads them with a dynamic import (lib/lazy.ts) only when the UI
// language is Persian, so the phone's first files carry English only.
var persianChunk = page{Name: "strings-fa", Entry: "strings.fa.ts"}

// monacoAMD and monacoFrame are the desktop editor (web workbench): the
// vendored editor runs in a frame of its own (monaco.html, with its own
// CSP); monaco-amd.js is the small module registry its plain scripts
// define themselves in, monaco-frame.js the glue that talks to the page.
var (
	monacoAMD   = page{Name: "monaco-amd", Entry: "monaco/amd.ts"}
	monacoFrame = page{Name: "monaco-frame", Entry: "monaco/frame.ts", Template: "monaco/frame.html", HTML: "monaco.html"}
)

// monacoVim is Vim mode of the desktop editor (WEBP-1), built alone into
// monaco-vim.js: the frame loads it with its one dynamic import only when
// Vim mode is on, so an editor without Vim mode never loads it.
var monacoVim = page{Name: "monaco-vim", Entry: "monaco/vim.ts"}

// deviceChunk is the desktop's This device page with Pair a Device… and
// Devices… (device.js), built alone: the workbench loads it with its one
// dynamic import (lib/device.tsx) when one of them opens, and gives it
// the page's Preact, sheet, link and fields (it imports no value of the
// page), so neither the phone's page nor workbench.js carries it.
var deviceChunk = page{Name: "device", Entry: "device.tsx"}

// aictxChunk is Add to AI Chat (aictx.js), built alone: the workbench
// loads it with its one dynamic import (lib/aictx.ts) the first time the
// user adds an item to the AI chat. It imports types only from the page
// and gets Preact and the session through init (aictx/api.ts), so it
// holds no second copy of either and workbench.js does not grow.
var aictxChunk = page{Name: "aictx", Entry: "aictx/main.tsx"}

// linkChunk is a link's confirm sheet (link.js): Open for a web link,
// Forward port for a localhost one, and the port preview's request and
// its fwd.ready (WEB-54). Built alone: the page loads it with a dynamic
// import (lib/links.ts) the first time a link is tapped and gives it
// Preact, the sheet, the link, the strings and the toasts, so it holds no
// second copy of any and the page's first files do not carry it.
var linkChunk = page{Name: "link", Entry: "link.ts"}

// coeditChunk is live editing together (coedit.js, G-COL): the editor's
// sync with the laptop, the merge of both sides' typing and the other
// people's carets, built alone. The page loads it with the editor
// (lib/coedit.ts) and gives it its signals and link; it imports nothing.
var coeditChunk = page{Name: "coedit", Entry: "coedit/main.ts"}

// parquetChunk is Export as Parquet of the database grid (parquet.js), built
// alone: the workbench loads it with its one dynamic import (lib/parquet.ts)
// on first use and gives it the link and the download (it imports no value
// of the page), so the workbench, whose budget is full, only holds the menu
// entry.
var parquetChunk = page{Name: "parquet", Entry: "parquet.ts"}

// queueChunk is the phone remote's queue (queue.js, CMP-46), built alone:
// the page loads it with its one dynamic import (lib/queue.ts) when the
// laptop's AI is busy or a message waits, and gives it Preact's h, the
// link and the strings (it imports no value of the page).
var queueChunk = page{Name: "queue", Entry: "queue/main.tsx"}

// termChunk is the terminal engine (term.js): xterm.js and its fit
// addon with the glue that draws the laptop's rows (xterm/main.ts), built
// alone. The phone's and the desktop's terminal load it with a dynamic
// import (lib/xterm.ts) when a terminal opens, with its stylesheet
// (term.css, bundled from the vendored xterm.css); it imports no value of
// the page, so neither app.js nor workbench.js carries it.
var termChunk = page{Name: "term", Entry: "xterm/main.ts"}

// tactileChunk is the Tactile Code on-screen keyboard (tactile.js and
// tactile.css): the package in web/packages/tactile-keyboard, built alone.
// The page loads it with its one dynamic import (lib/tactile.ts) on a
// touch device with the keyboard on, links tactile.css then, and gives it
// nothing: it imports no value of the page.
var tactileChunk = page{Name: "tactile", Entry: "tactile/main.ts"}

// radialChunk is the floating radial menu (radial.js and radial.css): the
// package in web/packages/radial-menu with termocode's actions, built
// alone. The page loads it with its one dynamic import (lib/radial.ts)
// on a touch phone or tablet and gives it the page's ops (radial.js links
// radial.css itself): it imports no value of the page.
var radialChunk = page{Name: "radial", Entry: "radial.ts"}

// gitphoneChunk is the phone's Git pages (gitphone.js and gitphone.css):
// the changes, the commit sheet, branches and history, a file's diff.
// Built alone: home.js loads it with its one dynamic import
// (lib/gitphone.ts) when the phone opens Git, links gitphone.css then,
// and gives it the page's Preact, link, router and sheets (gitphone/api.ts),
// so it imports no value of the page and neither app.js nor home.js grows.
var gitphoneChunk = page{Name: "gitphone", Entry: "gitphone/main.tsx"}

// ptermChunk is the phone Term page's AI parts (pterm.js): the chips and
// the Ask AI to write a command field above the keys, and the menu of a
// long press on lines. Built alone: home.js loads it with its one dynamic
// import (lib/pterm.ts) when the terminal opens and gives it the page's
// Preact, link, chat refs and menus (pterm/api.ts), so it imports no
// value of the page and neither app.js nor home.js grows. Its styles are
// in term.css, which the terminal loads first.
var ptermChunk = page{Name: "pterm", Entry: "pterm/main.tsx"}

// nowChunk is the phone's Now (now.js and now.css): Home = Now, See all,
// Why this?, Later and the rules. Built alone: home.js loads it with its
// one dynamic import once the laptop's inbox carries the Now info and
// gives it the Home's host, so it imports no value of the page and
// neither app.js nor home.js grows.
var nowChunk = page{Name: "now", Entry: "now/main.tsx"}

// voiceChunk is "hi termo", the voice wake (voice.js and voice.css),
// built alone: voice/boot.ts (run by applayout.js and relay.js before
// app.js) loads it with its one dynamic import only when the voice wake
// is on, and voice.js links voice.css itself. It imports no value of the
// page (it types into the chat box and presses its Send as the user
// does), so app.js, workbench.js and home.js do not grow.
var voiceChunk = page{Name: "voice", Entry: "voice/main.ts"}

// voiceMic is "hi termo"'s microphone worklet (voicemic.js): voice.js
// adds it to its AudioContext (audioWorklet.addModule), a file of its
// own as a worklet needs; it imports nothing.
var voiceMic = page{Name: "voicemic", Entry: "voice/worklet.ts"}

// deskChunk is the desktop workbench's stylesheet (desk.css): index.html
// links it for wide screens only (media="(min-width: 1200px)"), so a
// phone neither waits for it nor counts it in its budget.
var deskChunk = page{Name: "desk", Entry: "desk.ts", CSSOnly: true}

// appLayoutChunk is the termocode app's phone layout (applayout.js): when
// the app's bridge asks for it, every width check of the page sees a
// phone. index.html runs it before app.js, by its SRI; it imports
// nothing, so app.js does not grow.
var appLayoutChunk = page{Name: "applayout", Entry: "applayout.ts"}

// relayPage is the page the relay serves (relay.html, ADR 0022): relay.js
// opens the end-to-end tunnel to the laptop and puts the laptop's own
// paths through it, then loads app.js by its SRI hash (relay.html's
// termocode-app meta). Built after appPage, whose files it names; the
// laptop's own page never loads relay.js.
var relayPage = page{Name: "relay", Entry: "relay/main.ts", Template: "relay/relay.html", HTML: "relay.html"}

// chunkPaths are the only dynamic imports a page may make.
var chunkPaths = map[string]bool{"/assets/" + editorChunk.Name + ".js": true, "/assets/" + workbenchChunk.Name + ".js": true, "/assets/" + homeChunk.Name + ".js": true, "/assets/" + linkChunk.Name + ".js": true, "/assets/" + persianChunk.Name + ".js": true, "/assets/" + monacoVim.Name + ".js": true, "/assets/" + deviceChunk.Name + ".js": true, "/assets/" + aictxChunk.Name + ".js": true, "/assets/" + pickerChunk.Name + ".js": true, "/assets/" + coeditChunk.Name + ".js": true, "/assets/" + parquetChunk.Name + ".js": true, "/assets/" + queueChunk.Name + ".js": true, "/assets/" + termChunk.Name + ".js": true, "/assets/" + tactileChunk.Name + ".js": true, "/assets/" + radialChunk.Name + ".js": true, "/assets/" + pagesChunk.Name + ".js": true, "/assets/" + gitphoneChunk.Name + ".js": true, "/assets/" + ptermChunk.Name + ".js": true, "/assets/" + nowChunk.Name + ".js": true, "/assets/" + voiceChunk.Name + ".js": true}

// kitPage is the component kit (WEB-UX-1). It is always built, so CI keeps
// it fresh, but only a webdev build embeds and serves it.
var kitPage = page{Name: "kit", Entry: "kit/main.tsx", Template: "kit/kit.html", HTML: "kit.html"}

// Build bundles the sources under dir/src with the vendored libraries of
// dir/vendor and returns every output file by its name in dir, the lock
// included. Nothing is written. Bare imports resolve only to vendored
// files; anything else (a package that is not vendored, a URL) fails.
func Build(dir string) (map[string][]byte, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	vendorDir := filepath.Join(abs, "vendor")
	pkgs, err := manifest.VerifyVendor(vendorDir)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{"licenses.txt": licenses(vendorDir, pkgs)}
	if err := copyStatic(filepath.Join(abs, "src", "static"), out); err != nil {
		return nil, err
	}
	if err := copyFonts(filepath.Join(abs, "fonts"), out); err != nil {
		return nil, err
	}
	if err := copyServed(vendorDir, pkgs, out); err != nil {
		return nil, err
	}
	for _, p := range []page{deskChunk, appLayoutChunk, appPage, relayPage, editorChunk, persianChunk, deviceChunk, aictxChunk, pickerChunk, linkChunk, coeditChunk, parquetChunk, queueChunk, termChunk, tactileChunk, radialChunk, pagesChunk, gitphoneChunk, ptermChunk, nowChunk, voiceChunk, voiceMic, monacoAMD, monacoVim, monacoFrame, kitPage} {
		if p.Name != appPage.Name {
			if _, err := os.Stat(filepath.Join(abs, "src", p.Entry)); errors.Is(err, os.ErrNotExist) {
				continue // a folder without the kit or the editor (test fixtures)
			}
		}
		if err := buildPage(abs, vendorDir, pkgs, p, out); err != nil {
			return nil, err
		}
	}
	out[manifest.LockFile] = []byte(manifest.FormatLock(out))
	return out, nil
}

func buildPage(abs, vendorDir string, pkgs []manifest.Package, p page, out map[string][]byte) error {
	entries := []api.EntryPoint{{InputPath: filepath.Join("src", p.Entry), OutputPath: p.Name}}
	var with []page
	for _, w := range p.With {
		if _, err := os.Stat(filepath.Join(abs, "src", w.Entry)); errors.Is(err, os.ErrNotExist) {
			continue // a folder without the workbench (test fixtures)
		}
		with = append(with, w)
		entries = append(entries, api.EntryPoint{InputPath: filepath.Join("src", w.Entry), OutputPath: w.Name})
	}
	p.With = with
	res := api.Build(api.BuildOptions{
		AbsWorkingDir:       abs,
		EntryPointsAdvanced: entries,
		Outdir:              filepath.Join(abs, "out"),
		Splitting:           len(p.With) > 0,
		ChunkNames:          p.Name + "-[name]-[hash]", // renamed to app-chunk.js, app-chunk-2.js, … (sharedChunkNames)
		Bundle:              true,
		Write:               false,
		Format:              api.FormatESModule,
		Platform:            api.PlatformBrowser,
		Target:              api.ES2020,
		MinifyWhitespace:    true,
		MinifyIdentifiers:   true,
		MinifySyntax:        true,
		TreeShaking:         api.TreeShakingTrue,
		Charset:             api.CharsetUTF8,
		LegalComments:       api.LegalCommentsNone,
		Sourcemap:           api.SourceMapNone,
		JSX:                 api.JSXTransform,
		JSXFactory:          "h",
		JSXFragment:         "Fragment",
		Banner:              map[string]string{"css": "/* termocode web UI */"},
		Metafile:            true,
		LogLevel:            api.LogLevelSilent,
		Plugins:             []api.Plugin{vendorOnly(vendorDir, pkgs)},
	})
	if len(res.Errors) > 0 {
		msgs := api.FormatMessages(res.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage})
		return errors.New(strings.Join(msgs, ""))
	}
	used, err := usedPackages(res.Metafile, vendorDir, pkgs)
	if err != nil {
		return err
	}
	rename := sharedChunkNames(p.Name, res.OutputFiles)
	for _, f := range res.OutputFiles {
		name := filepath.Base(f.Path)
		if n, ok := rename[name]; ok {
			name = n
		}
		if _, dup := out[name]; dup {
			return fmt.Errorf("webbuild: two outputs named %s", name)
		}
		body := f.Contents
		for from, to := range rename {
			body = bytes.ReplaceAll(body, []byte("./"+from), []byte("./"+to))
		}
		if filepath.Ext(name) == ".js" {
			body = append([]byte(banner(used)+"\n"), body...)
		}
		out[name] = body
	}
	if p.CSSOnly {
		delete(out, p.Name+".js")
		if _, ok := out[p.Name+".css"]; !ok {
			return fmt.Errorf("webbuild: %s built no %s.css", p.Entry, p.Name)
		}
		return nil
	}
	if _, ok := out[p.Name+".js"]; !ok {
		return fmt.Errorf("webbuild: %s built no %s.js", p.Entry, p.Name)
	}
	for _, w := range p.With {
		if _, ok := out[w.Name+".js"]; !ok {
			return fmt.Errorf("webbuild: %s built no %s.js", w.Entry, w.Name)
		}
		if _, ok := out[w.Name+".css"]; ok {
			return fmt.Errorf("webbuild: %s imports a style sheet; desk.ts gathers the desktop's, app.css the phone's", w.Entry)
		}
	}
	if p.Template == "" {
		return nil // a chunk: no page of its own
	}
	tpl, err := os.ReadFile(filepath.Join(abs, "src", p.Template))
	if err != nil {
		return err
	}
	html, err := fillSRI(string(tpl), out)
	if err != nil {
		return fmt.Errorf("webbuild: %s: %w", p.Template, err)
	}
	out[p.HTML] = []byte(html)
	return nil
}

// copyServed copies the vendored files a package serves as they are
// (vendor.json "serve") to the output under their served names.
func copyServed(vendorDir string, pkgs []manifest.Package, out map[string][]byte) error {
	for _, p := range pkgs {
		for name, file := range p.Serve {
			b, err := os.ReadFile(filepath.Join(vendorDir, p.Dir, filepath.FromSlash(file)))
			if err != nil {
				return err
			}
			if _, dup := out[name]; dup {
				return fmt.Errorf("webbuild: two outputs named %s", name)
			}
			out[name] = b
		}
	}
	return nil
}

// copyStatic copies the files of src/static (icons, the app manifest) to
// the output as they are. Only SVG and the manifest are allowed; the lint
// test keeps the SVG free of scripts, and the manifest must be JSON that
// names no other site.
func copyStatic(dir string, out map[string][]byte) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if e.IsDir() || (ext != ".svg" && e.Name() != "manifest.webmanifest") {
			return fmt.Errorf("webbuild: src/static/%s: only .svg files and manifest.webmanifest may be static", e.Name())
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		if ext == ".webmanifest" {
			if err := checkManifest(b); err != nil {
				return fmt.Errorf("webbuild: src/static/%s: %w", e.Name(), err)
			}
		}
		out[e.Name()] = b
	}
	return nil
}

// checkManifest accepts JSON only, with no URL that leaves the site.
func checkManifest(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://|"//`).Match(b) {
		return errors.New("names another site")
	}
	return nil
}

// fontsRecord is fonts/fonts.json: the symbol fonts of the terminal view
// (WEB-58) and the hash of each file.
type fontsRecord struct {
	Family string `json:"family"`
	Faces  []struct {
		File   string `json:"file"`
		SHA384 string `json:"sha384"`
	} `json:"faces"`
}

var fontFile = regexp.MustCompile(`^nf-[a-z0-9-]+\.woff2$`)

// copyFonts checks each font of dir/fonts.json against its hash and
// copies it to the output as fonts/<name>; dir/LICENSE.txt joins
// licenses.txt. A folder without fonts.json has no fonts.
func copyFonts(dir string, out map[string][]byte) error {
	b, err := os.ReadFile(filepath.Join(dir, "fonts.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var rec fontsRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		return fmt.Errorf("webbuild: fonts/fonts.json: %w", err)
	}
	for _, f := range rec.Faces {
		if !fontFile.MatchString(f.File) {
			return fmt.Errorf("webbuild: fonts/fonts.json: bad file name %q", f.File)
		}
		body, err := os.ReadFile(filepath.Join(dir, f.File))
		if err != nil {
			return err
		}
		if manifest.SRI(body) != f.SHA384 {
			return fmt.Errorf("webbuild: fonts/%s does not match its sha384 in fonts.json", f.File)
		}
		out["fonts/"+f.File] = body
	}
	lic, err := os.ReadFile(filepath.Join(dir, "LICENSE.txt"))
	if err != nil {
		return fmt.Errorf("webbuild: the symbol fonts need fonts/LICENSE.txt: %w", err)
	}
	out["licenses.txt"] = append(append(out["licenses.txt"], "\n"...), lic...)
	return nil
}

var sriMark = regexp.MustCompile(`\{\{sri ([a-z0-9][a-z0-9/._-]*)\}\}`)

// fillSRI replaces each {{sri name}} with the SRI value of the built file.
func fillSRI(tpl string, out map[string][]byte) (string, error) {
	var missing []string
	html := sriMark.ReplaceAllStringFunc(tpl, func(m string) string {
		name := sriMark.FindStringSubmatch(m)[1]
		body, ok := out[name]
		if !ok {
			missing = append(missing, name)
			return m
		}
		return manifest.SRI(body)
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("no built file for {{sri %s}}", strings.Join(missing, ", "))
	}
	if strings.Contains(html, "{{") {
		return "", errors.New("unknown template mark")
	}
	return html, nil
}

// ownAsset is a file the gateway serves next to the page, as a style
// sheet's url() names it (the symbol fonts).
var ownAsset = regexp.MustCompile(`^/assets/[a-z0-9][a-z0-9/._-]*$`)

// vendorOnly resolves bare imports to the vendored files and refuses any
// other import that is not a relative path inside the sources.
func vendorOnly(vendorDir string, pkgs []manifest.Package) api.Plugin {
	files := map[string]string{}
	for _, p := range pkgs {
		for spec, file := range p.Imports {
			files[spec] = filepath.Join(vendorDir, p.Dir, file)
		}
	}
	return api.Plugin{
		Name: "vendor-only",
		Setup: func(b api.PluginBuild) {
			b.OnResolve(api.OnResolveOptions{Filter: `.*`}, func(a api.OnResolveArgs) (api.OnResolveResult, error) {
				if strings.HasPrefix(a.Path, "./") || strings.HasPrefix(a.Path, "../") {
					return api.OnResolveResult{}, nil // esbuild resolves it
				}
				if a.Kind == api.ResolveEntryPoint {
					return api.OnResolveResult{}, nil
				}
				if a.Kind == api.ResolveCSSURLToken && ownAsset.MatchString(a.Path) {
					return api.OnResolveResult{Path: a.Path, External: true}, nil // served next to the page
				}
				if a.Kind == api.ResolveJSDynamicImport && chunkPaths[a.Path] {
					return api.OnResolveResult{Path: a.Path, External: true}, nil // a chunk built beside
				}
				if f, ok := files[a.Path]; ok {
					return api.OnResolveResult{Path: f}, nil
				}
				return api.OnResolveResult{}, fmt.Errorf("import %q is not vendored (see vendor/vendor.json)", a.Path)
			})
		},
	}
}

// usedPackages lists the vendored packages a build bundled, from its
// metafile, so each file's banner names only what it holds.
func usedPackages(meta, vendorDir string, pkgs []manifest.Package) ([]manifest.Package, error) {
	var m struct {
		Inputs map[string]json.RawMessage `json:"inputs"`
	}
	if err := json.Unmarshal([]byte(meta), &m); err != nil {
		return nil, fmt.Errorf("webbuild: metafile: %w", err)
	}
	var used []manifest.Package
	for _, p := range pkgs {
		dir := filepath.ToSlash(filepath.Join(filepath.Base(vendorDir), p.Dir)) + "/"
		for in := range m.Inputs {
			if strings.HasPrefix(in, dir) {
				used = append(used, p)
				break
			}
		}
	}
	return used, nil
}

func banner(pkgs []manifest.Package) string {
	parts := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		parts = append(parts, p.Name+" "+p.Version)
	}
	sort.Strings(parts)
	return "/* termocode web UI. Includes " + strings.Join(parts, ", ") + " (MIT); see /assets/licenses.txt */"
}

// licenses joins the vendored LICENSE files, one section per package.
func licenses(vendorDir string, pkgs []manifest.Package) []byte {
	var b strings.Builder
	b.WriteString("Third-party software in the termocode web UI\n")
	for _, p := range pkgs {
		text, _ := os.ReadFile(filepath.Join(vendorDir, p.Dir, "LICENSE")) // checked by VerifyVendor
		fmt.Fprintf(&b, "\n==== %s %s (%s) ====\n%s\n\n%s", p.Name, p.Version, p.License, p.Tarball, text)
		if !strings.HasSuffix(string(text), "\n") {
			b.WriteString("\n")
		}
		// The code licence of a package whose files are under another one.
		if _, ok := p.Files["LICENSE-CODE"]; ok {
			code, _ := os.ReadFile(filepath.Join(vendorDir, p.Dir, "LICENSE-CODE"))
			fmt.Fprintf(&b, "\n---- code licence of %s ----\n%s", p.Name, code)
			if !strings.HasSuffix(string(code), "\n") {
				b.WriteString("\n")
			}
		}
		// A package that bundles others ships their notices too.
		if _, ok := p.Files["ThirdPartyNotices.txt"]; ok {
			notes, _ := os.ReadFile(filepath.Join(vendorDir, p.Dir, "ThirdPartyNotices.txt"))
			fmt.Fprintf(&b, "\n---- third-party notices of %s ----\n%s", p.Name, notes)
			if !strings.HasSuffix(string(notes), "\n") {
				b.WriteString("\n")
			}
		}
	}
	return []byte(b.String())
}

// sharedChunkNames gives the shared chunks of a split build fixed names.
// With more than one extra entry, esbuild may make more than one shared
// chunk (one per set of entries that share modules). The biggest one,
// which every entry imports, becomes <name>-chunk.js (index.html
// preloads it with its SRI); the others become <name>-chunk-2.js, -3, …
// in size order, so the names stay the same from build to build.
func sharedChunkNames(name string, files []api.OutputFile) map[string]string {
	prefix := name + "-chunk-"
	type chunk struct {
		file string
		size int
	}
	var chunks []chunk
	for _, f := range files {
		b := filepath.Base(f.Path)
		if strings.HasPrefix(b, prefix) && filepath.Ext(b) == ".js" {
			chunks = append(chunks, chunk{b, len(f.Contents)})
		}
	}
	sort.Slice(chunks, func(i, j int) bool {
		if chunks[i].size != chunks[j].size {
			return chunks[i].size > chunks[j].size
		}
		return chunks[i].file < chunks[j].file
	})
	out := map[string]string{}
	for i, c := range chunks {
		if i == 0 {
			out[c.file] = name + "-chunk.js"
		} else {
			out[c.file] = fmt.Sprintf("%s-chunk-%d.js", name, i+1)
		}
	}
	return out
}
