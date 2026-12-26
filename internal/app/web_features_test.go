//go:build unix

package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/amin-jalali/termocode/internal/activity"
	"github.com/amin-jalali/termocode/internal/features"
	"github.com/amin-jalali/termocode/internal/webproto"
)

// Spec (features, web parity): the status topic names the parts that
// are off, so the page hides their views; a switch on the laptop goes
// out at once. The Settings page has one switch per part (the Features
// group); settings.set turns a part on as the laptop's list does.
func TestWebFeatures(t *testing.T) {
	m := aiTestModel(t)
	featuresReal(t)
	t.Cleanup(func() { activity.SetHidden() })
	now := webTestClock(t)
	webTestHub(t, &m)
	c := webTestSub(t, &m, "status")
	var s webproto.StatusSnap
	webTestData(t, webTestNow(t, c)[0], &s)
	want := []string{features.Databases, features.Containers, features.Kubernetes, features.HTTP}
	if !slices.Equal(s.FeaturesOff, want) {
		t.Fatalf("features_off = %v, want %v", s.FeaturesOff, want)
	}
	if err := setFeature(features.Kubernetes, true); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Second)
	m.webPublishStatus(nil)
	frames := webTestNow(t, c)
	if len(frames) != 1 {
		t.Fatalf("a switch must send the status again: %v", frames)
	}
	s = webproto.StatusSnap{}
	webTestData(t, frames[0], &s)
	if slices.Contains(s.FeaturesOff, features.Kubernetes) || !slices.Contains(s.FeaturesOff, features.Databases) {
		t.Fatalf("features_off = %v", s.FeaturesOff)
	}

	// The Settings page's Features group.
	list := webSettingsBuild()
	for _, p := range features.Parts {
		it, ok := webTestSetting(list, features.Key(p.ID))
		if !ok || it.Group != "Features" || it.Type != "bool" {
			t.Fatalf("%s: %+v (listed %v)", p.ID, it, ok)
		}
	}
	if it, _ := webTestSetting(list, features.Key(features.Databases)); it.Value != "false" || it.Default != "false" {
		t.Errorf("databases row %+v", it)
	}
	r := webThemeRig(t)
	var it webproto.SettingItem
	webResData(t, r.call(webproto.OpSettingsSet, &webproto.SettingsSetArgs{Key: features.Key(features.Databases), Value: "true"}), &it)
	if it.Value != "true" || !featureOn(features.Databases) {
		t.Fatalf("after settings.set: %+v, on %v", it, featureOn(features.Databases))
	}
}

// Spec: the laptop refuses the web's calls and views of an off part (a
// phone's More list, a link, an old tab), with words that say how to
// turn it on; nothing of the part runs or is read.
func TestWebRefusesOffParts(t *testing.T) {
	r := webThemeRig(t)
	featuresReal(t)
	f := r.call(webproto.OpKubeContexts, &webproto.EmptyArgs{})
	if webErrCode(f) != string(webproto.CodeForbidden) {
		t.Fatalf("kube.contexts with Kubernetes off: %v", f)
	}
	if msg, _ := f["msg"].(string); !strings.Contains(msg, "Kubernetes is off") || !strings.Contains(msg, "Features") {
		t.Fatalf("msg = %q", msg)
	}
	if err := setFeature(features.Testing, false); err != nil {
		t.Fatal(err)
	}
	if err := r.m.webSubscribe(r.h, r.c, "tests"); err == nil || !strings.Contains(err.Error(), "Testing is off") {
		t.Fatalf("tests topic with Testing off: %v", err)
	}
	if err := setFeature(features.Kubernetes, true); err != nil {
		t.Fatal(err)
	}
	if why := webFeatureOff(webproto.OpKubeContexts); why != "" { // on: the call goes to its handler
		t.Fatalf("Kubernetes on: still refused: %s", why)
	}
}
