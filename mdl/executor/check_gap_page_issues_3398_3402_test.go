// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3398, #3400, #3401, #3402: page slots check passed and the build
// refused. Every case below, reported and control, was measured on MxBuild
// 11.18.0, one project per case.

const pgiHead = `mdl 1;
create module PGI;
create enumeration PGI.St ( Open 'Open', Done 'Done' );
create persistent entity PGI.Cust ( Name: String(100) );
create persistent entity PGI.Ord ( Nr: Integer, Paid: Boolean default false, Status: Enumeration(PGI.St), Note: String(200) );
create persistent entity PGI.Line ( Qty: Integer, Txt: String(50) );
create persistent entity PGI.Tag ( Lbl: String(50) );
create association PGI.Ord_Cust from PGI.Ord to PGI.Cust;
create association PGI.Line_Ord from PGI.Line to PGI.Ord;
create association PGI.Ord_Tag from PGI.Ord to PGI.Tag type ReferenceSet;
create association PGI.Ord_CustB from PGI.Ord to PGI.Cust owner Both;
create snippet PGI.Snip ( params: ( $Ord: PGI.Ord ) ) { dynamictext t (content: 'x') };
create microflow PGI.One ($Ord: PGI.Ord) begin log info 'x'; end;
create nanoflow PGI.NOne ($Ord: PGI.Ord) begin log info 'x'; end;
`

// pgiPage is a page taking $Ord (params true) or nothing.
func pgiPage(params bool, body string) string {
	p := ""
	if params {
		p = ", params: ( $Ord: PGI.Ord )"
	}
	return pgiHead + "create page PGI.P ( title: 'p', layout: Atlas_Core.Atlas_Default" + p + " ) { " + body + " };\n"
}

func pgiSnippet(body string) string {
	return pgiHead + "create snippet PGI.S2 ( params: ( $Ord: PGI.Ord ) ) { " + body + " };\n"
}

func pgiDV(inner string) string { return "dataview dv (datasource: $Ord) { " + inner + " }" }

func pgiDyn(expr string) string {
	return pgiDV("container c (dynamicclasses: " + expr + ") { dynamictext t (content: 'x') }")
}

func TestPageIssues3398To3402(t *testing.T) {
	reported := []struct{ name, src, want string }{
		// #3398: CE0117 each.
		{"dynamic classes an Integer", pgiPage(true, pgiDyn("$currentObject/Nr")), "the class list is an Integer"},
		{"dynamic classes a Boolean", pgiPage(true, pgiDyn("$currentObject/Paid")), "the class list is a Boolean"},
		{"dynamic classes in a snippet an Integer", pgiSnippet(pgiDyn("$currentObject/Nr")), "the class list is an Integer"},
		{"dynamic classes an undefined variable", pgiPage(true, pgiDyn("$Nope")), "reads $Nope in its dynamic classes"},
		{"dynamic classes an enumeration compared with text", pgiPage(true, pgiDyn("if $currentObject/Status = 'Open' then 'a' else ''")),
			"compared to the quoted string 'Open'"},
		{"visible an undefined variable", pgiPage(true, pgiDV("container c (visible: $Nope) { dynamictext t (content: 'x') }")),
			"reads $Nope in its visible condition"},
		// #3400: CE1571 for a snippet call, CE0117 for a flow call.
		{"top-level snippet call passing $currentObject", pgiPage(true, "snippetcall sc (snippet: PGI.Snip, params: (Ord = $currentObject))"),
			"snippet call `sc` passes $currentObject to parameter Ord"},
		{"top-level snippet call in a snippet", pgiSnippet("snippetcall sc (snippet: PGI.Snip, params: (Ord = $currentObject))"),
			"snippet call `sc` passes $currentObject to parameter Ord"},
		{"top-level microflow button passing $currentObject", pgiPage(false, "actionbutton b (caption: 'x', action: call microflow PGI.One(Ord = $currentObject))"),
			"passes $currentObject to parameter Ord of its microflow call"},
		{"top-level nanoflow button passing $currentObject", pgiPage(false, "actionbutton b (caption: 'x', action: call nanoflow PGI.NOne(Ord = $currentObject))"),
			"passes $currentObject to parameter Ord of its nanoflow call"},
		// #3401: CE0161 each.
		{"list view where an undefined variable", pgiPage(false, "listview lv (datasource: database PGI.Ord where [Nr = $Nope]) { dynamictext t (content: 'x') }"),
			"reads $Nope in its data source XPath"},
		{"data grid where an undefined variable", pgiPage(false, "datagrid dg (datasource: database PGI.Ord where [Nr = $Nope]) { column (attribute: Nr) }"),
			"reads $Nope in its data source XPath"},
		{"gallery where an undefined variable", pgiPage(false, "gallery g (datasource: database PGI.Ord where [Nr = $Nope]) { dynamictext t (content: 'x') }"),
			"reads $Nope in its data source XPath"},
		{"snippet list view where an undefined variable", pgiSnippet("listview lv (datasource: database PGI.Ord where [Nr = $Nope]) { dynamictext t (content: 'x') }"),
			"reads $Nope in its data source XPath"},
		// #3402: CE8812 for a data view, CE1365 for a parameter.
		{"data view over the many side", pgiPage(true, pgiDV("dataview d2 (datasource: $currentObject/PGI.Line_Ord) { textbox x (label: 'a', attribute: Txt) }")),
			"a data view needs one object"},
		{"data view over a reference set", pgiPage(true, pgiDV("dataview d2 (datasource: $currentObject/PGI.Ord_Tag) { textbox x (label: 'a', attribute: Lbl) }")),
			"a data view needs one object"},
		{"text parameter over the many side", pgiPage(true, pgiDV("dynamictext t (content: '{1}', contentparams: ({1} = PGI.Line_Ord/PGI.Line/Txt))")),
			"a parameter shows one value"},
		{"text parameter over a reference set", pgiPage(true, pgiDV("dynamictext t (content: '{1}', contentparams: ({1} = PGI.Ord_Tag/PGI.Tag/Lbl))")),
			"a parameter shows one value"},
		{"text parameter over the many side in a list view row", pgiPage(true, pgiDV("listview lv (datasource: database PGI.Ord) { dynamictext t (content: '{1}', contentparams: ({1} = PGI.Line_Ord/PGI.Line/Txt)) }")),
			"a parameter shows one value"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"dynamic classes a String attribute", pgiPage(true, pgiDyn("$currentObject/Note"))},
		{"dynamic classes an enumeration compared with its value", pgiPage(true, pgiDyn("if $currentObject/Status = PGI.St.Open then 'a' else ''"))},
		{"dynamic classes a page parameter", pgiPage(true, "container c (dynamicclasses: $Ord/Note) { dynamictext t (content: 'x') }")},
		{"dynamic classes a snippet parameter", pgiSnippet("container c (dynamicclasses: $Ord/Note) { dynamictext t (content: 'x') }")},
		{"dynamic classes a container two levels up", pgiPage(true, pgiDV("dataview d2 (datasource: $Ord) { container c (dynamicclasses: $dv/Note) { dynamictext t (content: 'x') } }"))},
		{"snippet call with the parameter, button in a data view", pgiPage(true, "snippetcall sc (snippet: PGI.Snip, params: (Ord = $Ord)) "+
			pgiDV("actionbutton b (caption: 'x', action: call microflow PGI.One(Ord = $currentObject))"))},
		{"a gallery's own on-click passing $currentObject", pgiPage(false, "gallery g (datasource: database from PGI.Ord, selection: None, "+
			"onClick: call nanoflow PGI.NOne(Ord = $currentObject)) { dynamictext t (content: 'x') }")},
		{"snippet call with $currentObject in a data view", pgiPage(true, pgiDV("snippetcall sc (snippet: PGI.Snip, params: (Ord = $currentObject))"))},
		{"where a page parameter", pgiPage(true, "listview lv (datasource: database PGI.Line where [PGI.Line_Ord = $Ord]) { dynamictext t (content: 'x') }")},
		{"where a snippet parameter", pgiSnippet("listview lv (datasource: database PGI.Line where [PGI.Line_Ord = $Ord]) { dynamictext t (content: 'x') }")},
		{"where a parameter's attribute", pgiPage(true, "listview lv (datasource: database PGI.Ord where [Nr = $Ord/Nr]) { dynamictext t (content: 'x') }")},
		{"where a container two levels up", pgiPage(true, pgiDV("dataview d2 (datasource: $Ord) { listview lv (datasource: database PGI.Line where [PGI.Line_Ord = $dv]) { dynamictext t (content: 'x') } }"))},
		{"where $currentObject in a nested list", pgiPage(true, pgiDV("listview lv (datasource: database PGI.Line where [PGI.Line_Ord = $currentObject]) { dynamictext t (content: 'x') }"))},
		{"the single side in a data view and a text, the many side in a list view", pgiPage(true, pgiDV(
			"dataview d2 (datasource: $currentObject/PGI.Ord_Cust) { textbox x (label: 'a', attribute: Name) } "+
				"listview lv (datasource: $currentObject/PGI.Line_Ord) { dynamictext t (content: 'x') } "+
				"dynamictext t2 (content: '{1}', contentparams: ({1} = PGI.Ord_Cust/PGI.Cust/Name))"))},
		{"owner Both from its TO end in a data view", pgiHead + "create page PGI.P ( title: 'p', layout: Atlas_Core.Atlas_Default, params: ( $C: PGI.Cust ) ) { " +
			"dataview dv (datasource: $C) { dataview d2 (datasource: $currentObject/PGI.Ord_CustB) { textbox x (label: 'a', attribute: Note) } } };\n"},
		{"text parameter from the FROM end", pgiHead + "create page PGI.P ( title: 'p', layout: Atlas_Core.Atlas_Default, params: ( $L: PGI.Line ) ) { " +
			"dataview dv (datasource: $L) { dynamictext t (content: '{1}', contentparams: ({1} = PGI.Line_Ord/PGI.Ord/Note)) } };\n"},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
