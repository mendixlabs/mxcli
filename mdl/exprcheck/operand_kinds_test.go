// SPDX-License-Identifier: Apache-2.0

package exprcheck

import "testing"

// E018 (ordering a Boolean or an enumeration) and E019 (arithmetic on a
// String, Boolean or DateTime), check-gap sweep 9 f198 f200. Each case was
// measured on MxBuild 11.16.1, one flow per case; the reported ones are CE0117
// "Error(s) in expression.". The enumeration-against-enumeration cases need a
// catalog and are covered by the executor test.
func TestOperandKinds(t *testing.T) {
	vars := map[string]TypeKind{
		"S": KindString, "I": KindInteger, "L": KindLong, "De": KindDecimal,
		"B": KindBoolean, "D": KindDateTime, "E": KindEnumeration,
	}
	cases := []struct {
		src, want string // want "" = no E018/E019
	}{
		{"'a' - 1", "E019"},
		{"1 - 'a'", "E019"},
		{"$S - $S", "E019"},
		{"$S - $I", "E019"},
		{"'a' * 2", "E019"},
		{"'a' div 2", "E019"},
		{"'a' : 2", "E019"},
		{"'a' mod 2", "E019"},
		{"true - 1", "E019"},
		{"[%CurrentDateTime%] - [%CurrentDateTime%]", "E019"},
		{"$D - $D", "E019"},
		{"true < false", "E018"},
		{"$B < true", "E018"},
		{"$B >= false", "E018"},
		{"$E < $E", "E018"},
		// Not reported. `'x' + 1` and `$N * 2` / `$N - 1` were measured clean; the
		// rest are shapes the rules must leave alone (numbers, = on Booleans,
		// ordering Strings and DateTimes, an operand of unknown kind).
		{"'x' + 1", ""},
		{"$I * 2", ""},
		{"$I - 1", ""},
		{"$De div $I", ""},
		{"$L mod 3", ""},
		{"$B = true", ""},
		{"$I < $De", ""},
		{"$S < 'b'", ""},
		{"$D < [%CurrentDateTime%]", ""},
		{"$Unknown - 1", ""},
	}
	for _, c := range cases {
		_, hints := (&parserImpl{}).Parse(c.src, Context{Scope: mapScope(vars)})
		got := ""
		for _, h := range hints {
			if h.Code == "E018" || h.Code == "E019" {
				got = h.Code
			}
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q (hints %+v)", c.src, got, c.want, hints)
		}
	}
}

// The no-project entry point reports E019 too: literals and variables are all
// it needs.
func TestOperandKinds_NoProject(t *testing.T) {
	if hs := BuiltinCallHints("'a' - 1", nil); len(hs) != 1 || hs[0].Code != "E019" {
		t.Errorf("want one E019, got %+v", hs)
	}
	if hs := BuiltinCallHints("1 - 2", nil); len(hs) != 0 {
		t.Errorf("control: want none, got %+v", hs)
	}
}
