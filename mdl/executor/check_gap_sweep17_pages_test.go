// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 17, f284 f285 f286 f288: a page URL with a space, a not
// found page and a home page that take a parameter, and a button passing an
// object of another entity to a microflow. Every case below, reported and
// control, was measured on MxBuild 11.18.0, one project per case.

const x17pHead = `mdl 1;
create module X17P;
create persistent entity X17P.Item ( Name: String(100), Qty: Integer );
create persistent entity X17P.Other ( X: String(10) );
create microflow X17P.MO ($O: X17P.Other) begin end;
create microflow X17P.MI ($O: X17P.Item) begin end;
`

func x17pPage(name, props, body string) string {
	return "create page X17P." + name + " ( Title: 'P', Layout: Atlas_Core.Atlas_Default" + props + " ) { " + body + " };\n"
}

func TestSweep17PageGaps(t *testing.T) {
	const (
		url      = "contains a space"
		notFound = "the not found page is X17P.NF"
		home     = "the home page is X17P.H"
		objArg   = "a X17P.Item object, to $O, which takes X17P.Other"
	)
	withParam := ", Params: ( $I: X17P.Item )"
	dv := func(mf string) string {
		return x17pHead + x17pPage("P", withParam, "dataview dv (DataSource: $I) { actionbutton b (Caption: 'Go', Action: call microflow "+mf+" (O = $currentObject)) }")
	}
	reported := []struct{ name, src, want string }{
		// f284: CE0563.
		{"page URL with a space", x17pHead + x17pPage("P", ", Url: 'a b'", "dynamictext t (content: 'x')"), url},
		// f285, f286: CE0529.
		{"not found page with a parameter", x17pHead + x17pPage("NF", withParam, "dynamictext t (content: 'x')") +
			"alter navigation Responsive { set not found page X17P.NF; };\n", notFound},
		{"home page with a parameter", x17pHead + x17pPage("H", withParam, "dynamictext t (content: 'x')") +
			"alter navigation Responsive { set home page X17P.H; };\n", home},
		// f288: CE0117 for $currentObject, CE0115 for the page parameter.
		{"button passing $currentObject of another entity", dv("X17P.MO"), objArg},
		{"button passing a page parameter of another entity", x17pHead + x17pPage("P", withParam,
			"actionbutton b (Caption: 'Go', Action: call microflow X17P.MO (O = $I))"), objArg},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"page URL with dash, underscore and dot", x17pHead + x17pPage("P", ", Url: 'a-b_c.d'", "dynamictext t (content: 'x')")},
		{"page URL with a slash", x17pHead + x17pPage("P", ", Url: 'a/b'", "dynamictext t (content: 'x')")},
		{"not found page without a parameter", x17pHead + x17pPage("NF", "", "dynamictext t (content: 'x')") +
			"alter navigation Responsive { set not found page X17P.NF; };\n"},
		{"home page without a parameter", x17pHead + x17pPage("H", "", "dynamictext t (content: 'x')") +
			"alter navigation Responsive { set home page X17P.H; };\n"},
		{"button passing $currentObject of the same entity", dv("X17P.MI")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, bad := range []string{url, notFound, home, objArg} {
				if strings.Contains(got, bad) {
					t.Errorf("check -p must accept this (%q), reported:\n%s", bad, got)
				}
			}
		})
	}
}
