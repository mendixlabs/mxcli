// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// `$R = call microflow …` onto an $R already in scope is a re-assignment, not a
// second declaration (ako/mxcli#1257). A call activity always declares its
// output, so it is written as a call into a fresh variable and a Change
// variable onto $R; without this, mxbuild reports CE0111 "Duplicate variable
// name" (measured, 11.17.0).

func reassignBody(t *testing.T, src string) []ast.MicroflowStatement {
	t.Helper()
	prog, errs := Build(src)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	for _, s := range prog.Statements {
		switch m := s.(type) {
		case *ast.CreateMicroflowStmt:
			return m.Body
		case *ast.CreateNanoflowStmt:
			return m.Body
		}
	}
	t.Fatal("no flow")
	return nil
}

func TestCallReassignmentLowersToChangeVariable_1257(t *testing.T) {
	body := reassignBody(t, `create microflow M.Main () returns integer begin
  $R = call microflow M.Sub(N = 1);
  $R = call microflow M.Sub(N = $R);
  return $R;
end;`)
	if len(body) != 4 {
		t.Fatalf("body has %d statements, want 4 (call, call, set, return): %#v", len(body), body)
	}
	first := body[0].(*ast.CallMicroflowStmt)
	if first.OutputVariable != "R" {
		t.Errorf("first call output = %q, want R (it declares $R)", first.OutputVariable)
	}
	second, ok := body[1].(*ast.CallMicroflowStmt)
	if !ok || second.OutputVariable != "R2" {
		t.Fatalf("second statement = %#v, want a call into $R2", body[1])
	}
	set, ok := body[2].(*ast.MfSetStmt)
	if !ok || set.Target != "R" || set.ReassignedBy != "call microflow M.Sub" {
		t.Fatalf("third statement = %#v, want set $R lowered from the call", body[2])
	}
	if v, ok := set.Value.(*ast.VariableExpr); !ok || v.Name != "R2" {
		t.Errorf("set value = %#v, want $R2", set.Value)
	}
}

// The generated name avoids every name the flow defines, later ones included,
// and a nanoflow call is lowered the same way.
func TestCallReassignmentFreshNameAvoidsLaterDeclarations_1257(t *testing.T) {
	body := reassignBody(t, `create nanoflow M.Main () returns integer begin
  declare $R integer = 0;
  $R = call nanoflow M.Sub();
  declare $R2 integer = 1;
  return $R;
end;`)
	call, ok := body[1].(*ast.CallNanoflowStmt)
	if !ok || call.OutputVariable != "R3" {
		t.Fatalf("body[1] = %#v, want a nanoflow call into $R3", body[1])
	}
	if set, ok := body[2].(*ast.MfSetStmt); !ok || set.Target != "R" {
		t.Fatalf("body[2] = %#v, want set $R", body[2])
	}
}

// What is left alone: a definition in a sibling branch (not in scope), a loop
// iterator, a call with an error handler, and a first definition.
func TestCallReassignmentLeavesUnscopedAndUnsafeCalls_1257(t *testing.T) {
	cases := map[string]string{
		"sibling branch": `create microflow M.Main ($c: boolean) begin
  if $c then
    $R = call microflow M.Sub();
  else
    $R = call microflow M.Sub();
  end if;
end;`,
		"after the branch that defined it": `create microflow M.Main ($c: boolean) begin
  if $c then
    $R = call microflow M.Sub();
  end if;
  $R = call microflow M.Sub();
end;`,
		"loop iterator": `create microflow M.Main ($L: list of M.E) begin
  loop $R in $L begin
    $R = call microflow M.Sub();
  end loop;
end;`,
		"on error": `create microflow M.Main () begin
  declare $R integer = 0;
  $R = call microflow M.Sub() on error continue;
end;`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			var walk func([]ast.MicroflowStatement)
			walk = func(stmts []ast.MicroflowStatement) {
				for _, s := range stmts {
					if set, ok := s.(*ast.MfSetStmt); ok && set.ReassignedBy != "" {
						t.Errorf("lowered a call it must leave alone: %#v", set)
					}
					for _, b := range ast.StatementBodies(s) {
						walk(b)
					}
				}
			}
			walk(reassignBody(t, src))
		})
	}
}

// Inside a branch, a variable declared before the branch is in scope.
func TestCallReassignmentInsideBranchOfOuterVariable_1257(t *testing.T) {
	body := reassignBody(t, `create microflow M.Main ($c: boolean) returns integer begin
  declare $R integer = 0;
  if $c then
    $R = call microflow M.Sub();
  else
    $R = call microflow M.Sub();
  end if;
  return $R;
end;`)
	ifs := body[1].(*ast.IfStmt)
	for _, b := range [][]ast.MicroflowStatement{ifs.ThenBody, ifs.ElseBody} {
		if len(b) != 2 {
			t.Fatalf("branch = %#v, want call + set", b)
		}
	}
	a := ifs.ThenBody[0].(*ast.CallMicroflowStmt).OutputVariable
	c := ifs.ElseBody[0].(*ast.CallMicroflowStmt).OutputVariable
	if a == c || a == "R" || c == "R" {
		t.Errorf("branch outputs %q and %q, want two distinct fresh names (the namespace is flow-wide)", a, c)
	}
}
