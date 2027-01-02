// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3389: a button's show page that leaves out a required page
// parameter the data context around it does not supply passed check and failed
// the build with CE1571. Every case below, reported and control, was measured
// on MxBuild 11.18.0, one project per case.

const bspHead = `mdl 1;
create module BSP;
create persistent entity BSP.Ord ( Nr: Integer, Note: String(200) );
create persistent entity BSP.Cust ( Name: String(100) );
create page BSP.OrdPage ( title: 'o', layout: Atlas_Core.Atlas_Default, params: ( $Ord: BSP.Ord, $Tab: String ) ) { dynamictext t (content: 'x') };
create page BSP.OptPage ( title: 'o', layout: Atlas_Core.Atlas_Default, params: ( $Ord: BSP.Ord, $Tab: String optional ) ) { dynamictext t (content: 'x') };
create page BSP.ObjPage ( title: 'o', layout: Atlas_Core.Atlas_Default, params: ( $Ord: BSP.Ord ) ) { dynamictext t (content: 'x') };
`

func bspPage(params, body string) string {
	p := ""
	if params != "" {
		p = ", params: ( " + params + " )"
	}
	return bspHead + "create page BSP.P ( title: 'p', layout: Atlas_Core.Atlas_Default" + p + " ) { " + body + " };\n"
}

func bspButton(action string) string {
	return "actionbutton b (caption: 'x', action: show page " + action + ")"
}

func bspInDV(action string) string {
	return bspPage("$Ord: BSP.Ord", "dataview dv (datasource: $Ord) { "+bspButton(action)+" }")
}

func TestButtonShowPageArgs3389(t *testing.T) {
	reported := []struct{ name, src, want string }{
		// CE1571 each, for the parameter named.
		{"in a data view, the primitive left out", bspInDV("BSP.OrdPage(Ord = $currentObject)"), "no argument for parameter 'Tab'"},
		{"in a data view, no arguments", bspInDV("BSP.OrdPage"), "no argument for parameter 'Tab'"},
		{"in a list view row", bspPage("", "listview lv (datasource: database BSP.Ord) { "+bspButton("BSP.OrdPage(Ord = $currentObject)")+" }"),
			"no argument for parameter 'Tab'"},
		{"a snippet's top-level button", bspHead + "create snippet BSP.Sn { " + bspButton("BSP.OrdPage") + " };\n",
			"no argument for parameters 'Ord', 'Tab'"},
		{"a page's top-level button, the page taking the object", bspPage("$Ord: BSP.Ord", bspButton("BSP.ObjPage")), "no argument for parameter 'Ord'"},
		{"a top-level button on a page with no parameters", bspPage("", bspButton("BSP.ObjPage")), "no argument for parameter 'Ord'"},
		{"in a control bar", bspPage("", "datagrid dg (datasource: database BSP.Ord) { controlbar cb { "+bspButton("BSP.ObjPage")+" } column (attribute: Nr) }"),
			"no argument for parameter 'Ord'"},
		{"create object then show page, the primitive left out", bspPage("", "actionbutton b (caption: 'x', action: create object BSP.Ord then show page BSP.OrdPage)"),
			"no argument for parameter 'Tab'"},
		{"in a data view of another entity", bspPage("$C: BSP.Cust", "dataview dv (datasource: $C) { "+bspButton("BSP.ObjPage")+" }"),
			"no argument for parameter 'Ord'"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) || !strings.Contains(got, "CE1571") {
				t.Errorf("check -p must report %q (CE1571), reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"the primitive passed (#3388)", bspInDV("BSP.OrdPage(Ord = $currentObject, Tab = 'a')")},
		{"the primitive optional and left out", bspInDV("BSP.OptPage(Ord = $currentObject)")},
		{"an object-only page in a data view of its entity", bspInDV("BSP.ObjPage")},
		{"create object then show page", bspPage("", "actionbutton b (caption: 'x', action: create object BSP.Ord then show page BSP.ObjPage)")},
		{"create object then show page in a control bar", bspPage("", "datagrid dg (datasource: database BSP.Ord) { controlbar cb { "+
			"actionbutton b (caption: 'x', action: create object BSP.Ord then show page BSP.ObjPage) } column (attribute: Nr) }")},
		{"the page parameter passed by name", bspPage("$Ord: BSP.Ord", bspButton("BSP.ObjPage(Ord = $Ord)"))},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
