// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 15, f264 f270 f271: a page button passing a whole object to a
// primitive parameter, two module roles whose names differ only in case, and a
// grant naming an association on the entity it points to. The button cases
// were measured on MxBuild 11.18.0 (CE0117), one project per case; f270 and
// f271 are refused by exec, which check now agrees with.

const x15pHead = `mdl 1;
create module X15P;
create persistent entity X15P.Item ( Name: String(100), Qty: Integer );
create persistent entity X15P.Other ( L: String(10) );
create association X15P.Item_Other from X15P.Item to X15P.Other;
create nanoflow X15P.NInt ($N: Integer) begin end;
create nanoflow X15P.NObj ($O: X15P.Item) begin end;
create microflow X15P.MInt ($N: Integer) begin end;
`

func x15pPage(action string) string {
	return x15pHead + "create page X15P.P ( title: 'p', layout: Atlas_Core.Atlas_Default, params: ( $I: X15P.Item ) ) " +
		"{ dataview dv (datasource: $I) { actionbutton b (caption: 'Go', action: " + action + ") } };\n"
}

func TestSweep15PagesSecurityGaps(t *testing.T) {
	const (
		objArg  = "a X15P.Item object, to $N, an Integer"
		dupRole = "module role already defined in this script"
		member  = "has no member(s) Item_Other"
	)
	reported := []struct{ name, src, want string }{
		// f264: CE0117.
		{"button passing $currentObject to a nanoflow's Integer", x15pPage("call nanoflow X15P.NInt(N = $currentObject)"), objArg},
		{"button passing $currentObject to a microflow's Integer", x15pPage("call microflow X15P.MInt(N = $currentObject)"), objArg},
		// f270: exec refuses "module role already exists".
		{"module roles differing only in case", x15pHead + "create module role X15P.User;\ncreate module role X15P.user;\n", dupRole},
		// f271: exec refuses "entity … has no member(s)".
		{"grant naming an association on its TO entity", x15pHead + "create module role X15P.User;\n" +
			"grant read (L, Item_Other) on entity X15P.Other to X15P.User;\n", member},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"button passing an Integer attribute", x15pPage("call nanoflow X15P.NInt(N = $currentObject/Qty)")},
		{"button passing $currentObject to an object parameter", x15pPage("call nanoflow X15P.NObj(O = $currentObject)")},
		{"two distinct module roles", x15pHead + "create module role X15P.User;\ncreate module role X15P.Admin;\n"},
		{"grant naming the association on its FROM entity", x15pHead + "create module role X15P.User;\n" +
			"grant read (Name, Item_Other) on entity X15P.Item to X15P.User;\n"},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, bad := range []string{"a X15P.Item object", dupRole, member} {
				if strings.Contains(got, bad) {
					t.Errorf("check -p must accept this (%q), reported:\n%s", bad, got)
				}
			}
		})
	}
}
