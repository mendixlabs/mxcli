// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 13, f249 f250 f251 f254: a page URL segment naming no
// parameter, an object as a text-template parameter, a button passing an object
// of the wrong entity to a page, and a data source naming a parameter that is
// not an object. Every case below, reported and control, was measured on
// MxBuild 11.18.0, one project per case, or (the data sources) refused by exec.

const p13Head = `mdl 1;
create module P13;
create persistent entity P13.Item ( Name: String(100), Qty: Integer );
create persistent entity P13.Sub extends P13.Item ( Z: String(10) );
create persistent entity P13.Other ( L: String(10) );
create page P13.PO ( Title: 'PO', Layout: Atlas_Core.Atlas_Default, Params: ( $O: P13.Other ) ) { dynamictext t (Content: 'x') };
create page P13.PI ( Title: 'PI', Layout: Atlas_Core.Atlas_Default, Params: ( $J: P13.Item ) ) { dynamictext t (Content: 'x') };
create page P13.PS ( Title: 'PS', Layout: Atlas_Core.Atlas_Default, Params: ( $J: P13.Sub ) ) { dynamictext t (Content: 'x') };
`

func p13Page(head, body string) string {
	return p13Head + "create page P13.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default" + head + " ) { " + body + " };\n"
}

func TestSweep13PageGaps(t *testing.T) {
	item := ", Params: ( $I: P13.Item )"
	reported := []struct{ name, src, want string }{
		{"URL segment naming no parameter", p13Page(", Url: 'items/{Nope}'", "dynamictext t (Content: 'x')"), "MDL-PAGE21:"},
		{"URL segment naming no parameter beside a real one", p13Page(", Url: 'items/{I}/{Nope}'"+item, "dynamictext t (Content: 'x')"), "MDL-PAGE21:"},
		{"$currentObject as a dynamic-text parameter", p13Page(item, "dataview dv (DataSource: $I) { dynamictext t (Content: 'q {1}', ContentParams: ({1} = $currentObject)) }"), "MDL-PAGE22:"},
		{"an object parameter as a dynamic-text parameter", p13Page(item, "dataview dv (DataSource: $I) { dynamictext t (Content: 'q {1}', ContentParams: ({1} = $I)) }"), "MDL-PAGE22:"},
		{"button passing $currentObject of another entity", p13Page(item, "dataview dv (DataSource: $I) { actionbutton b (Caption: 'Go', Action: SHOW PAGE P13.PO (O = $currentObject)) }"), "MDL119:"},
		{"button passing $currentObject of a generalization", p13Page(item, "dataview dv (DataSource: $I) { actionbutton b (Caption: 'Go', Action: SHOW PAGE P13.PS (J = $currentObject)) }"), "MDL119:"},
		{"button passing a page parameter of another entity", p13Page(item, "actionbutton b (Caption: 'Go', Action: SHOW PAGE P13.PO (O = $I))"), "MDL119:"},
		{"data view on a String parameter", p13Page(", Params: ( $S: String )", "dataview dv (DataSource: $S) { dynamictext t (Content: 'x') }"), "MDL-PAGE22:"},
		{"list view on a String parameter", p13Page(", Params: ( $S: String )", "listview lv (DataSource: $S) { dynamictext t (Content: 'x') }"), "MDL-PAGE22:"},
		{"data view on no parameter", p13Page(item, "dataview dv (DataSource: $Nope) { dynamictext t (Content: 'x') }"), "MDL-PAGE22:"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"URL naming the parameter", p13Page(", Url: 'items/{I}'"+item, "dynamictext t (Content: 'x')")},
		{"URL naming a parameter's attribute", p13Page(", Url: 'items/{I/Name}'"+item, "dynamictext t (Content: 'x')")},
		{"URL naming a parameter's Id", p13Page(", Url: 'items/{I/Id}'"+item, "dynamictext t (Content: 'x')")},
		{"URL naming a String parameter", p13Page(", Url: 'items/{S}', Params: ( $S: String )", "dynamictext t (Content: 'x')")},
		{"URL with no segment", p13Page(", Url: 'items'", "dynamictext t (Content: 'x')")},
		{"dynamic-text parameter that is an attribute", p13Page(item, "dataview dv (DataSource: $I) { dynamictext t (Content: 'q {1}', ContentParams: ({1} = Name)) }")},
		{"dynamic-text parameter that is $currentObject's attribute", p13Page(item, "dataview dv (DataSource: $I) { dynamictext t (Content: 'q {1}', ContentParams: ({1} = $currentObject/Name)) }")},
		{"dynamic-text parameter that is a page parameter's attribute", p13Page(item, "dynamictext t (Content: 'q {1}', ContentParams: ({1} = $I/Name))")},
		{"button passing $currentObject of the page's entity", p13Page(item, "dataview dv (DataSource: $I) { actionbutton b (Caption: 'Go', Action: SHOW PAGE P13.PI (J = $currentObject)) }")},
		{"button passing $currentObject of a specialization", p13Page(", Params: ( $S: P13.Sub )", "dataview dv (DataSource: $S) { actionbutton b (Caption: 'Go', Action: SHOW PAGE P13.PI (J = $currentObject)) }")},
		{"data view on an object parameter", p13Page(item, "dataview dv (DataSource: $I) { dynamictext t (Content: 'x') }")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, bad := range []string{"MDL-PAGE21:", "MDL-PAGE22:", "MDL119:"} {
				if strings.Contains(got, bad) {
					t.Errorf("check must accept this, reported:\n%s", got)
				}
			}
		})
	}
}
