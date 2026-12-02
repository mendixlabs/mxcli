// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#2707 (upstream mendixlabs/mxcli#1993): List View Controls'
// com.mendix.widget.custom.listviewcontrols.DropDownFilter derives
// DROPDOWNFILTER, the keyword of the built-in Data grid 2 drop-down filter.
// `widget init` wrote it under that name, and every command loading the
// registry then warned that the definition is not registered as
// `dropdownfilter` — and deleting the file regenerated the same one. Two
// project widgets deriving one name were already told apart (#1848); a
// built-in keyword was not counted as taken.
func TestRefreshWidgetDefinitions_BuiltinKeywordIsTaken_2707(t *testing.T) {
	withWidgetStateFingerprint(t, "")
	dir := t.TempDir()
	const lvc = "com.mendix.widget.custom.listviewcontrols.DropDownFilter"
	writeWidgetMPK(t, dir, "ListViewControls.mpk", lvc, true)
	project := filepath.Join(dir, "App.mpr")

	// What an earlier `widget init` left: the file under the built-in keyword.
	stale := filepath.Join(dir, ".mxcli", "widgets", "dropdownfilter.def.json")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte(`{"widgetId": "`+lvc+`", "mdlName": "DROPDOWNFILTER", "widgetKind": "custom", "templateFile": "dropdownfilter.json", "generatorVersion": 20}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := RefreshWidgetDefinitions(project, true, nil); err != nil {
		t.Fatal(err)
	}
	name := defsByWidgetID(t, dir)[lvc]
	if name == "" || name == "DROPDOWNFILTER" {
		t.Fatalf("the widget is registered as %q; want a name of its own", name)
	}
	if name != "LISTVIEWCONTROLSDROPDOWNFILTER" {
		t.Errorf("name = %q, want LISTVIEWCONTROLSDROPDOWNFILTER (the widget's package)", name)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the stale definition under the built-in keyword is still there: %v", err)
	}

	// Loading the registry no longer warns about the keyword.
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	reg, err := NewWidgetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.LoadUserDefinitions(project); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), "is not registered as") {
		t.Errorf("the registry still warns:\n%s", logs.String())
	}
	if def, ok := reg.Get(strings.ToLower(name)); !ok || def.WidgetID != lvc {
		t.Errorf("keyword %q does not resolve to the widget: %v %v", name, def, ok)
	}
	// Control: the built-in keyword still means the Data grid 2 filter.
	if def, ok := reg.Get("dropdownfilter"); !ok || def.WidgetID == lvc {
		t.Errorf("dropdownfilter resolves to %v", def)
	}
}
