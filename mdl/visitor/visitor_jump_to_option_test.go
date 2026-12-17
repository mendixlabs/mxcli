// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#2703: `generate jump to options` and `apply jump to option` parse
// to their statements, with or without an output variable and an `on error`
// clause; `option` and `options` stay usable as names.
func TestJumpToOptionStatements(t *testing.T) {
	prog, errs := Build(`create microflow M.JumpTo ($Workflow: System.Workflow)
begin
  $WorkflowJumpToDetails = generate jump to options $Workflow;
  generate jump to options $Workflow on error continue;
  $Applied = apply jump to option $WorkflowJumpToDetails on error rollback;
  apply jump to option $WorkflowJumpToDetails;
  $Options = 1;
  $Option = 2;
end;`)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	body := prog.Statements[0].(*ast.CreateMicroflowStmt).Body
	if len(body) != 6 {
		t.Fatalf("body has %d statements, want 6: %#v", len(body), body)
	}
	type gen struct{ out, wf, eh string }
	for i, w := range []gen{{"WorkflowJumpToDetails", "Workflow", ""}, {"", "Workflow", "continue"}} {
		s, ok := body[i].(*ast.GenerateJumpToOptionsStmt)
		if !ok {
			t.Fatalf("statement %d is %T, want *ast.GenerateJumpToOptionsStmt", i, body[i])
		}
		if got := (gen{s.OutputVariable, s.WorkflowVariable, ehType(s.ErrorHandling)}); got != w {
			t.Errorf("statement %d = %+v, want %+v", i, got, w)
		}
	}
	type apply struct{ out, details, eh string }
	for i, w := range []apply{{"Applied", "WorkflowJumpToDetails", "rollback"}, {"", "WorkflowJumpToDetails", ""}} {
		s, ok := body[2+i].(*ast.ApplyJumpToOptionStmt)
		if !ok {
			t.Fatalf("statement %d is %T, want *ast.ApplyJumpToOptionStmt", 2+i, body[2+i])
		}
		if got := (apply{s.OutputVariable, s.JumpToDetailsVariable, ehType(s.ErrorHandling)}); got != w {
			t.Errorf("statement %d = %+v, want %+v", 2+i, got, w)
		}
	}
	if reflect.TypeOf(body[4]) == reflect.TypeOf(body[0]) || reflect.TypeOf(body[5]) == reflect.TypeOf(body[2]) {
		t.Error("an assignment to $Options / $Option parsed as a jump-to statement")
	}
}

func ehType(eh *ast.ErrorHandlingClause) string {
	if eh == nil {
		return ""
	}
	switch eh.Type {
	case ast.ErrorHandlingContinue:
		return "continue"
	case ast.ErrorHandlingRollback:
		return "rollback"
	}
	return string(eh.Type)
}
