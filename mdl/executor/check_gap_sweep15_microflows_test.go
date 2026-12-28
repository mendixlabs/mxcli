// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 15, f265-f269: an object or a list given to a function that
// takes a plain value, a cast that is not the first statement of a split type
// branch, a split type on a primitive, a sort by an association, and an
// aggregate of a primitive. Every case below, reported and control, was
// measured on MxBuild 11.18.0, one project per case.

const x15Head = `mdl 1;
create module X15;
create persistent entity X15.Item ( Name: String(100), Qty: Integer );
create persistent entity X15.Sub extends X15.Item ( Z: String(10) );
create persistent entity X15.Other ( L: String(10) );
create association X15.Item_Other from X15.Item to X15.Other;
`

func x15Flow(params, body string) string {
	return x15Head + "create microflow X15.M (" + params + ") begin\n" + body + "\nend;\n"
}

func TestSweep15MicroflowGaps(t *testing.T) {
	const (
		funcArg = "argument 1 must be"
		cast    = "MDL146:"
		prim    = "MDL118:"
		sortBy  = "is an association, and a sort"
	)
	split := func(branch string) string {
		return "split type $I when X15.Sub then " + branch +
			" when X15.Item then log info 'i'; when (empty) then log info 'e'; end split;"
	}
	reported := []struct{ name, src, want string }{
		// f265: CE0117.
		{"trim of an object", x15Flow("$I: X15.Item", "declare $x String = trim($I);"), funcArg},
		{"toUpperCase of an object", x15Flow("$I: X15.Item", "declare $x String = toUpperCase($I);"), funcArg},
		{"parseInteger of an object", x15Flow("$I: X15.Item", "declare $x Integer = parseInteger($I);"), funcArg},
		{"substring of an object", x15Flow("$I: X15.Item", "declare $x String = substring($I, 1);"), funcArg},
		{"addDays of an object", x15Flow("$I: X15.Item", "declare $x DateTime = addDays($I, 1);"), funcArg},
		{"round of an object", x15Flow("$I: X15.Item", "declare $x Integer = round($I);"), funcArg},
		{"length of an object", x15Flow("$I: X15.Item", "declare $x Integer = length($I);"), funcArg},
		{"trim of a list", x15Flow("$L: List of X15.Item", "declare $x String = trim($L);"), funcArg},
		{"toUpperCase of a list", x15Flow("$L: List of X15.Item", "declare $x String = toUpperCase($L);"), funcArg},
		{"contains of a list", x15Flow("$L: List of X15.Item", "declare $x Boolean = contains($L, 'a');"), funcArg},
		// f266: CE0030.
		{"cast outside a split type", x15Flow("$I: X15.Item", "cast $S;"), cast},
		{"cast as the second statement of a branch", x15Flow("$I: X15.Item", split("log info 'x'; cast $S; log info $S/Z;")), cast},
		{"cast inside an if in a branch", x15Flow("$I: X15.Item", split("if true then cast $S; log info $S/Z; end if;")), cast},
		// f267: CE0088.
		{"split type on a String", x15Flow("$S: String", "split type $S when X15.Sub then log info 'a'; when (empty) then log info 'b'; end split;"), prim},
		{"split type on an Integer", x15Flow("$N: Integer", "split type $N when X15.Sub then log info 'a'; when (empty) then log info 'b'; end split;"), prim},
		// f268: CE1613.
		{"sort by an association", x15Flow("", "retrieve $L from X15.Item sort by Item_Other asc;"), sortBy},
		// f269: CE0013.
		{"count of a String", x15Flow("$S: String", "$x = count $S;"), prim},
		{"count of an Integer", x15Flow("$N: Integer", "$x = count $N;"), prim},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"trim of an attribute", x15Flow("$I: X15.Item", "declare $x String = trim($I/Name);")},
		{"length of a list parameter", x15Flow("$L: List of X15.Item", "declare $x Integer = length($L);")},
		{"length of a retrieved list", x15Flow("", "retrieve $L from X15.Item; declare $x Integer = length($L);")},
		{"length of a created list", x15Flow("", "$L = create list of X15.Item; declare $x Integer = length($L);")},
		{"cast as the first statement of a branch", x15Flow("$I: X15.Item", split("cast $S; log info $S/Z;"))},
		{"split type on an object", x15Flow("$I: X15.Item", split("log info 'a';"))},
		{"sort by an attribute", x15Flow("", "retrieve $L from X15.Item sort by Name asc;")},
		{"sort by an attribute over an association", x15Flow("", "retrieve $L from X15.Item sort by Item_Other/L asc;")},
		{"count of a list", x15Flow("$L: List of X15.Item", "$x = count $L;")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, bad := range []string{funcArg, cast, prim, sortBy} {
				if strings.Contains(got, bad) {
					t.Errorf("check -p must accept this (%q), reported:\n%s", bad, got)
				}
			}
		})
	}
}
