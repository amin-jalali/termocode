package features

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func cfgPath(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if body != "" {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// A user who never set anything gets the defaults: the rarely used parts
// are off, the others on.
func TestDefaultsWithNoConfig(t *testing.T) {
	t.Setenv(EnvDefaults, "")
	s := Load(cfgPath(t, ""))
	want := map[string]bool{
		Databases: false, Containers: false, Kubernetes: false, HTTP: false,
		Workflows: true, Testing: true,
	}
	for id, on := range want {
		if s.On(id) != on {
			t.Errorf("%s: On = %v, want %v", id, s.On(id), on)
		}
	}
	if len(Parts) != len(want) {
		t.Errorf("Parts has %d entries, the test names %d", len(Parts), len(want))
	}
	if got := s.Off(); len(got) != 4 || got[0] != Databases {
		t.Errorf("Off() = %v, want the 4 default-off parts in Parts order", got)
	}
}

// config.json wins over the defaults, key by key; a broken file is the
// defaults (never an error that blocks startup).
func TestLoadReadsConfig(t *testing.T) {
	t.Setenv(EnvDefaults, "")
	s := Load(cfgPath(t, `{"theme":"x","feature_databases":true,"feature_testing":false}`))
	if !s.On(Databases) || s.On(Testing) || s.On(Kubernetes) {
		t.Errorf("got %v", s)
	}
	s = Load(cfgPath(t, `{not json`))
	if s.On(Databases) || !s.On(Testing) {
		t.Errorf("a broken file must give the defaults, got %v", s)
	}
	// A value that is not a bool is ignored.
	s = Load(cfgPath(t, `{"feature_databases":"yes"}`))
	if s.On(Databases) {
		t.Errorf("a non-bool value must be ignored")
	}
}

// TERMOCODE_FEATURES=all starts every part on; config.json still wins.
func TestEnvAllTurnsDefaultsOn(t *testing.T) {
	t.Setenv(EnvDefaults, "all")
	s := Load(cfgPath(t, `{"feature_http":false}`))
	if !s.On(Databases) || !s.On(Kubernetes) || s.On(HTTP) {
		t.Errorf("got %v", s)
	}
}

// Save changes one key and keeps every other key of the file.
func TestSaveKeepsOtherKeys(t *testing.T) {
	t.Setenv(EnvDefaults, "")
	p := cfgPath(t, `{"theme":"one-dark","feature_testing":false}`)
	if err := Save(p, Kubernetes, true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["theme"] != "one-dark" || m["feature_kubernetes"] != true || m["feature_testing"] != false {
		t.Errorf("file = %s", b)
	}
	if !Load(p).On(Kubernetes) {
		t.Error("the saved switch must load back on")
	}
	if err := Save(p, "nope", true); err == nil {
		t.Error("an unknown part must be refused")
	}
	if err := Save(cfgPath(t, `{bad`), Kubernetes, true); err == nil {
		t.Error("a broken file must not be overwritten")
	}
}

// The gates: an unknown id is on; AI groups and palette titles map to
// their part.
func TestLookups(t *testing.T) {
	t.Setenv(EnvDefaults, "")
	s := Load(cfgPath(t, ""))
	if !s.On("files") {
		t.Error("an unknown part (core) is always on")
	}
	var nilSet Set
	if !nilSet.On(Testing) || nilSet.On(Databases) {
		t.Error("a nil Set is the defaults")
	}
	for g, id := range map[string]string{"db": Databases, "containers": Containers, "services": Containers, "kube": Kubernetes, "http": HTTP, "workflows": Workflows, "tests": Testing} {
		p, ok := ForAIGroup(g)
		if !ok || p.ID != id {
			t.Errorf("ForAIGroup(%q) = %q, %v; want %q", g, p.ID, ok, id)
		}
	}
	if _, ok := ForAIGroup("files"); ok {
		t.Error("files is core")
	}
	for title, id := range map[string]string{
		"Databases: Focus": Databases, "Kubernetes: Show": Kubernetes, "Containers: Refresh": Containers,
		"HTTP: Send Request…": HTTP, "Workflows: Open": Workflows, "AI: New Workflow…": Workflows, "Testing: Run All Tests": Testing,
	} {
		p, ok := ForTitle(title)
		if !ok || p.ID != id {
			t.Errorf("ForTitle(%q) = %q, %v; want %q", title, p.ID, ok, id)
		}
	}
	for _, title := range []string{"Git: Commit", "File: Save", "AI: Add AI…", "Tasks: Run Task"} {
		if p, ok := ForTitle(title); ok {
			t.Errorf("ForTitle(%q) = %q, want none", title, p.ID)
		}
	}
	if p, ok := Find(HTTP); !ok || p.Name == "" || p.About == "" {
		t.Errorf("Find(http) = %+v, %v", p, ok)
	}
	if Key(Databases) != "feature_databases" {
		t.Errorf("Key = %q", Key(Databases))
	}
}
