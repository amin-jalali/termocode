//go:build browser

package web

import (
	"testing"

	"github.com/amin-jalali/termocode/internal/webproto"
)

// Features (owner 2026-12-26): the laptop names the parts the user
// turned off (status features_off). The desktop's activity bar drops
// their items; a link to such a view shows one line and Turn on, which
// sets the part's switch on the laptop. The phone's Settings page has
// the Features group: a plain name and a switch per part.
func TestFeaturesOffOnTheWeb(t *testing.T) {
	p, c := openFiles(t, Desktop)
	p.WaitJS(`!!document.querySelector('.act-bar [data-act="db"]')`) // nothing off yet
	st := statusData("main", 0)
	st["features_off"] = []any{"databases", "containers", "kubernetes", "http"}
	c.Send(t, Snap("status", 2, st))
	p.WaitJS(`["db", "containers", "services", "kube", "http"].every((id) => !document.querySelector('.act-bar [data-act="' + id + '"]'))`)
	if !Eval[bool](p, `!!document.querySelector('.act-bar [data-act="testing"]') && !!document.querySelector('.act-bar [data-act="git"]')`) {
		t.Fatal("an on part or the core left the bar")
	}
	Eval[bool](p, `(location.hash = "#/more/db", true)`)
	p.WaitJS(`document.querySelector('.feature-off[data-part="databases"]')?.textContent.includes("Databases is off")`)
	p.TapJS(`document.querySelector('.feature-off button')`)
	reply(t, c, expectOp(t, c, webproto.OpSettingsSet, `{"key":"feature_databases","value":"true"}`), webproto.SettingItem{Key: "feature_databases", Group: "Features", Type: "bool", Value: "true", Default: "false"})
	st["features_off"] = []any{"containers", "kubernetes", "http"}
	c.Send(t, Snap("status", 3, st))
	p.WaitJS(`!!document.querySelector('.act-bar [data-act="db"]') && !document.querySelector('.feature-off')`)
}

func TestFeaturesInPhoneSettings(t *testing.T) {
	p, c := openRunView(t, Phone, "settings", "settings", "settings")
	c.Send(t, Snap("settings", 1, webproto.SettingsSnap{Items: []webproto.SettingItem{
		{Key: "feature_databases", Group: "Features", Type: "bool", Value: "false", Default: "false"},
		{Key: "feature_kubernetes", Group: "Features", Type: "bool", Value: "false", Default: "false"},
		{Key: "feature_testing", Group: "Features", Type: "bool", Value: "true", Default: "true"},
	}}))
	reply(t, c, expectOp(t, c, webproto.OpThemeList, ""), webproto.ThemeList{})
	p.WaitJS(`[...document.querySelectorAll('.pg-sec[data-sec="Features"] .pg-row .t b')].map((b) => b.textContent).join() === "Databases,Kubernetes,Testing"`)
	p.Tap(`.pg-row[data-key="feature_kubernetes"]`)
	reply(t, c, expectOp(t, c, webproto.OpSettingsSet, `{"key":"feature_kubernetes","value":"true"}`), webproto.SettingItem{Key: "feature_kubernetes", Group: "Features", Type: "bool", Value: "true", Default: "false"})
}
