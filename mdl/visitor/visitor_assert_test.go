// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// The assert's operand keeps its settings list whatever the operand ends in —
// a literal, a variable, an attribute path, a qualified name, a call.
func TestAssertStatementOperandShapes(t *testing.T) {
	for _, operand := range []string{"true", "$Ok", "$O/Flag", "contains($S, 'a')", "not($Ok)", "M.IsOk", "$O/Total = 10.5"} {
		prog, errs := Build("create microflow M.F () begin assert " + operand +
			" (FailureMessage: 'Got {1}' with ({1} = toString($O/Total))); end;")
		if len(errs) > 0 {
			t.Errorf("%s: %v", operand, errs)
			continue
		}
		a := prog.Statements[0].(*ast.CreateMicroflowStmt).Body[0].(*ast.AssertStmt)
		if a.FailureMessage == nil || len(a.FailureMessage.Params) != 1 {
			t.Errorf("assert %s: failure message lost (operand parsed as %s)", operand, fmt.Sprintf("%#v", a.Expression))
		}
	}
}

// R11: an unknown or repeated key is an error, with a suggestion.
func TestAssertStatementSettingsKeys(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"assert true (Message: 'x');", "did you mean 'FailureMessage'"},
		{"assert true (FailureMessage: 'x', failuremessage: 'y');", "sets FailureMessage twice"},
	} {
		_, errs := Build("create microflow M.F () begin " + tc.body + " end;")
		if len(errs) == 0 || !strings.Contains(fmt.Sprint(errs), tc.want) {
			t.Errorf("%s: want %q, got %v", tc.body, tc.want, errs)
		}
	}
}

// A testflow has no parameters, return type or toolbox options.
func TestCreateTestflowStatement(t *testing.T) {
	prog, errs := Build("create or modify testflow M.TF folder 'Tests' begin assert 1 = 1; end;")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	s, ok := prog.Statements[0].(*ast.CreateTestflowStmt)
	if !ok {
		t.Fatalf("built %T", prog.Statements[0])
	}
	if s.Name.String() != "M.TF" || s.Folder != "Tests" || !s.CreateOrModify || len(s.Body) != 1 {
		t.Errorf("built %+v", s)
	}
	if _, errs := Build("create testflow M.TF export level hidden begin end;"); len(errs) == 0 {
		t.Error("export level on a testflow: want an error")
	}
	if _, errs := Build("create testflow M.TF ($x: Integer) begin end;"); len(errs) == 0 {
		t.Error("a testflow parameter: want an error")
	}
}
