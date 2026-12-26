package app

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/amin-jalali/termocode/internal/activity"
	"github.com/amin-jalali/termocode/internal/ai"
	"github.com/amin-jalali/termocode/internal/features"
	"github.com/amin-jalali/termocode/internal/keymap"
)

// featuresReal gives one test the real defaults (TestMain starts every
// part on for the other tests) and a fresh config folder.
func featuresReal(t *testing.T) string {
	t.Helper()
	withConfigDir(t)
	t.Setenv(features.EnvDefaults, "")
	featuresForget()
	t.Cleanup(featuresForget)
	p, err := settingsConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Spec (owner 2026-12-26): a user who never set anything gets the
// defaults (Databases, Containers, Kubernetes and the HTTP client off);
// a change is saved in config.json and seen at once; a change made by
// hand in the file is seen too.
func TestFeaturesStateFollowsConfig(t *testing.T) {
	path := featuresReal(t)
	if currentFeatures().On(features.Databases) || !currentFeatures().On(features.Testing) {
		t.Fatalf("defaults: %v", currentFeatures())
	}
	if err := setFeature(features.Databases, true); err != nil {
		t.Fatal(err)
	}
	if !currentFeatures().On(features.Databases) {
		t.Fatal("the switch must apply at once")
	}
	b, _ := os.ReadFile(path)
	if string(b) == "" || !features.Load(path).On(features.Databases) {
		t.Fatalf("config.json = %s", b)
	}
	// By hand: a longer file, so the size changes even inside one mtime tick.
	if err := os.WriteFile(path, []byte(`{"feature_databases": false, "feature_testing": false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := currentFeatures(); s.On(features.Databases) || s.On(features.Testing) {
		t.Fatalf("a hand edit must be seen: %v", s)
	}
	if err := setFeature("nope", true); err == nil {
		t.Fatal("an unknown part must be refused")
	}
}

// featuresTestModel is a laptop with the real default parts.
func featuresTestModel(t *testing.T) *Model {
	t.Helper()
	featuresReal(t)
	t.Cleanup(func() { activity.SetHidden() })
	m := &Model{w: 120, h: 40, keys: keymap.Default()}
	m.activity.SetHeight(60)
	m.applyFeatures()
	return m
}

func featPaletteHas(m *Model, prefix string) bool {
	for _, it := range m.commandPaletteItems() {
		if strings.HasPrefix(it.Title, prefix) {
			return true
		}
	}
	return false
}

func activityHas(m *Model, v activity.View) bool {
	for _, it := range m.activity.Items() {
		if it.View == v {
			return true
		}
	}
	return false
}

// Spec (owner 2026-12-26): by default the laptop shows no Databases,
// Containers, Kubernetes or HTTP client: no icon, no palette command, no
// way in through a reveal; Testing stays. Preferences: Features… lists
// every part with its state; Enter on a row turns it on at once (no
// restart) and saves it; Enter again turns it off.
func TestFeaturesHideOffPartsOnTheLaptop(t *testing.T) {
	m := featuresTestModel(t)
	if activityHas(m, activity.ViewDatabases) || activityHas(m, activity.ViewServices) || !activityHas(m, activity.ViewTests) {
		t.Fatalf("activity bar: %+v", m.activity.Items())
	}
	for _, p := range []string{"Databases:", "Containers:", "Kubernetes:", "HTTP:"} {
		if featPaletteHas(m, p) {
			t.Errorf("the palette still has %q commands", p)
		}
	}
	if !featPaletteHas(m, "Testing:") || !featPaletteHas(m, "Preferences: Features…") || !featPaletteHas(m, "Git:") {
		t.Fatal("the palette lost core or on commands")
	}
	// A way in that is not the palette (a link, the AI, a key) finds the
	// view off: it does not open, a toast says so.
	m.activity.SetActive(activity.ViewGit)
	runApply(m, m.revealDatabasesView(true))
	runApply(m, m.revealKube())
	if m.activity.Active() != activity.ViewGit {
		t.Fatalf("a hidden view opened: %v", m.activity.Active())
	}
	if txt := toastText(*m); !strings.Contains(txt, "Databases is off") {
		t.Fatalf("toast = %q", txt)
	}

	// The Features list.
	runApply(m, m.dispatchPaletteAction("features"))
	if !m.pickerOpen || m.pickerKind != pickerKindFeatures {
		t.Fatal("Preferences: Features… did not open the list")
	}
	rows := map[string]string{}
	for _, it := range m.featureItems() {
		rows[it.ID] = it.Hint
	}
	if rows[features.Databases] != "off" || rows[features.Testing] != "ON" || len(rows) != len(features.Parts) {
		t.Fatalf("rows = %v", rows)
	}
	runApply(m, m.onFeaturePicked(features.Databases))
	if !featureOn(features.Databases) || !activityHas(m, activity.ViewDatabases) || !featPaletteHas(m, "Databases:") {
		t.Fatal("turning Databases on must show it at once")
	}
	if cur, ok := m.picker.Current(); !m.pickerOpen || !ok || cur.ID != features.Databases {
		t.Fatal("the list must stay open on the same row")
	}
	runApply(m, m.onFeaturePicked(features.Databases))
	if featureOn(features.Databases) || activityHas(m, activity.ViewDatabases) {
		t.Fatal("Enter again must turn it off")
	}
	// Off while it shows: the sidebar falls back to the Explorer.
	runApply(m, m.onFeaturePicked(features.Testing))
	if activityHas(m, activity.ViewTests) || featPaletteHas(m, "Testing:") {
		t.Fatal("Testing off must hide it")
	}
}

// Spec: a key of an off part does nothing but say so; the ⋯ menu has no
// row of an off part.
func TestFeaturesGateKeysAndMenu(t *testing.T) {
	m := featuresTestModel(t)
	if err := setFeature(features.Testing, false); err != nil {
		t.Fatal(err)
	}
	m.focus = FocusEditor
	nm, _ := m.handleGlobalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}, Alt: true}) // Run Tests
	*m = nm
	if txt := toastText(*m); !strings.Contains(txt, "Testing is off") {
		t.Fatalf("toast = %q", txt)
	}
	ctx := overflowMenuContext{Lang: "http"}
	labels := func() string {
		var b []string
		for _, it := range overflowMenuFilter(overflowMenuAllItems(nil), ctx) {
			b = append(b, it.label)
		}
		return strings.Join(b, "|")
	}
	if l := labels(); strings.Contains(l, "Send Request") || strings.Contains(l, "Copy as curl") {
		t.Fatalf("HTTP is off but the menu has %q", l)
	}
	ctx.Lang = "go"
	if strings.Contains(labels(), "Run Tests") {
		t.Fatal("Testing is off but the menu has Run Tests")
	}
	if err := setFeature(features.HTTP, true); err != nil {
		t.Fatal(err)
	}
	ctx.Lang = "http"
	if !strings.Contains(labels(), "Send Request") {
		t.Fatal("HTTP on: Send Request is back")
	}
}

// Spec: an off part's AI tool group is off (the AI asks first); the user
// allowing it on the ability card turns the part on too.
func TestFeaturesTurnAIGroupsOff(t *testing.T) {
	featuresReal(t)
	root := t.TempDir()
	a := aiAbilityStates(map[string]string{"db": ai.AbilityOn}, root, []string{"db"})
	for _, g := range []string{"db", "containers", "services", "kube", "http"} {
		if a.state(g) != ai.AbilityOff {
			t.Errorf("%s is %s with its part off", g, a.state(g))
		}
	}
	if a.state("tests") == ai.AbilityOff || a.state("git") == ai.AbilityOff {
		t.Error("on parts and core groups stay")
	}
	if err := a.enable(context.Background(), "kube"); err != nil {
		t.Fatal(err)
	}
	if !featureOn(features.Kubernetes) || a.state("kube") == ai.AbilityOff {
		t.Fatal("allowing kube on the card must turn Kubernetes on")
	}
	// ai_tool_groups off sends every tool: an off part's tools still stay out.
	s := newAIState()
	s.settings.ToolGroups = ai.ToolGroupsOff
	tools := s.aiDeferTurnTools([]ai.Tool{{Name: "read_file"}, {Name: "db_query"}, {Name: "kube_list"}}, true, nil)
	var names []string
	for _, x := range tools {
		names = append(names, x.Name)
	}
	if got := strings.Join(names, ","); got != "read_file,kube_list" {
		t.Fatalf("tools = %s", got)
	}
}

// Spec (owner 2026-12-26): when termocode finds something for a part that
// is off (a compose file, a kubeconfig …), one small hint asks "Turn on
// X?"; a click turns it on. The hint never turns a part on by itself,
// shows one part a session, and never asks about the same part twice.
func TestFeaturesDetectHint(t *testing.T) {
	m := featuresTestModel(t)
	found := map[string]bool{"kube": true}
	old := aiAbilityFound
	aiAbilityFound = func(g, _ string) bool { return found[g] }
	t.Cleanup(func() { aiAbilityFound = old })

	msg := featCmdMsg(m.featureHintCmd())
	hint, ok := msg.(featureHintMsg)
	if !ok || hint.id != features.Kubernetes {
		t.Fatalf("hint = %#v", msg)
	}
	mm, _ := m.update(hint)
	m = &mm
	live := m.toast.Live()
	if len(live) != 1 || live[0].Title != "Turn on Kubernetes?" {
		t.Fatalf("toasts = %+v", live)
	}
	if featureOn(features.Kubernetes) {
		t.Fatal("a hint must never turn a part on by itself")
	}
	if c, ok := live[0].Click.(featureEnableClickMsg); !ok || c.id != features.Kubernetes {
		t.Fatalf("click = %#v", live[0].Click)
	}

	// Asked once: the next session finds Databases, not Kubernetes again.
	found["db"] = true
	if h, _ := featCmdMsg(m.featureHintCmd()).(featureHintMsg); h.id != features.Databases {
		t.Fatalf("second session hint = %#v", h)
	}
	if msg := featCmdMsg(m.featureHintCmd()); msg != nil {
		t.Fatalf("every found part was asked; got %#v", msg)
	}

	// The click turns it on.
	mm, cmd := m.update(live[0].Click)
	_ = cmd
	if !featureOn(features.Kubernetes) {
		t.Fatal("the click must turn Kubernetes on")
	}
	_ = mm

	// A part that is on gets no hint.
	featuresTestModel(t)
	if err := setFeature(features.Kubernetes, true); err != nil {
		t.Fatal(err)
	}
	found = map[string]bool{"kube": true}
	if msg := featCmdMsg(m.featureHintCmd()); msg != nil {
		t.Fatalf("Kubernetes is on; got %#v", msg)
	}
}

// featCmdMsg runs cmd (nil: nil) and returns its message.
func featCmdMsg(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}
	return cmd()
}

// Spec: each part's Settings row (and the AI's settings_set, which uses
// the same rows) turns that part on and off at once, by its key.
func TestFeaturesSettingsRowsSwitchEachPart(t *testing.T) {
	m := featuresTestModel(t)
	for key, id := range map[string]string{
		"setting-feature-databases":  features.Databases,
		"setting-feature-containers": features.Containers,
		"setting-feature-kubernetes": features.Kubernetes,
		"setting-feature-http":       features.HTTP,
		"setting-feature-workflows":  features.Workflows,
		"setting-feature-testing":    features.Testing,
	} {
		was := featureOn(id)
		m.applySetting(key, strconv.FormatBool(!was))
		if featureOn(id) == was {
			t.Errorf("%s did not switch %s", key, id)
		}
		if got, _ := featureSettingValue(key); got != strconv.FormatBool(!was) {
			t.Errorf("%s shows %q", key, got)
		}
	}
}
