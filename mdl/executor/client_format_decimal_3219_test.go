// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#3219 (upstream mendixlabs/mxcli#2234): a page text-template
// parameter `formatDecimal($currentObject/Amount, '#,##0.00')` passed check and
// exec, and mx check answered CE0117 "Error(s) in expression." at the text. A
// page expression runs in the client, where formatDecimal takes only the value.
// Every row measured with mx check on 11.18.0.
func TestTemplateParamClientBuiltins_Issue3219(t *testing.T) {
	cases := []struct {
		name, value string
		want        string // substring of the violation, or "" for none
	}{
		{"report: formatDecimal with a format", "formatDecimal($currentObject/Amount, '#,##0.00')", "formatDecimal"},
		{"formatDecimal with format and tag", "formatDecimal($currentObject/Amount, '#,##0.00', 'en_US')", "formatDecimal"},
		{"formatInteger is not a function", "formatInteger(1000, '#,##0')", "formatInteger"},
		{"formatInteger one argument", "formatInteger(1000)", "formatInteger"},
		{"parseDecimal with a format", "toString(parseDecimal($currentObject/Txt, '#.##'))", "parseDecimal"},
		// Controls, measured clean.
		{"formatDecimal value only", "formatDecimal($currentObject/Amount)", ""},
		{"parseDecimal with a default", "toString(parseDecimal($currentObject/Txt, 0.5))", ""},
		{"formatDateTime with a format", "formatDateTime([%CurrentDateTime%], 'yyyy')", ""},
		{"toString of round", "toString(round($currentObject/Amount))", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := &ast.WidgetV3{Type: "dynamictext", Name: "text1", Properties: map[string]any{
				"ContentParams": []ast.ParamAssignmentV3{{Index: 1, Value: c.value}},
			}}
			vs := validateTemplateParamKinds(w, "page MyFirstModule.Page1")
			if c.want == "" {
				if len(vs) != 0 {
					t.Fatalf("builds, want no violation, got %v", vs)
				}
				return
			}
			if len(vs) != 1 {
				t.Fatalf("want one violation, got %v", vs)
			}
			if !strings.Contains(vs[0].Message, c.want) || !strings.Contains(vs[0].Message, "CE0117") {
				t.Errorf("want a message naming %s and CE0117, got %s", c.want, vs[0].Message)
			}
		})
	}
}

// The same parameter written by `alter page … set (ContentParams: …) on w`.
func TestAlterSetTemplateParamClientBuiltins_Issue3219(t *testing.T) {
	op := &ast.SetPropertyOp{
		Target:     ast.WidgetRef{Widget: "text1"},
		Properties: map[string]any{"ContentParams": []ast.ParamAssignmentV3{{Index: 1, Value: "formatDecimal($currentObject/Amount, '#.##')"}}},
	}
	if vs := validateAlterSetTemplateParamKinds(op, "alter MyFirstModule.Page1"); len(vs) != 1 {
		t.Fatalf("want one violation, got %v", vs)
	}
}

// A nanoflow is a client expression too: the one-argument form builds (check
// used to refuse it with E006, the microflow arity) and the pattern form is
// CE0117 (check used to pass it). Both measured on 11.18.0.
func TestNanoflowClientFormatDecimal_Issue3219(t *testing.T) {
	codes := func(body string) []string {
		prog, errs := visitor.Build("create nanoflow M.N ($d: Decimal, $s: String) returns String\nbegin\n  " + body + "\nend;")
		if len(errs) > 0 {
			t.Fatalf("parse errors: %v", errs)
		}
		var out []string
		for _, vi := range ValidateNanoflow(prog.Statements[0].(*ast.CreateNanoflowStmt)) {
			if vi.RuleID == "E005" || vi.RuleID == "E006" {
				out = append(out, vi.RuleID)
			}
		}
		return out
	}
	if got := codes("declare $a String = formatDecimal($d);\n  return $a;"); len(got) != 0 {
		t.Errorf("formatDecimal(value) builds in a nanoflow, got %v", got)
	}
	if got := codes("declare $a String = formatDecimal($d, '#,##0.00');\n  return $a;"); len(got) != 1 {
		t.Errorf("formatDecimal(value, format) is CE0117 in a nanoflow, got %v", got)
	}
	if got := codes("declare $a String = toString(parseDecimal($s, '#.##'));\n  return $a;"); len(got) != 1 {
		t.Errorf("parseDecimal(value, format) is CE0117 in a nanoflow, got %v", got)
	}
	if got := codes("declare $a String = toString(parseDecimal($s, 0.5));\n  return $a;"); len(got) != 0 {
		t.Errorf("parseDecimal(value, default) builds in a nanoflow, got %v", got)
	}
}
