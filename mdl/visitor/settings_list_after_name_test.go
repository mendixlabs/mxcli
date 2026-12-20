// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// An ADR-0013 settings list after an operand that ends in a name parsed as a
// call of that name: `$O/Value (Tags: (…))` became `$O / Value(Tags : (…))`
// (`:` is OQL division), so the tags were silently dropped with no error.
func TestSettingsListAfterNameIsNotACall(t *testing.T) {
	prog, errs := Build("create microflow M.F ($O: M.E) begin " +
		"set gauge 'acme.g' to $O/Value (Tags: ('k': 'v')); " +
		"increment counter 'acme.c' by $O/Count (Tags: ('k': 'v')); " +
		"end;")
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	body := prog.Statements[0].(*ast.CreateMicroflowStmt).Body
	g := body[0].(*ast.SetGaugeStmt)
	if len(g.Tags) != 1 {
		t.Errorf("set gauge … to $O/Value (Tags: …): %d tags, want 1 (value parsed as %#v)", len(g.Tags), g.Value)
	}
	c := body[1].(*ast.IncrementCounterStmt)
	if len(c.Tags) != 1 {
		t.Errorf("increment counter … by $O/Count (Tags: …): %d tags, want 1 (by parsed as %#v)", len(c.Tags), c.By)
	}
}

// CONTROL: a real call keeps parsing as one, with or without a space.
func TestFunctionCallWithSpaceStillACall(t *testing.T) {
	prog, errs := Build("create microflow M.F ($S: String) begin " +
		"$a = contains ($S, 'x'); $b = toUpperCase($S); end;")
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	for _, st := range prog.Statements[0].(*ast.CreateMicroflowStmt).Body {
		d, ok := st.(*ast.DeclareStmt)
		var e ast.Expression
		if ok {
			e = d.InitialValue
		} else if a, ok := st.(*ast.MfSetStmt); ok {
			e = a.Value
		}
		if src, ok := e.(*ast.SourceExpr); ok {
			e = src.Expression
		}
		if _, ok := e.(*ast.FunctionCallExpr); !ok {
			t.Errorf("%T: %#v, want a function call", st, e)
		}
	}
}
