// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3215 (upstream mendixlabs/mxcli#2230): `drop module` removed a UI
// resources module and its themesource/ folder but left its
// Settings$ThemeModuleEntry in App Settings > Theme > module order. mx check
// stays silent about the stale entry, so nothing pointed at it until someone
// edited the order or Studio Pro rewrote the settings. The drop now takes the
// module out of the order, keeps the other entries in place, and says so.

func themeModuleOrder(t *testing.T, exec *Executor) []string {
	t.Helper()
	ps, err := exec.newExecContext(t.Context()).Backend.GetProjectSettings()
	if err != nil {
		t.Fatal(err)
	}
	if ps.WebUI == nil {
		t.Fatal("project settings have no Web UI section")
	}
	return ps.WebUI.ThemeModuleOrder
}

func TestDropModule_RemovesThemeModuleOrderEntry_3215(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	const setup = `mdl 1;
create module Theme3215A (UIResources: true);
create module Theme3215B (UIResources: true);
alter settings webui (ThemeModuleOrder: ('Theme3215A', 'Atlas_Core', 'Theme3215B'));
`
	if err := afRun(t, exec, setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	if got := strings.Join(themeModuleOrder(t, exec), ","); got != "Theme3215A,Atlas_Core,Theme3215B" {
		t.Fatalf("fixture: ThemeModuleOrder = %s", got)
	}
	out.Reset()
	if err := afRun(t, exec, "mdl 1;\ndrop module Theme3215A;"); err != nil {
		t.Fatalf("drop: %v\n%s", err, out.String())
	}
	if got := strings.Join(themeModuleOrder(t, exec), ","); got != "Atlas_Core,Theme3215B" {
		t.Errorf("ThemeModuleOrder after drop = %s, want Atlas_Core,Theme3215B", got)
	}
	if !strings.Contains(out.String(), "theme module order") {
		t.Errorf("drop did not report the theme module order change:\n%s", out.String())
	}
}

// A module that is not in the order leaves the settings alone and says nothing
// about them: the control for the test above.
func TestDropModule_ThemeModuleOrderUntouchedWhenNotListed_3215(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	const setup = `mdl 1;
create module Theme3215C (UIResources: true);
create module Plain3215;
alter settings webui (ThemeModuleOrder: ('Atlas_Core', 'Theme3215C'));
`
	if err := afRun(t, exec, setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := afRun(t, exec, "mdl 1;\ndrop module Plain3215;"); err != nil {
		t.Fatalf("drop: %v\n%s", err, out.String())
	}
	if got := strings.Join(themeModuleOrder(t, exec), ","); got != "Atlas_Core,Theme3215C" {
		t.Errorf("ThemeModuleOrder after unrelated drop = %s, want Atlas_Core,Theme3215C", got)
	}
	if strings.Contains(out.String(), "theme module order") {
		t.Errorf("drop of an unlisted module reported a theme order change:\n%s", out.String())
	}
}

// The only listed module: the order becomes empty, Mendix's default.
func TestDropModule_EmptiesThemeModuleOrder_3215(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	const setup = `mdl 1;
create module Theme3215D (UIResources: true);
alter settings webui (ThemeModuleOrder: ('Theme3215D'));
`
	if err := afRun(t, exec, setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	if err := afRun(t, exec, "mdl 1;\ndrop module Theme3215D;"); err != nil {
		t.Fatalf("drop: %v\n%s", err, out.String())
	}
	if got := themeModuleOrder(t, exec); len(got) != 0 {
		t.Errorf("ThemeModuleOrder after dropping its only module = %v, want empty", got)
	}
}
