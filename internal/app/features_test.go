package app

import (
	"os"
	"testing"

	"github.com/amin-jalali/termocode/internal/features"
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
