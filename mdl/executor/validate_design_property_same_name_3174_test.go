// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3174. A theme can declare a design property under a name the
// widget already declares: the reporter's app theme adds a `Pagination`
// Dropdown [None] for galleries, beside the Gallery widget's own
// ToggleButtonGroup [Left, Center, Right], and `list design properties for
// gallery` lists both. mxbuild accepts `'Pagination': 'None'` (0 errors), but
// check and the value-type resolver read only the FIRST same-named entry, so
// check refused it with MDL-WIDGET12 — and a ColorPicker option the app theme
// adds (text colour `Gray-400`) was stored as a custom value instead of the
// option. An option declared by ANY same-named entry is an option.
func sameName3174Props() []ThemeProperty {
	return []ThemeProperty{
		{Name: "Pagination", Type: "ToggleButtonGroup", Options: []ThemeOption{{Name: "Left"}, {Name: "Center"}, {Name: "Right"}}},
		{Name: "Text color", Type: "ColorPicker", Options: []ThemeOption{{Name: "Primary"}}},
		{Name: "Pagination", Type: "Dropdown", Options: []ThemeOption{{Name: "None"}}},
		{Name: "Text color", Type: "ColorPicker", Options: []ThemeOption{{Name: "Gray-400"}}},
	}
}

func TestDesignProperty3174_OptionOfASecondSameNamedPropertyIsAccepted(t *testing.T) {
	reg := &ThemeRegistry{WidgetProperties: map[string][]ThemeProperty{"Gallery": sameName3174Props()}}
	w := &ast.WidgetV3{Type: "gallery", Name: "galE6", Properties: map[string]any{
		"DesignProperties": []ast.DesignPropertyEntryV3{
			{Key: "Pagination", Value: "None"},
			{Key: "Pagination", Value: "Center"},
			{Key: "Text color", Value: "Gray-400"},
		},
	}}
	if got := validateDesignPropsAs(w, "Gallery", reg, "snippet M.S"); len(got) != 0 {
		t.Errorf("options declared by a same-named property were refused: %+v", got)
	}
	// Control: a value neither declares is still refused.
	w.Properties["DesignProperties"] = []ast.DesignPropertyEntryV3{{Key: "Pagination", Value: "Bogus"}}
	if got := validateDesignPropsAs(w, "Gallery", reg, "snippet M.S"); len(got) != 1 || got[0].RuleID != "MDL-WIDGET12" {
		t.Errorf("an undeclared option was not refused: %+v", got)
	}
}

func TestDesignProperty3174_SecondSameNamedColorOptionIsStoredAsOption(t *testing.T) {
	props := sameName3174Props()
	if got := resolveDesignPropertyValueType("Text color", "Gray-400", props); got != "option" {
		t.Errorf("value type for an option of the second same-named ColorPicker = %q, want option", got)
	}
	// Control: a colour neither declares is still a custom value.
	if got := resolveDesignPropertyValueType("Text color", "#123456", props); got != "custom" {
		t.Errorf("value type for an undeclared colour = %q, want custom", got)
	}
}
