// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3189 (mendixlabs/mxcli#2219): a page text-template parameter whose
// expression returns a number — `{1} = floor(daysBetween(…))` — passed check
// and exec, and mx check failed CE0117 "Error(s) in expression." at the text.
// A text-template parameter's expression must return a String; Mendix does not
// convert one. toString(…) around the same value builds.
func TestTemplateParamExpressionKind_Issue3189(t *testing.T) {
	cases := []struct {
		name, key, value string
		want             bool
		suggest          string
	}{
		{"report: floor of daysBetween", "ContentParams",
			"floor(daysBetween($currentObject/DueDate, [%CurrentDateTime%]))", true, "toString("},
		{"integer literal", "ContentParams", "42", true, "toString(42)"},
		{"arithmetic", "CaptionParams", "1 + 2", true, "toString(1 + 2)"},
		{"comparison", "ContentParams", "1 > 0", true, "toString(1 > 0)"},
		{"pluggable text-template params", "headerTextParams", "length('abc')", true, "toString("},
		// Controls: what builds, and what cannot be typed here.
		{"toString wrapped", "ContentParams",
			"toString(floor(daysBetween($currentObject/DueDate, [%CurrentDateTime%])))", false, ""},
		{"string literal", "ContentParams", "'days'", false, ""},
		{"formatDecimal", "ContentParams", "formatDecimal(1.5, '#.##')", false, ""},
		{"attribute binding", "ContentParams", "DueDate", false, ""},
		{"variable path", "ContentParams", "$Order/DueDate", false, ""},
		{"string concat", "ContentParams", "'a' + 'b'", false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := &ast.WidgetV3{Type: "dynamictext", Name: "textDays", Properties: map[string]any{
				c.key: []ast.ParamAssignmentV3{{Index: 1, Value: c.value}},
			}}
			vs := validateTemplateParamKinds(w, "page MyFirstModule.Order_Edit")
			if got := len(vs) > 0; got != c.want {
				t.Fatalf("violation = %v, want %v (%v)", got, c.want, vs)
			}
			if !c.want {
				return
			}
			v := vs[0]
			if v.RuleID != templateArgumentStringRule || !strings.Contains(v.Message, "CE0117") {
				t.Errorf("want %s naming CE0117, got %s: %s", templateArgumentStringRule, v.RuleID, v.Message)
			}
			if !strings.Contains(v.Message+v.Suggestion, c.suggest) {
				t.Errorf("want a %q suggestion, got %q / %q", c.suggest, v.Message, v.Suggestion)
			}
		})
	}
}

// The same parameter written by `alter page … set (ContentParams: …) on w`.
func TestAlterSetTemplateParamExpressionKind_Issue3189(t *testing.T) {
	op := &ast.SetPropertyOp{
		Target:     ast.WidgetRef{Widget: "textDays"},
		Properties: map[string]any{"ContentParams": []ast.ParamAssignmentV3{{Index: 1, Value: "1 + 2"}}},
	}
	vs := validateAlterSetTemplateParamKinds(op, "alter MyFirstModule.Order_Edit")
	if len(vs) != 1 || vs[0].RuleID != templateArgumentStringRule {
		t.Fatalf("want one %s, got %v", templateArgumentStringRule, vs)
	}
	op.Properties["ContentParams"] = []ast.ParamAssignmentV3{{Index: 1, Value: "toString(1 + 2)"}}
	if vs := validateAlterSetTemplateParamKinds(op, "alter MyFirstModule.Order_Edit"); len(vs) != 0 {
		t.Fatalf("toString(…) builds and must pass, got %v", vs)
	}
}
