// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3155.
//
// Atlas declares `Spacing` with `"type": "Spacing"`: its value is a compound of
// per-side steps ('margin-top', 'padding-left', …), never one option. A flat
// `'Spacing': 'Large'` passed check on every path and then failed the build,
// measured on a blank 11.12.8 project:
//
//	create page … container ctB (DesignProperties: ('Spacing': 'Large'))
//	alter page … { set ('Spacing': 'Large') on ctMain; }
//	alter styling on page … widget txtA set ('Spacing': 'Large');
//	  mxcli check --references -> Check passed!
//	  mx check -> [CE6084] "Expected design property Spacing to be of type
//	              Spacing, but found Option."
//
// The control, `'Spacing': ('margin-top': 'Large')`, is 0 errors. Same class as
// the multi-select flat value (ako/mxcli#511): refuse it and name the spelling
// that works.
func spacing3155Prop() ThemeProperty {
	return ThemeProperty{
		Name: "Spacing", Type: "Spacing",
		Margin:  []ThemeSpacingStep{{Name: "None"}, {Name: "Small"}, {Name: "Large"}},
		Padding: []ThemeSpacingStep{{Name: "None"}, {Name: "Large"}},
	}
}

func TestDesignProperty3155_FlatSpacingIsRefusedOnCreate(t *testing.T) {
	_, _, err := astDesignPropToValueChecked(
		ast.DesignPropertyEntryV3{Key: "Spacing", Value: "Large"}, []ThemeProperty{spacing3155Prop()})
	if err == nil {
		t.Fatal("a flat value on a Spacing design property was accepted; mxbuild refuses it with CE6084")
	}
	if !strings.Contains(err.Error(), "('margin-top': 'Large')") {
		t.Errorf("the message does not name the compound spelling that works: %q", err)
	}
	// Atlas 11.12 abbreviates its steps None/S/M/L: 'Large' is meant as L.
	abbreviated := ThemeProperty{Name: "Spacing", Type: "Spacing",
		Margin: []ThemeSpacingStep{{Name: "None"}, {Name: "S"}, {Name: "M"}, {Name: "L"}}}
	if got := spacingCompoundSpelling(&abbreviated, "Large"); got != "'Spacing': ('margin-top': 'L')" {
		t.Errorf("spelling for Large = %q, want the L step", got)
	}
}

// Control: the compound spelling is the one that builds, and must keep writing.
func TestDesignProperty3155_CompoundSpacingIsAccepted(t *testing.T) {
	dp, ok, err := astDesignPropToValueChecked(ast.DesignPropertyEntryV3{
		Key:    "Spacing",
		Nested: []ast.DesignPropertyEntryV3{{Key: "margin-top", Value: "Large"}},
	}, []ThemeProperty{spacing3155Prop()})
	if err != nil {
		t.Fatalf("the compound spelling was refused: %v", err)
	}
	if !ok || dp.ValueType != "compound" || len(dp.Compound) != 1 {
		t.Fatalf("got %+v (ok=%v), want a compound with 1 entry", dp, ok)
	}
}

// ALTER PAGE SET and ALTER PAGES … STYLING both convert through
// designPropertyAssignment, and a SET carries one scalar.
func TestDesignProperty3155_FlatSpacingIsRefusedOnSet(t *testing.T) {
	p := spacing3155Prop()
	_, _, err := designPropertyAssignment(&p, "Large")
	if err == nil {
		t.Fatal("a flat value on a Spacing property was accepted by SET; mxbuild refuses it with CE6084")
	}
	if !strings.Contains(err.Error(), "('margin-top': 'Large')") {
		t.Errorf("the message does not name the compound spelling: %v", err)
	}
	// Control: an ordinary option property on the same path still converts.
	opt := ThemeProperty{Name: "Align self", Type: "ToggleButtonGroup", Options: []ThemeOption{{Name: "Left"}}}
	if vt, o, err := designPropertyAssignment(&opt, "Left"); err != nil || vt != "option" || o != "Left" {
		t.Errorf("single-select option = (%q,%q,%v), want (option,Left,nil)", vt, o, err)
	}
}

func spacing3155Theme() *ThemeRegistry {
	return &ThemeRegistry{WidgetProperties: map[string][]ThemeProperty{
		"Widget": {
			spacing3155Prop(),
			{Name: "Align self", Type: "ToggleButtonGroup", Options: []ThemeOption{{Name: "Left"}}},
		},
	}}
}

func TestDesignProperty3155_FlatSpacingIsReportedByCheck(t *testing.T) {
	reg := spacing3155Theme()
	w := &ast.WidgetV3{Type: "container", Name: "ctB", Properties: map[string]any{
		"DesignProperties": []ast.DesignPropertyEntryV3{{Key: "Spacing", Value: "Large"}},
	}}
	got := validateDesignPropsAs(w, "Widget", reg, "page M.P")
	if len(got) != 1 || got[0].RuleID != "MDL-WIDGET12" {
		t.Fatalf("got %#v, want one MDL-WIDGET12", got)
	}
	if !strings.Contains(got[0].Suggestion, "('margin-top': 'Large')") {
		t.Errorf("suggestion does not name the compound spelling: %q", got[0].Suggestion)
	}
	// Control: the compound spelling is silent.
	w.Properties["DesignProperties"] = []ast.DesignPropertyEntryV3{{Key: "Spacing",
		Nested: []ast.DesignPropertyEntryV3{{Key: "margin-top", Value: "Large"}}}}
	if got := validateDesignPropsAs(w, "Widget", reg, "page M.P"); len(got) != 0 {
		t.Errorf("the compound spelling was reported: %#v", got)
	}
}

func TestDesignProperty3155_FlatSpacingIsReportedForAlterStyling(t *testing.T) {
	prog := parseMDL(t, `alter styling on page M.P widget txtA set 'Spacing' = 'Large';`)
	got := validateAlterStylingDesignProps(prog, spacing3155Theme())
	if len(got) != 1 || got[0].RuleID != "MDL-WIDGET12" {
		t.Fatalf("got %#v, want one MDL-WIDGET12", got)
	}
	// Control: a declared single-value property stays silent.
	prog = parseMDL(t, `alter styling on page M.P widget txtA set 'Align self' = 'Left';`)
	if got := validateAlterStylingDesignProps(prog, spacing3155Theme()); len(got) != 0 {
		t.Errorf("a single-select property was reported: %#v", got)
	}
}

func TestDesignProperty3155_FlatSpacingIsRefusedByAlterStylingExec(t *testing.T) {
	prog := parseMDL(t, `alter styling on page M.P widget txtA set 'Spacing' = 'Large';`)
	s := prog.Statements[0].(*ast.AlterStylingStmt)
	err := applyStylingMutator(nil, s, spacing3155Theme())
	if err == nil || !strings.Contains(err.Error(), "'margin-top'") {
		t.Fatalf("err = %v, want a refusal naming the compound spelling", err)
	}
}
