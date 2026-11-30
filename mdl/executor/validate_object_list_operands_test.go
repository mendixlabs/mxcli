// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// Two gaps the check-gap parity sweep found (f28, f29), measured on MxBuild 11.16.1,
// one flow per case. check and exec accepted every rejected one.
//
//	head / tail / find of an object       CE0097 "The selected 'I' variable must be of type List."
//	count / sum of an object              CE0013 "Input variable 'I' must be of type 'List'."
//	loop over an object                   CE0100 "'I' is of type Sp.Item, but should be of type List."
//	delete / commit of a primitive        CE0041 "Variable 'S' is of type String, but should be of type Object or List."
//	rollback of a primitive               CE0856 "Variable 'S' is of type String, but should be of type Object."
//	the same on an object or list         clean

func flowRules(t *testing.T, params, body string, rule string) []linter.Violation {
	t.Helper()
	src := "mdl 1;\ncreate persistent entity Sp.Item ( Name: String(100), Amount: Decimal );\n" +
		"create microflow Sp.F (" + params + ") returns Boolean as $R begin " + body + " return true; end;\n"
	prog := mustBuild(t, src)
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		if mf, ok := stmt.(*ast.CreateMicroflowStmt); ok {
			for _, v := range ValidateMicroflow(mf) {
				if v.RuleID == rule {
					out = append(out, v)
				}
			}
		}
	}
	return out
}

func TestObjectUsedAsList(t *testing.T) {
	cases := []struct {
		name, params, body, want string
	}{
		{"head of a parameter object", "$I: Sp.Item", "$H = head $I;", "CE0097"},
		{"tail of a parameter object", "$I: Sp.Item", "$H = tail $I;", "CE0097"},
		{"count of a parameter object", "$I: Sp.Item", "$C = count $I;", "CE0013"},
		{"sum of a parameter object", "$I: Sp.Item", "$T = sum $I by Amount;", "CE0013"},
		{"loop over a parameter object", "$I: Sp.Item", "loop $X in $I begin log info node 'n' 'x'; end loop;", "CE0100"},
		{"head of a created object", "", "$N = create Sp.Item (Name = 'x'); $H = head $N;", "CE0097"},
		{"head of a list (control)", "$L: list of Sp.Item", "$H = head $L;", ""},
		{"count of a list (control)", "$L: list of Sp.Item", "$C = count $L;", ""},
		{"loop over a list (control)", "$L: list of Sp.Item", "loop $X in $L begin log info node 'n' 'x'; end loop;", ""},
	}
	for _, c := range cases {
		got := flowRules(t, c.params, c.body, objectAsListRule)
		if c.want == "" {
			if len(got) != 0 {
				t.Errorf("%s: want none, got %+v", c.name, got)
			}
			continue
		}
		if len(got) != 1 || !strings.Contains(got[0].Message, c.want) {
			t.Errorf("%s: want one %s, got %+v", c.name, c.want, got)
		}
	}
}

func TestPrimitiveObjectAction(t *testing.T) {
	cases := []struct {
		name, params, body, want string
	}{
		{"delete a String", "$S: String", "delete $S;", "CE0041"},
		{"delete an Integer", "$N: Integer", "delete $N;", "CE0041"},
		{"commit a String", "$S: String", "commit $S;", "CE0041"},
		{"rollback a String", "$S: String", "rollback $S;", "CE0856"},
		{"delete an object (control)", "$I: Sp.Item", "delete $I;", ""},
		{"delete a list (control)", "$L: list of Sp.Item", "delete $L;", ""},
		{"commit an object (control)", "$I: Sp.Item", "commit $I;", ""},
	}
	for _, c := range cases {
		got := flowRules(t, c.params, c.body, primitiveObjectActionRule)
		if c.want == "" {
			if len(got) != 0 {
				t.Errorf("%s: want none, got %+v", c.name, got)
			}
			continue
		}
		if len(got) != 1 || !strings.Contains(got[0].Message, c.want) {
			t.Errorf("%s: want one %s, got %+v", c.name, c.want, got)
		}
	}
}
