// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 16, f272-f276 f281: a list sorted by an association, head of
// a String, a call passing a list to an object parameter or an object to a list
// parameter, a scheduled event naming a nanoflow, and retrieve XPath reading an
// undefined variable. Every case below, reported and control, was measured on
// MxBuild 11.18.0, one project per case.

const x16Head = `mdl 1;
create module X16;
create persistent entity X16.Item ( Name: String(100), Qty: Integer );
create persistent entity X16.Other ( L: String(10) );
create association X16.Item_Other from X16.Item to X16.Other;
create microflow X16.TakesObject ($I: X16.Item) begin end;
create microflow X16.TakesList ($L: List of X16.Item) begin end;
`

func x16Flow(params, body string) string {
	return x16Head + "create microflow X16.M (" + params + ") begin\n" + body + "\nend;\n"
}

func TestSweep16MicroflowGaps(t *testing.T) {
	const (
		sortAssoc = "is an association, and a sort"
		prim      = "MDL118:"
		callKind  = "takes one object, but"
		callList  = "takes a list, but"
		nanoEvent = "which is a nanoflow"
		undefined = "which nothing in this microflow defines"
	)
	event := func(flow string) string {
		return "create scheduled event X16.SE ( Microflow: " + flow +
			", Repeat: Daily, HourOfDay: 4, MinuteOfHour: 0, TimeZone: Server, Enabled: false );\n"
	}
	reported := []struct{ name, src, want string }{
		// f272: CE1613.
		{"sort of a list by an association", x16Flow("$A: List of X16.Item", "$s = sort $A by Item_Other asc;"), sortAssoc},
		// f273: CE0097.
		{"head of a String", x16Flow("$S: String", "$h = head $S;"), prim},
		// f274, f275: CE0117.
		{"call passing a list to an object parameter", x16Flow("$L: List of X16.Item", "call microflow X16.TakesObject(I = $L);"), callKind},
		{"call passing an object to a list parameter", x16Flow("$I: X16.Item", "call microflow X16.TakesList(L = $I);"), callList},
		// f276: CE1613.
		{"scheduled event naming a nanoflow", x16Head + "create nanoflow X16.NJ () begin end;\n" + event("X16.NJ"), nanoEvent},
		// f281: CE0109.
		{"retrieve XPath with an undefined variable", x16Flow("", "retrieve $L from X16.Item where [Name = $Nope];"), undefined},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"sort of a list by an attribute", x16Flow("$A: List of X16.Item", "$s = sort $A by Name asc;")},
		{"head of a list", x16Flow("$A: List of X16.Item", "$h = head $A;")},
		// find / contains of a String is the string function (ledger #53/#63),
		// not a list operation given a String; the example scripts carry both.
		// The scripts are headerless (mdl 0), where the call form is still a
		// list operation statement; under mdl 1 it parses as an expression.
		{"string find of a String, mdl 0", strings.TrimPrefix(x16Flow("$Hay: String, $Needle: String",
			"declare $At Integer = 0; set $At = find($Hay, $Needle);"), "mdl 1;\n")},
		{"string contains of a String, mdl 0", strings.TrimPrefix(x16Flow("$Hay: String, $Needle: String",
			"declare $Match Boolean = false; set $Match = contains($Hay, $Needle);"), "mdl 1;\n")},
		{"call passing an object to an object parameter", x16Flow("$I: X16.Item", "call microflow X16.TakesObject(I = $I);")},
		{"call passing a list to a list parameter", x16Flow("$L: List of X16.Item", "call microflow X16.TakesList(L = $L);")},
		{"scheduled event naming a microflow", x16Head + "create microflow X16.J () begin end;\n" + event("X16.J")},
		{"retrieve XPath with a declared variable", x16Flow("", "declare $V String = 'a'; retrieve $L from X16.Item where [Name = $V];")},
		{"retrieve XPath with a parameter", x16Flow("$P: String", "retrieve $L from X16.Item where [Name = $P];")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, bad := range []string{sortAssoc, prim, callKind, callList, nanoEvent, undefined} {
				if strings.Contains(got, bad) {
					t.Errorf("check -p must accept this (%q), reported:\n%s", bad, got)
				}
			}
		})
	}
}
