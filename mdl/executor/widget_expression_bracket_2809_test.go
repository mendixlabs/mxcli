// SPDX-License-Identifier: Apache-2.0

// A pluggable widget's Expression property written in brackets
// (ako/mxcli#2809, mendixlabs/mxcli#2050 — the entity picker's `Placeholder:`).
//
// Every other spelling of an Expression property's value reaches the model:
// quoted, bare, and through the `Placeholder:` grammar keyword. The bracketed
// one, `placeholder: [$currentObject/Name]`, parses as propertyValueV3's array
// alternative into a []string, which the writer stringified to "" — so `check`
// passed, `exec` reported "Created page", and the widget was stored with the
// template's default. MDL-WIDGET32 refused the same spelling for DynamicClasses
// only; for a pluggable Expression property nothing did.
package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/widgets/mpk"
)

const entityPickerID = "com.example.widget.entitypicker.EntityPicker"

func entityPickerLikeDef() *WidgetDefinition {
	return GenerateDefJSON(&mpk.WidgetDefinition{
		ID: entityPickerID, Name: "Entity Picker", IsPluggable: true,
		Properties: []mpk.PropertyDef{
			{Key: "placeholder", Type: "expression"},
			{Key: "enabled", Type: "expression", DefaultValue: "true"},
		},
	}, "ENTITYPICKER")
}

func entityPickerWidget(t *testing.T, props string) *ast.WidgetV3 {
	t.Helper()
	src := "create page Mod.P (Title: 'T') {\n  pluggablewidget '" + entityPickerID + "' ep (" + props + ")\n}"
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse %q: %v", props, errs)
	}
	return prog.Statements[0].(*ast.CreatePageStmtV3).Widgets[0]
}

// The spellings the report used, and the bare one describe prints for other
// widgets, store the expression's text.
func TestResolveMapping_EntityPickerPlaceholderSpellings_2809(t *testing.T) {
	def := entityPickerLikeDef()
	m, ok := mappingFor(def, "placeholder")
	if !ok {
		t.Fatal("placeholder: no mapping")
	}
	engine := &PluggableWidgetEngine{pageBuilder: &pageBuilder{}}
	for _, tc := range []struct{ prop, want string }{
		{"Placeholder: '$currentObject/Name'", "$currentObject/Name"},
		{"placeholder: '$currentObject/Name'", "$currentObject/Name"},
		{"placeholder: $currentObject/Name", "$currentObject/Name"},
		{"placeholder: 'Pick ' + $currentObject/Name", "'Pick ' + $currentObject/Name"},
	} {
		ctx, err := engine.resolveMapping(m, entityPickerWidget(t, tc.prop))
		if err != nil {
			t.Fatalf("%s: %v", tc.prop, err)
		}
		if ctx.PrimitiveVal != tc.want {
			t.Errorf("%s: expression = %q, want %q", tc.prop, ctx.PrimitiveVal, tc.want)
		}
	}
}

// The bracketed spelling cannot be stored as written (the list loses the
// expression's whitespace, and an expression property holds one expression),
// so exec refuses it rather than writing the template default in its place.
func TestResolveMapping_BracketedExpressionIsRefused_2809(t *testing.T) {
	def := entityPickerLikeDef()
	engine := &PluggableWidgetEngine{pageBuilder: &pageBuilder{}}
	for _, tc := range []struct{ key, prop string }{
		{"placeholder", "placeholder: [$currentObject/Name]"},
		{"placeholder", "Placeholder: [$currentObject/Name + 'x']"},
		{"enabled", "enabled: [$currentObject/Locked]"},
	} {
		m, _ := mappingFor(def, tc.key)
		ctx, err := engine.resolveMapping(m, entityPickerWidget(t, tc.prop))
		if err == nil {
			t.Errorf("%s: accepted (expression %q) — the value is dropped on write", tc.prop, ctx.PrimitiveVal)
			continue
		}
		if !strings.Contains(err.Error(), "bracketed") || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("%s: error does not name the key and the brackets: %v", tc.prop, err)
		}
	}
}

// check refuses it too, with the rule that already covers the same spelling on
// DynamicClasses — an error, so exec stops before writing.
func TestValidate_BracketedPluggableExpressionIsWidget32_2809(t *testing.T) {
	def := entityPickerLikeDef()
	w := entityPickerWidget(t, "placeholder: [$currentObject/Name], enabled: [$currentObject/Locked]")
	got := validateWidgetExpressionValues(w, def, nil, false, "page Mod.P")
	var keys []string
	for _, v := range got {
		if v.RuleID != "MDL-WIDGET32" {
			t.Errorf("unexpected %s: %s", v.RuleID, v.Message)
			continue
		}
		if v.Severity != linter.SeverityError {
			t.Errorf("MDL-WIDGET32 is %v, want an error (exec refuses only on errors)", v.Severity)
		}
		for _, k := range []string{"enabled", "placeholder"} {
			if strings.Contains(v.Message, "`"+k+"`") {
				keys = append(keys, k)
			}
		}
	}
	if strings.Join(keys, ",") != "enabled,placeholder" {
		t.Errorf("MDL-WIDGET32 reported for %v, want enabled and placeholder", keys)
	}

	// Control: the unbracketed spellings draw nothing.
	ok := entityPickerWidget(t, "placeholder: '$currentObject/Name', enabled: $currentObject/Locked")
	if got := validateWidgetExpressionValues(ok, def, nil, false, "page Mod.P"); len(got) != 0 {
		t.Errorf("unbracketed expressions reported: %v", got)
	}
}
