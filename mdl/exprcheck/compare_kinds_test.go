// SPDX-License-Identifier: Apache-2.0

package exprcheck

import "testing"

// E018: a comparison of operands MxBuild cannot compare. Found by the check-gap
// parity sweep (f26), measured on MxBuild 11.16.1 with an entity attribute of each
// kind, one flow per case:
//
//	DateTime = 'today', DateTime < 'x', Integer = '5', Boolean = 'true', String = 5
//	                                                   CE0117 "Error(s) in expression."
//	DateTime = [%CurrentDateTime%], Integer = 1.5      clean
//	Enumeration = 'Low'                                 already E001
func TestComparisonKinds(t *testing.T) {
	vars := map[string]TypeKind{
		"D": KindDateTime, "I": KindInteger, "L": KindLong, "De": KindDecimal,
		"B": KindBoolean, "S": KindString,
	}
	cases := []struct {
		src  string
		want bool
	}{
		{"$D = 'today'", true},
		{"$D < 'x'", true},
		{"$I = '5'", true},
		{"$B = 'true'", true},
		{"$S = 5", true},
		{"$S != true", true},
		{"$D = [%CurrentDateTime%]", false},
		{"$I = 1.5", false},
		{"$I = $L", false},
		{"$De >= $I", false},
		{"$S = 'x'", false},
		{"$B = false", false},
		{"$D = empty", false},
		// ako/mxcli#3057: a Boolean is never empty; CE0117 on MxBuild 11.12.8.
		{"$B = empty", true},
		{"$B != empty", true},
		{"empty = $B", true},
		{"$S = empty", false},
		{"$Unknown = 'x'", false},
	}
	for _, c := range cases {
		_, hints := (&parserImpl{}).Parse(c.src, Context{Scope: mapScope(vars)})
		got := false
		for _, h := range hints {
			if h.Code == "E018" {
				got = true
			}
		}
		if got != c.want {
			t.Errorf("%s: E018 = %v, want %v (hints %+v)", c.src, got, c.want, hints)
		}
	}
}

// The no-project entry point reports it too when both operands are variables or
// literals: nothing about them needs the project.
func TestComparisonKinds_NoProject(t *testing.T) {
	hs := BuiltinCallHints("$D = 'today'", map[string]TypeKind{"D": KindDateTime})
	if len(hs) != 1 || hs[0].Code != "E018" {
		t.Errorf("want one E018, got %+v", hs)
	}
	if hs := BuiltinCallHints("$D = [%CurrentDateTime%]", map[string]TypeKind{"D": KindDateTime}); len(hs) != 0 {
		t.Errorf("control: want none, got %+v", hs)
	}
}
