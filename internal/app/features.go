package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/amin-jalali/termocode/internal/activity"
	"github.com/amin-jalali/termocode/internal/ai"
	"github.com/amin-jalali/termocode/internal/cfgfile"
	"github.com/amin-jalali/termocode/internal/features"
	"github.com/amin-jalali/termocode/internal/keymap"
	"github.com/amin-jalali/termocode/internal/picker"
	"github.com/amin-jalali/termocode/internal/toast"
)

// Features (owner 2026-12-26): the big parts of termocode a user turns
// on or off (internal/features). currentFeatures is the state every gate
// reads: the laptop's views, palette, menus and keys, the web panel and
// the AI's tool groups. It reads config.json again only when the file
// changed (one stat), so a hand edit is seen and a gate is cheap.

type featuresKey struct {
	path, env string
	size      int64
	mod       time.Time
}

var featuresCache struct {
	sync.Mutex
	key featuresKey
	set features.Set
	ok  bool
}

// currentFeatures is the parts' state now.
func currentFeatures() features.Set {
	path, err := settingsConfigPath()
	if err != nil {
		return features.Defaults()
	}
	k := featuresKey{path: path, env: os.Getenv(features.EnvDefaults)}
	if fi, err := os.Stat(path); err == nil {
		k.size, k.mod = fi.Size(), fi.ModTime()
	}
	featuresCache.Lock()
	defer featuresCache.Unlock()
	if !featuresCache.ok || featuresCache.key != k {
		featuresCache.key, featuresCache.set, featuresCache.ok = k, features.Load(path), true
	}
	return featuresCache.set
}

// featuresForget drops the cached state: the next read loads the file.
func featuresForget() {
	featuresCache.Lock()
	featuresCache.ok = false
	featuresCache.Unlock()
}

// featureOn reports whether part id is on now.
func featureOn(id string) bool { return currentFeatures().On(id) }

// setFeature saves part id on or off in config.json; the next read sees
// it at once.
func setFeature(id string, on bool) error {
	path, err := settingsConfigPath()
	if err != nil {
		return err
	}
	err = features.Save(path, id, on)
	featuresForget()
	return err
}

// ── Hiding the parts on the laptop ─────────────────────────────────────

// featureViews are the activity views of each part.
var featureViews = map[string][]activity.View{
	features.Databases:  {activity.ViewDatabases},
	features.Containers: {activity.ViewServices},
	features.Kubernetes: {activity.ViewKubernetes},
	features.Workflows:  {activity.ViewWorkflows},
	features.Testing:    {activity.ViewTests},
}

// applyFeatureViews hides the activity views of the off parts (and shows
// the others). A hidden view that was showing reads as the Explorer.
func applyFeatureViews(s features.Set) {
	var hide []activity.View
	for _, id := range s.Off() {
		hide = append(hide, featureViews[id]...)
	}
	activity.SetHidden(hide...)
}

// applyFeatures makes the laptop follow the parts' state now: the
// activity bar, and an open command palette.
func (m *Model) applyFeatures() {
	applyFeatureViews(currentFeatures())
	m.refreshOpenPalette()
}

// featurePaletteFilter drops the commands of the off parts.
func featurePaletteFilter(items []picker.Item) []picker.Item {
	s := currentFeatures()
	if len(s.Off()) == 0 {
		return items
	}
	out := make([]picker.Item, 0, len(items))
	for _, it := range items {
		if p, ok := features.ForTitle(it.Title); ok && !s.On(p.ID) {
			continue
		}
		out = append(out, it)
	}
	return out
}

// featureEnableClickMsg is a click on a "… is off" toast: turn it on.
type featureEnableClickMsg struct{ id string }

// featureOffToast says part id is off; a click turns it on.
func (m *Model) featureOffToast(id string) tea.Cmd {
	p, _ := features.Find(id)
	var cmd tea.Cmd
	m.toast, cmd = m.toast.PushClick(toast.Info, p.Name+" is off",
		"Click to turn it on (Preferences: Features…).", featureEnableClickMsg{id: id})
	return cmd
}

// featureGate is a way in to part id (a reveal, a key): false and a toast
// when the part is off.
func (m *Model) featureGate(id string) (tea.Cmd, bool) {
	if featureOn(id) {
		return nil, true
	}
	return m.featureOffToast(id), false
}

// featureOfAction is the part a key's action belongs to (false: core).
// Send in an .http file is the HTTP client's, in a .sql file the
// Databases'.
func (m Model) featureOfAction(a keymap.Action) (string, bool) {
	switch a {
	case keymap.ActionRunTests:
		return features.Testing, true
	case keymap.ActionServicesFocus:
		return features.Containers, true
	case keymap.ActionDatabasesFocus:
		return features.Databases, true
	case keymap.ActionHTTPSend:
		switch strings.ToLower(filepath.Ext(m.editor.Path())) {
		case ".http", ".rest":
			return features.HTTP, true
		case ".sql":
			return features.Databases, true
		}
	}
	return "", false
}

// setFeatureNow turns part id on or off, saves it and applies it at once.
func (m *Model) setFeatureNow(id string, on bool) tea.Cmd {
	if err := setFeature(id, on); err != nil {
		return m.pushToastDetail(toast.Errr, "Settings error", err.Error())
	}
	m.applyFeatures()
	p, _ := features.Find(id)
	word := "off"
	if on {
		word = "on"
	}
	return m.pushToastDetail(toast.Info, p.Name+" is "+word, "Preferences: Features… changes it.")
}

// ── Preferences: Features… ─────────────────────────────────────────────

const pickerKindFeatures pickerKindEnum = 2725

func featureWord(on bool) string {
	if on {
		return "ON"
	}
	return "off"
}

// featureItems are the list's rows: every part and its state.
func (m *Model) featureItems() []picker.Item {
	s := currentFeatures()
	items := make([]picker.Item, 0, len(features.Parts))
	for _, p := range features.Parts {
		items = append(items, picker.Item{ID: p.ID, Title: p.Name + " — " + p.About, Hint: featureWord(s.On(p.ID))})
	}
	return items
}

func (m *Model) openFeaturesPicker() tea.Cmd {
	m.picker = picker.NewItems(" Features… ", m.featureItems())
	m.picker.SetWidth(mcpServeStatusWidth(m.w))
	m.picker.SetNote([]string{"Enter turns a part on or off at once. An off part is hidden: its view, commands, keys and AI tools."})
	m.picker.SetSize(m.w, m.h)
	m.pickerOpen = true
	m.pickerKind = pickerKindFeatures
	return nil
}

// onFeaturePicked turns the row's part on or off and keeps the list open
// on it.
func (m *Model) onFeaturePicked(id string) tea.Cmd {
	cmd := m.setFeatureNow(id, !featureOn(id))
	m.openFeaturesPicker()
	m.picker.SetCursorID(id)
	return cmd
}

// ── Settings rows (the Features group) ─────────────────────────────────

const featureRowPrefix = "setting-feature-"

func init() {
	for _, p := range features.Parts {
		settingsRows = append(settingsRows, settingsRow{ID: featureRowPrefix + p.ID, Label: features.Key(p.ID), Kind: "bool",
			Default: strconv.FormatBool(p.Default),
			Desc:    "Show " + p.Name + " (" + p.About + "). Off hides its view, commands, keys, web pages and AI tools. Same as Preferences: Features…."})
		aiSettingPolicies[features.Key(p.ID)] = aiConfirm(ai.ClassSettings)
		webSettingsAllow[features.Key(p.ID)] = true // the web's Settings page (web_settings_view.go)
	}
}

// featureSettingsCategories puts the rows in the Features group.
func featureSettingsCategories(cats map[string]string) map[string]string {
	for _, p := range features.Parts {
		cats[featureRowPrefix+p.ID] = "Features"
	}
	return cats
}

// featureSettingValue renders a row's value. ok=false: not ours.
func featureSettingValue(id string) (string, bool) {
	p, ok := strings.CutPrefix(id, featureRowPrefix)
	if !ok {
		return "", false
	}
	return strconv.FormatBool(featureOn(p)), true
}

// applyFeatureSetting checks, saves and applies a row. ok=false: not ours.
func (m *Model) applyFeatureSetting(id, value string) (tea.Cmd, bool) {
	p, ok := strings.CutPrefix(id, featureRowPrefix)
	if !ok {
		return nil, false
	}
	b, err := parseBoolLoose(strings.TrimSpace(value))
	if err != nil {
		return m.pushToastDetail(toast.Errr, features.Key(p)+": expected true or false", ""), true
	}
	return m.setFeatureNow(p, b), true
}

// ── The web panel ──────────────────────────────────────────────────────

// featureWebParts are the parts of the web's op and topic names (their
// first word): a call or a view of an off part is refused, whatever page
// asks (a phone's More list, a link, an old tab).
var featureWebParts = map[string]string{
	"db": features.Databases, "redis": features.Databases,
	"containers": features.Containers, "services": features.Containers,
	"kube":      features.Kubernetes,
	"http":      features.HTTP,
	"workflows": features.Workflows,
	"tests":     features.Testing,
}

// webFeatureOff says why the web may not use name (an op "db.query" or a
// topic "tests"): "" when its part is on.
func webFeatureOff(name string) string {
	first, _, _ := strings.Cut(name, ".")
	id, ok := featureWebParts[first]
	if !ok || featureOn(id) {
		return ""
	}
	p, _ := features.Find(id)
	return p.Name + " is off on the laptop. Turn it on in Settings › Features."
}

// ── The detect hint ────────────────────────────────────────────────────

// featureHintMsg: termocode found something for the part id, which is
// off and was never asked about.
type featureHintMsg struct{ id string }

// featureHintsFile keeps the parts the hint asked about once
// (feature_hints.json in the config folder), so it never asks twice.
const featureHintsFile = "feature_hints.json"

// featureHintCmd looks off the UI loop for one off part this project
// uses (aiAbilityFound: a compose file, a kubeconfig …) that was never
// asked about, marks it asked and says which. nil: nothing to ask. It is
// run once a session (Init), so one hint a session at most.
func (m Model) featureHintCmd() tea.Cmd {
	root, err := m.rootDir()
	if err != nil {
		return nil
	}
	set := currentFeatures()
	return func() tea.Msg {
		dir, err := configDir()
		if err != nil {
			return nil
		}
		path := filepath.Join(dir, featureHintsFile)
		asked := map[string]bool{}
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &asked) // a broken file: ask again, then rewrite it
		}
		for _, p := range features.Parts {
			if set.On(p.ID) || asked[p.ID] || !featureFound(p, root) {
				continue
			}
			err := cfgfile.Update(path, func(kv map[string]any) error { kv[p.ID] = true; return nil })
			if err != nil {
				recordError("[features] " + featureHintsFile + ": " + err.Error())
				return nil // could not remember it: do not risk asking every session
			}
			return featureHintMsg{id: p.ID}
		}
		return nil
	}
}

// featureFound: the project or the user has something for part p (only
// the parts whose AI group termocode can look for).
func featureFound(p features.Part, root string) bool {
	for _, g := range p.AIGroups {
		if slices.Contains(aiAbilityNeeds, g) && aiAbilityFound(g, root) {
			return true
		}
	}
	return false
}

// onFeatureHint shows the one quiet hint; only its click turns the part
// on (featureEnableClickMsg).
func (m *Model) onFeatureHint(msg featureHintMsg) tea.Cmd {
	p, ok := features.Find(msg.id)
	if !ok || featureOn(p.ID) {
		return nil
	}
	var cmd tea.Cmd
	m.toast, cmd = m.toast.PushClick(toast.Info, "Turn on "+p.Name+"?",
		"This project seems to use it. Click to turn it on (Preferences: Features…).", featureEnableClickMsg{id: p.ID})
	return cmd
}
