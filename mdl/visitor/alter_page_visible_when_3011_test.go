// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// #3011: `set (Visible: "Status" in (Running))` — the form DESCRIBE prints for
// Studio Pro's "based on attribute value" — was parsed as an expression and
// stored as `Status in (Running)`, CE0117. It must read as CREATE PAGE reads it.
func TestAlterSetVisibleWhen_3011(t *testing.T) {
	cases := []struct{ src, key, attr string }{
		{`alter page M.P { set (Visible: "Status" in (Running, empty)) on t1; };`, "VisibleWhen", "Status"},
		{`alter page M.P { set (Editable: Status in (Draft)) on t1; };`, "EditableWhen", "Status"},
		{`alter page M.P { set (Visible: $Order.Status in (Open)) on t1; };`, "VisibleWhen", "$Order.Status"},
	}
	for _, c := range cases {
		prog, errs := Build("mdl 1;\n" + c.src)
		if len(errs) > 0 {
			t.Fatalf("%s: parse: %v", c.src, errs[0])
		}
		op := prog.Statements[0].(*ast.AlterPageStmt).Operations[0].(*ast.SetPropertyOp)
		vw, ok := op.Properties[c.key].(*ast.VisibleWhenV3)
		if !ok {
			t.Errorf("%s: properties %v, want %s", c.src, op.Properties, c.key)
			continue
		}
		if vw.Attribute != c.attr {
			t.Errorf("%s: attribute %q, want %q", c.src, vw.Attribute, c.attr)
		}
	}
	// CONTROL: a real expression is still an expression.
	prog, _ := Build("mdl 1;\nalter page M.P { set (Visible: $currentObject/Name != '') on t1; };")
	op := prog.Statements[0].(*ast.AlterPageStmt).Operations[0].(*ast.SetPropertyOp)
	if _, ok := op.Properties["VisibleIf"]; !ok {
		t.Errorf("expression form: properties %v, want VisibleIf", op.Properties)
	}
}
