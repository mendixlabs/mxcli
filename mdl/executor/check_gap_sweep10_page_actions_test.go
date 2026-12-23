// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 10, f219-f222: page actions and bindings. Every case below,
// reported and control, was measured on MxBuild 11.18.0, one project per case.

const a10Head = `mdl 1;
create module A10;
create persistent entity A10.Item ( Name: String(100), Qty: Integer, Amount: Decimal, Flag: Boolean );
create persistent entity A10.Other ( V: Integer );
create persistent entity A10.Base ( V: Integer );
create persistent entity A10.Sub extends A10.Base ( W: Integer );
`

const a10Layout = "Layout: Atlas_Core.Atlas_Default"

func a10DataView(widget string) string {
	return a10Head + "create page A10.P ( Title: 'P', " + a10Layout + ", Params: ( $I: A10.Item ) ) " +
		"{ dataview dv (DataSource: $I) { " + widget + " } };\n"
}

func a10CreateThenShow(target, entity string) string {
	return a10Head + target + "\ncreate page A10.P ( Title: 'P', " + a10Layout + " ) " +
		"{ actionbutton b (Caption: 'New', Action: CREATE OBJECT " + entity + " THEN SHOW PAGE A10.T) };\n"
}

func a10Gallery(body string) string {
	return a10Head + "create page A10.P ( Title: 'P', " + a10Layout + " ) { gallery g (DataSource: database A10.Item) { " + body + " } };\n"
}

func TestSweep10PageActionGaps(t *testing.T) {
	snippet := "create snippet A10.S ( Params: ( $Y: A10.Item ) ) { };\n"
	otherSnippet := "create snippet A10.S ( Params: ( $Y: A10.Other ) ) { };\n"
	reported := []struct{ name, src, want string }{
		{"open link from an Integer attribute", a10DataView("actionbutton b (Caption: 'Go', Action: OPEN LINK $currentObject/Qty)"), "an Integer attribute"},
		{"open link from a Decimal attribute", a10DataView("actionbutton b (Caption: 'Go', Action: OPEN LINK $currentObject/Amount)"), "a Decimal attribute"},
		{"open link from a Boolean attribute", a10DataView("actionbutton b (Caption: 'Go', Action: OPEN LINK $currentObject/Flag)"), "a Boolean attribute"},
		{"create object then a page with no parameter", a10CreateThenShow("create page A10.T ( Title: 'T', "+a10Layout+" ) { };", "A10.Item"), "takes no parameter"},
		{"create object then a page of another entity", a10CreateThenShow("create page A10.T ( Title: 'T', "+a10Layout+", Params: ( $X: A10.Other ) ) { };", "A10.Item"), "CE7411"},
		{"create object then a page with an Integer parameter", a10CreateThenShow("create page A10.T ( Title: 'T', "+a10Layout+", Params: ( $N: Integer ) ) { };", "A10.Item"), "not an object"},
		{"create object then a page with two parameters of it", a10CreateThenShow("create page A10.T ( Title: 'T', "+a10Layout+", Params: ( $X: A10.Item, $Z: A10.Item ) ) { };", "A10.Item"), "CE1620"},
		{"snippet argument naming a data view of another entity", strings.Replace(a10DataView("snippetcall sc (Snippet: A10.S, Params: (Y = $dv))"), "create page", otherSnippet+"create page", 1), "names the data container `dv`"},
		{"snippet argument naming a data view of the same entity", strings.Replace(a10DataView("snippetcall sc (Snippet: A10.S, Params: (Y = $dv))"), "create page", snippet+"create page", 1), "names the data container `dv`"},
		{"gallery item bound to an unknown attribute", a10Gallery("textbox t (Label: 'L', Attribute: Nope)"), "has no attribute Nope"},
		{"gallery template bound to an unknown attribute", a10Gallery("template t1 { textbox t (Label: 'L', Attribute: Nope) }"), "has no attribute Nope"},
		{"gallery filter bound to an unknown attribute", a10Gallery("filter f1 { textbox t (Label: 'L', Attribute: Nope) }"), "has no attribute Nope"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"open link from a String attribute", a10DataView("actionbutton b (Caption: 'Go', Action: OPEN LINK $currentObject/Name)")},
		{"create object then a page taking it", a10CreateThenShow("create page A10.T ( Title: 'T', "+a10Layout+", Params: ( $X: A10.Item ) ) { };", "A10.Item")},
		{"create object then a page taking its generalization", a10CreateThenShow("create page A10.T ( Title: 'T', "+a10Layout+", Params: ( $X: A10.Base ) ) { };", "A10.Sub")},
		{"snippet argument $currentObject", strings.Replace(a10DataView("snippetcall sc (Snippet: A10.S, Params: (Y = $currentObject))"), "create page", snippet+"create page", 1)},
		{"snippet argument the page parameter", strings.Replace(a10DataView("snippetcall sc (Snippet: A10.S, Params: (Y = $I))"), "create page", snippet+"create page", 1)},
		{"gallery item bound to a known attribute", a10Gallery("textbox t (Label: 'L', Attribute: Name)")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, s := range []string{"open link reads", "MDL140", "names the data container", "has no attribute"} {
				if strings.Contains(got, s) {
					t.Errorf("check -p must accept this, reported:\n%s", got)
					break
				}
			}
		})
	}
}
