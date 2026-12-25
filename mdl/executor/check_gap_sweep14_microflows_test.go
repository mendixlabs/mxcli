// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 14, f256-f259 f261-f263: a loop over a primitive, a variable
// from one branch used after the split, a microflow-only system variable in a
// nanoflow, a parameter or variable named like a system variable, an item of
// the wrong kind added to a `create list of` list, isNew of a primitive, and a
// literal set to an association. Every case below, reported and control, was
// measured on MxBuild 11.18.0, one project per case.

const x14Head = `mdl 1;
create module X14;
create enumeration X14.Color ( Red 'Red', Green 'Green' );
create persistent entity X14.Item ( Name: String(100), Qty: Integer, C: Enumeration(X14.Color) );
create persistent entity X14.Sub extends X14.Item ( Z: String(10) );
create persistent entity X14.Other ( L: String(10) );
create association X14.Item_Other from X14.Item to X14.Other;
create association X14.Item_Others from X14.Item to X14.Other type ReferenceSet;
`

func x14Flow(params, ret, body string) string {
	return x14Head + "create microflow X14.M (" + params + ") " + ret + " begin\n" + body + "\nend;\n"
}

func x14Nano(params, ret, body string) string {
	return x14Head + "create nanoflow X14.N (" + params + ") " + ret + " begin\n" + body + "\nend;\n"
}

func TestSweep14MicroflowGaps(t *testing.T) {
	const scope = "CE0108"
	reported := []struct{ name, src, want string }{
		// f256: CE0100.
		{"loop over an Integer", x14Flow("$N: Integer", "", "loop $x in $N begin log info 'x'; end loop;"), "CE0100"},
		{"loop over a Decimal", x14Flow("$N: Decimal", "", "loop $x in $N begin log info 'x'; end loop;"), "CE0100"},
		{"loop over a String", x14Flow("$S: String", "", "loop $x in $S begin log info 'x'; end loop;"), "CE0100"},
		// f257: CE0108.
		{"variable from the if branch, no else", x14Flow("$B: Boolean", "returns Integer as $R", "if $B then declare $v Integer = 1; end if; return $v;"), scope},
		{"variable from the else branch", x14Flow("$B: Boolean", "returns Integer as $R", "if $B then log info 'a'; else declare $v Integer = 1; end if; return $v;"), scope},
		{"variable from an if nested in a branch", x14Flow("$B: Boolean", "", "if $B then if $B then declare $v Integer = 1; end if; log info toString($v); end if;"), scope},
		{"variable from one case branch", x14Flow("$I: X14.Item", "returns Integer as $R", "case $I/C when Red then declare $v Integer = 1; when Green then log info 'g'; when (empty) then log info 'e'; end case; return $v;"), scope},
		// f258: CE0109.
		{"currentSession in a nanoflow", x14Nano("", "returns Boolean as $R", "return $currentSession != empty;"), "MDL144:"},
		{"currentUser in a nanoflow", x14Nano("", "returns Boolean as $R", "return $currentUser != empty;"), "MDL144:"},
		{"currentDeviceType in a nanoflow", x14Nano("", "", "declare $s String = getKey($currentDeviceType);"), "MDL144:"},
		// f259: CE0110.
		{"parameter named currentUser", x14Flow("$currentUser: String", "", "log info 'x';"), "MDL143:"},
		{"parameter named latestError", x14Flow("$latestError: String", "", "log info 'x';"), "MDL143:"},
		{"parameter named currentObject", x14Flow("$currentObject: String", "", "log info 'x';"), "MDL143:"},
		{"parameter named latestSoapFault", x14Flow("$latestSoapFault: String", "", "log info 'x';"), "MDL143:"},
		{"variable declared as currentSession", x14Flow("", "", "declare $currentSession String = 'a';"), "MDL143:"},
		{"nanoflow parameter named currentObject", x14Nano("$currentObject: String", "", ""), "MDL143:"},
		{"nanoflow parameter named latestError", x14Nano("$latestError: String", "", ""), "MDL143:"},
		// f261: CE0117.
		{"other entity added to a created list", x14Flow("$O: X14.Other", "", "$L = create list of X14.Item; add $O to $L;"), "MDL130:"},
		{"other entity removed from a created list", x14Flow("$O: X14.Other", "", "$L = create list of X14.Item; remove $O from $L;"), "MDL130:"},
		{"String added to a created list", x14Flow("$S: String", "", "$L = create list of X14.Item; add $S to $L;"), "MDL130:"},
		// f262: CE0117.
		{"isNew of a String", x14Flow("$S: String", "", "if isNew($S) then log info 'x'; end if;"), "isNew() argument 1 must be an Object"},
		{"isNew of an Integer", x14Flow("$N: Integer", "", "if isNew($N) then log info 'x'; end if;"), "isNew() argument 1 must be an Object"},
		// f263: CE0117.
		{"change an association to a String", x14Flow("$I: X14.Item", "", "change $I (X14.Item_Other = 'x');"), "sets X14.Item_Other to 'x', a String value"},
		{"change an association to an Integer", x14Flow("$I: X14.Item", "", "change $I (X14.Item_Other = 5);"), "an Integer value"},
		{"create with an association set to a String", x14Flow("", "", "$I = create X14.Item (X14.Item_Other = 'x');"), "a String value"},
		{"change a reference set to a String", x14Flow("$I: X14.Item", "", "change $I (X14.Item_Others = 'x');"), "a String value"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"loop over a list", x14Flow("$L: List of X14.Item", "", "loop $x in $L begin log info 'x'; end loop;")},
		{"variable declared before the if", x14Flow("$B: Boolean", "returns Integer as $R", "declare $v Integer = 0; if $B then set $v = 1; end if; return $v;")},
		{"variable declared and used in each branch", x14Flow("$B: Boolean", "returns Integer as $R", "if $B then declare $v Integer = 1; return $v; else declare $w Integer = 2; return $w; end if;")},
		{"variable from the if branch when else returns", x14Flow("$B: Boolean", "returns Integer as $R", "if $B then declare $v Integer = 1; else return 0; end if; return $v;")},
		{"variable from the else branch when if returns", x14Flow("$B: Boolean", "returns Integer as $R", "if $B then return 0; else declare $v Integer = 1; end if; return $v;")},
		{"variable from one case branch when the others return", x14Flow("$I: X14.Item", "returns Integer as $R", "case $I/C when Red then declare $v Integer = 1; when Green then return 2; when (empty) then return 3; end case; return $v;")},
		{"currentSession in a microflow", x14Flow("", "returns Boolean as $R", "return $currentSession != empty;")},
		{"latestError read in a nanoflow", x14Nano("", "returns Boolean as $R", "return $latestError != empty;")},
		{"nanoflow parameter named currentUser, then read", x14Nano("$currentUser: String", "returns String as $R", "return $currentUser;")},
		{"nanoflow parameter named currentSession", x14Nano("$currentSession: String", "", "")},
		{"nanoflow parameter named currentDeviceType", x14Nano("$currentDeviceType: String", "", "")},
		{"parameter named User", x14Flow("$User: String", "", "log info 'x';")},
		{"parameter named CurrentUser", x14Flow("$CurrentUser: String", "", "log info 'x';")},
		{"parameter named LATESTERROR", x14Flow("$LATESTERROR: String", "", "log info 'x';")},
		{"parameter named currentPage", x14Flow("$currentPage: String", "", "log info 'x';")},
		{"object of the list's entity added to a created list", x14Flow("$J: X14.Item", "", "$L = create list of X14.Item; add $J to $L;")},
		{"specialization added to a created list", x14Flow("$S: X14.Sub", "", "$L = create list of X14.Item; add $S to $L;")},
		{"isNew of an object", x14Flow("$I: X14.Item", "", "if isNew($I) then log info 'x'; end if;")},
		{"change an association to an object", x14Flow("$I: X14.Item, $O: X14.Other", "", "change $I (X14.Item_Other = $O);")},
		{"change an association to empty", x14Flow("$I: X14.Item", "", "change $I (X14.Item_Other = empty);")},
		{"change a reference set to a list", x14Flow("$I: X14.Item, $L: List of X14.Other", "", "change $I (X14.Item_Others = $L);")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, bad := range []string{"CE0100", scope, "MDL143:", "MDL144:", "MDL130:", "isNew() argument", "value — "} {
				if strings.Contains(got, bad) {
					t.Errorf("check -p must accept this (%q), reported:\n%s", bad, got)
				}
			}
		})
	}
}
