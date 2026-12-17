// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#3115 (upstream mendixlabs/mxcli#2168): a List parameter compared
// in a retrieve's XPath — `[M.Parent_Child = $Items]` — passed check while mx
// check 11.17.0 reported CE0161 "Error(s) in XPath constraint." once per
// retrieve. Mendix XPath takes a single object or a primitive there, never a
// list. #2794 caught a database retrieve's list (MDL-RETRIEVE03); a list from
// a parameter, `create list` or a list operation was not judged at all.
//
// Measured on mx check 11.17.0, one flow per row in a fresh project:
//
//	List parameter, `[M.Parent_Child = $Items]`     CE0161
//	same, operands reversed                         CE0161
//	`$L = create list of M.Child;`                  CE0161
//	`$F = filter($Items, …);`                       CE0161
//	List parameter vs an attribute `[Name = $Items]` CE0161
//	nanoflow, List parameter                        CE0161
//	object parameter / String parameter             clean (controls)
//	`$H = head($Items);` / a loop iterator          clean (controls)

func xpathListVarViolations(t *testing.T, src string) []linter.Violation {
	t.Helper()
	prog := parseMDL(t, src)
	for _, stmt := range prog.Statements {
		switch c := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			return ValidateMicroflow(c)
		case *ast.CreateNanoflowStmt:
			return ValidateNanoflow(c)
		}
	}
	t.Fatal("no flow in the parsed program")
	return nil
}

func TestXPathListVariable_Issue3115(t *testing.T) {
	for name, tc := range map[string]struct{ src, variable string }{
		"list parameter": {`create microflow M.MF ($Items: list of M.Child) begin
  retrieve $Found from M.Parent where M.Parent_Child = $Items;
end;`, "Items"},
		"reversed": {`create microflow M.MF ($Items: list of M.Child) begin
  retrieve $Found from M.Parent where $Items = M.Parent_Child;
end;`, "Items"},
		"attribute operand": {`create microflow M.MF ($Items: list of M.Child) begin
  retrieve $Found from M.Parent where Name = $Items;
end;`, "Items"},
		"create list": {`create microflow M.MF () begin
  $L = create list of M.Child;
  retrieve $Found from M.Parent where M.Parent_Child = $L;
end;`, "L"},
		"filter result": {`create microflow M.MF ($Items: list of M.Child) begin
  $F = filter($Items, Name = 'x');
  retrieve $Found from M.Parent where M.Parent_Child = $F;
end;`, "F"},
		"nested in not()": {`create microflow M.MF ($Items: list of M.Child) begin
  retrieve $Found from M.Parent where [not(M.Parent_Child = $Items)];
end;`, "Items"},
		"inside a loop body": {`create microflow M.MF ($Items: list of M.Child, $Others: list of M.Child) begin
  loop $It in $Others begin
    retrieve $Found from M.Parent where M.Parent_Child = $Items;
  end loop;
end;`, "Items"},
		"nanoflow": {`create nanoflow M.NF ($Items: list of M.Child) begin
  retrieve $Found from M.Parent where M.Parent_Child = $Items;
end;`, "Items"},
	} {
		v := findViolation(xpathListVarViolations(t, tc.src), xpathListVariableRule)
		if v == nil {
			t.Errorf("%s: a list variable in an XPath constraint is not reported", name)
			continue
		}
		if v.Severity != linter.SeverityError {
			t.Errorf("%s: severity %v, want error", name, v.Severity)
		}
		for _, want := range []string{"$" + tc.variable, "list", "CE0161", "loop"} {
			if !strings.Contains(v.Message+v.Suggestion, want) {
				t.Errorf("%s: violation lacks %q: %s / %s", name, want, v.Message, v.Suggestion)
			}
		}
	}
}

// CONTROL: a single object or a primitive in the same position is what
// mxbuild accepts (clean on mx check 11.17.0), as is a list rebound to an
// object by head() and a loop iterator over the list.
func TestXPathListVariable_Control_Issue3115(t *testing.T) {
	for name, src := range map[string]string{
		"object parameter": `create microflow M.MF ($Item: M.Child) begin
  retrieve $Found from M.Parent where M.Parent_Child = $Item;
end;`,
		"string parameter": `create microflow M.MF ($S: String) begin
  retrieve $Found from M.Parent where Name = $S;
end;`,
		"head of the list": `create microflow M.MF ($Items: list of M.Child) begin
  $H = head($Items);
  retrieve $Found from M.Parent where M.Parent_Child = $H;
end;`,
		"loop iterator": `create microflow M.MF ($Items: list of M.Child) begin
  loop $It in $Items begin
    retrieve $Found from M.Parent where M.Parent_Child = $It;
  end loop;
end;`,
		"nanoflow object": `create nanoflow M.NF ($Item: M.Child) begin
  retrieve $Found from M.Parent where M.Parent_Child = $Item;
end;`,
		"list counted in an attribute path": `create microflow M.MF ($Items: list of M.Child) begin
  $N = count($Items);
  retrieve $Found from M.Parent where Name = toString($N);
end;`,
	} {
		for _, v := range xpathListVarViolations(t, src) {
			if v.RuleID == xpathListVariableRule || v.RuleID == retrieveListAsObjectRule {
				t.Errorf("%s: unexpected %s: %s", name, v.RuleID, v.Message)
			}
		}
	}
}

// A database retrieve's list is MDL-RETRIEVE03's (#2794): reported once, not
// twice.
func TestXPathListVariable_RetrieveListNotDoubled_Issue3115(t *testing.T) {
	vs := xpathListVarViolations(t, `mdl 1;
create microflow M.MF () begin
  retrieve $U from M.Child where Name = 'a' limit 1;
  retrieve $Found from M.Parent where M.Parent_Child = $U;
end;`)
	if findViolation(vs, retrieveListAsObjectRule) == nil {
		t.Fatalf("MDL-RETRIEVE03 no longer reports the retrieve's list")
	}
	if v := findViolation(vs, xpathListVariableRule); v != nil {
		t.Errorf("the retrieve's list is reported twice: %s", v.Message)
	}
}

// check -p and exec agree: both refuse the list, both accept the object.
func TestCheckExecAgree_XPathListVariable_Issue3115(t *testing.T) {
	const head = `mdl 1;
create module ModL;
create persistent entity ModL.Parent (Name: String(100));
create persistent entity ModL.Child (Name: String(100));
create association ModL.Parent_Child from ModL.Parent to ModL.Child;
create microflow ModL.SUB_Find (%s)
begin
  retrieve $Found from ModL.Parent where [ModL.Parent_Child = %s];
end;`
	exec, _, dir := openPedAppCopy(t)
	bad := fmt.Sprintf(head, "$Items: list of ModL.Child", "$Items")
	got := strings.Join(agreeCheck(t, exec, dir, bad), "\n")
	if !strings.Contains(got, xpathListVariableRule) || !strings.Contains(got, "$Items") {
		t.Errorf("check -p must report %s for the list, reported:\n%s", xpathListVariableRule, got)
	}
	if err := agreeExec(t, exec, bad); err == nil || !strings.Contains(err.Error(), xpathListVariableRule) {
		t.Errorf("exec must refuse the list with %s, got: %v", xpathListVariableRule, err)
	}

	exec2, _, dir2 := openPedAppCopy(t)
	assertAgree(t, exec2, dir2, fmt.Sprintf(head, "$Item: ModL.Child", "$Item"), "")
}
