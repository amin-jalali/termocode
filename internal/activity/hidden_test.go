package activity

import "testing"

// Spec (features, owner 2026-12-26): a view whose part is off has no
// icon, cannot be made active, and a bar that showed it falls back to
// the Explorer.
func TestHiddenViews(t *testing.T) {
	t.Cleanup(func() { SetHidden() })
	m := New()
	m.SetHeight(60)
	m.SetActive(ViewDatabases)
	SetHidden(ViewDatabases, ViewServices)
	if !Hidden(ViewDatabases) || Hidden(ViewGit) {
		t.Fatal("Hidden")
	}
	for _, it := range m.Items() {
		if it.View == ViewDatabases || it.View == ViewServices {
			t.Fatalf("%s still has an icon", it.Label)
		}
	}
	if m.Active() != ViewFiles {
		t.Fatalf("a hidden active view must read as the Explorer, got %v", m.Active())
	}
	m.SetActive(ViewServices)
	if m.Active() != ViewFiles {
		t.Fatal("a hidden view must not become active")
	}
	if !m.lit(ViewFiles) || m.lit(ViewDatabases) {
		t.Fatal("the Explorer icon must be lit")
	}
	// Kubernetes has no icon; hidden, it cannot show either.
	SetHidden(ViewKubernetes)
	m.SetActive(ViewKubernetes)
	if m.Active() == ViewKubernetes {
		t.Fatal("hidden Kubernetes must not show")
	}
	SetHidden()
	m.SetActive(ViewDatabases)
	if m.Active() != ViewDatabases || len(m.Items()) < 8 {
		t.Fatal("nothing hidden: every icon is back")
	}
}
