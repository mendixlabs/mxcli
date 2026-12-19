// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// Check-gap sweep 3, the page batch (f51 f52 f53 f54 f56 f57): each passed
// check -p and exec, and MxBuild 11.16.1 rejected the project. Every case below
// was measured there, one project per case.
const pagesHead = `mdl 1;
create module PG;
create enumeration PG.Color (Red 'Red', Blue 'Blue');
create persistent entity PG.Item (Name: String(100), Qty: Integer, Price: Decimal, B: Boolean, C: enumeration(PG.Color));
create microflow PG.DSObj () returns PG.Item as $R begin $R = create PG.Item (); return $R; end;
create microflow PG.DSList () returns List of PG.Item as $R begin retrieve $R from PG.Item; return $R; end;
create microflow PG.DSStr () returns String as $R begin return 'x'; end;
create microflow PG.DSVoid () begin log info node 'x' 'y'; end;
create microflow PG.ActInt ($N: Integer) begin log info node 'x' 'y'; end;
create microflow PG.ActDec ($D: Decimal) begin log info node 'x' 'y'; end;
create microflow PG.ActStr ($S: String) begin log info node 'x' $S; end;
`

func pagesCheck(t *testing.T, src string) string {
	t.Helper()
	exec, _, dir := openPedAppCopy(t)
	return strings.Join(agreeCheck(t, exec, dir, src), "\n")
}

func pagePage(params, body string) string {
	return "create page PG.P ( title: 'p', layout: Atlas_Core.Atlas_Default" + params + " ) { " + body + " };\n"
}

const itemParam = ", params: ( $I: PG.Item )"

func itemDataview(inner string) string {
	return pagePage(itemParam, "dataview dv (datasource: $I) { "+inner+" }")
}

func TestCheckGapPages_Reported(t *testing.T) {
	cases := []struct{ name, page, want string }{
		// f51: a visible / editable expression that is not a Boolean — CE0117.
		{"visible string", itemDataview("textbox t (attribute: Name, visible: $currentObject/Name)"), "is String, not a Boolean"},
		{"visible enumeration", itemDataview("textbox t (attribute: Name, visible: $currentObject/C)"), "is Enumeration, not a Boolean"},
		{"visible integer", itemDataview("textbox t (attribute: Name, visible: $currentObject/Qty)"), "is Integer, not a Boolean"},
		{"editable integer", itemDataview("textbox t (attribute: Name, editable: [$currentObject/Qty])"), "is Integer, not a Boolean"},
		{"editable integer canonical", itemDataview("textbox t (attribute: Name, editable: $currentObject/Qty)"), "is Integer, not a Boolean"},
		// f52: a list widget whose data source does not return a list — CE0551.
		{"listview object", pagePage("", "listview lv (datasource: microflow PG.DSObj) { dynamictext t (content: 'x') }"), "returns PG.Item, not a list"},
		{"listview nothing", pagePage("", "listview lv (datasource: microflow PG.DSVoid) { dynamictext t (content: 'x') }"), "returns nothing, not a list"},
		// f53: a data view whose data source does not return an object — CE0552.
		{"dataview list", pagePage("", "dataview dv (datasource: microflow PG.DSList) { dynamictext t (content: 'x') }"), "returns a list, not an object"},
		{"dataview string", pagePage("", "dataview dv (datasource: microflow PG.DSStr) { dynamictext t (content: 'x') }"), "returns String, not an object"},
		{"dataview nothing", pagePage("", "dataview dv (datasource: microflow PG.DSVoid) { dynamictext t (content: 'x') }"), "returns nothing, not an object"},
		// f54: a button argument of the wrong type — CE0117.
		{"button decimal to integer", itemDataview("actionbutton b (caption: 'Go', action: call microflow PG.ActInt(N = $currentObject/Price))"),
			"passes a Decimal to $N, an Integer"},
		{"button integer to string", itemDataview("actionbutton b (caption: 'Go', action: call microflow PG.ActStr(S = $currentObject/Qty))"),
			"passes an Integer to $S, a String"},
		{"button string literal to integer", itemDataview("actionbutton b (caption: 'Go', action: call microflow PG.ActInt(N = 'abc'))"),
			"passes a String to $N, an Integer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := pagesCheck(t, pagesHead+c.page)
			if !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
}

func TestCheckGapPages_ControlsAccepted(t *testing.T) {
	pages := []string{
		itemDataview("textbox t (attribute: Name, visible: $currentObject/B)"),
		itemDataview("textbox t (attribute: Name, visible: $currentObject/Qty > 1)"),
		pagePage("", "listview lv (datasource: microflow PG.DSList) { dynamictext t (content: 'x') }"),
		pagePage("", "dataview dv (datasource: microflow PG.DSObj) { textbox t (attribute: Name) }"),
		itemDataview("actionbutton b (caption: 'Go', action: call microflow PG.ActInt(N = $currentObject/Qty))"),
		itemDataview("actionbutton b (caption: 'Go', action: call microflow PG.ActDec(D = $currentObject/Qty))"),
	}
	for _, p := range pages {
		t.Run(p, func(t *testing.T) {
			if got := pagesCheck(t, pagesHead+p); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}

func pageProgramViolations(t *testing.T, src, rule string) []string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	var out []string
	for _, v := range ValidateProgram(prog, "") {
		if v.RuleID == rule {
			out = append(out, v.Message)
		}
	}
	return out
}

const urlBase = "mdl 1;\ncreate module PU;\n"

func urlPage(name, url string) string {
	return "create page PU." + name + " ( title: 't', layout: Atlas_Core.Atlas_Default, url: '" + url + "' ) { dynamictext t (content: 'x') };\n"
}

// f56: two pages with one URL (CE5600 "The URL 'same' of page 'A' is
// conflicting with …"), and a URL starting with a slash (CE0899 "The URL not
// must start with a slash."). Matching is case-sensitive: 'same' and 'Same'
// build clean.
func TestPageURL_Reported(t *testing.T) {
	if got := pageProgramViolations(t, urlBase+urlPage("A", "same")+urlPage("B", "same"), "MDL122"); len(got) != 1 ||
		!strings.Contains(got[0], "CE5600") {
		t.Errorf("duplicate URL: want one MDL122 naming CE5600, got %q", got)
	}
	if got := pageProgramViolations(t, urlBase+urlPage("A", "/same"), "MDL122"); len(got) != 1 || !strings.Contains(got[0], "CE0899") {
		t.Errorf("leading slash: want one MDL122 naming CE0899, got %q", got)
	}
}

func TestPageURL_ControlsAccepted(t *testing.T) {
	for _, src := range []string{
		// One page defined twice keeps its own URL (12-styling-examples.mdl).
		urlBase + urlPage("A", "same") + strings.Replace(urlPage("A", "same"), "create page", "create or modify page", 1),
		urlBase + urlPage("A", "same") + urlPage("B", "Same"),
		urlBase + urlPage("A", "one") + urlPage("B", "two"),
	} {
		if got := pageProgramViolations(t, src, "MDL122"); len(got) != 0 {
			t.Errorf("control reported %q", got)
		}
	}
}

const homeBase = `mdl 1;
create module PH;
create persistent entity PH.Item (N: String(10));
create page PH.WithParam ( title: 'h', layout: Atlas_Core.Atlas_Default, params: ( $I: PH.Item ) ) { dynamictext t (content: 'x') };
create page PH.Plain ( title: 'h', layout: Atlas_Core.Atlas_Default ) { dynamictext t (content: 'x') };
`

// f57: a home page that takes a parameter — CE0529 "The selected page 'H'
// contains a required parameter and can not be used as home page." — for the
// default home page and a role's. A login page with a parameter builds clean.
func TestHomePageParameter_Reported(t *testing.T) {
	for _, nav := range []string{
		"create or modify navigation Responsive home page PH.WithParam;",
		"create or modify navigation Responsive home page PH.Plain home page PH.WithParam for Administrator;",
	} {
		got := pageProgramViolations(t, homeBase+nav+"\n", "MDL123")
		if len(got) != 1 || !strings.Contains(got[0], "CE0529") {
			t.Errorf("%s: want one MDL123 naming CE0529, got %q", nav, got)
		}
	}
}

func TestHomePageParameter_ControlsAccepted(t *testing.T) {
	for _, nav := range []string{
		"create or modify navigation Responsive home page PH.Plain;",
		"create or modify navigation Responsive home page PH.Plain login page PH.WithParam;",
	} {
		if got := pageProgramViolations(t, homeBase+nav+"\n", "MDL123"); len(got) != 0 {
			t.Errorf("%s: control reported %q", nav, got)
		}
	}
}

// ako/mxcli#3194 (upstream mendixlabs/mxcli#2223): CE0529 is about a REQUIRED
// parameter. A page whose only parameter is `optional` (#1640) builds clean as
// the home page; one with an optional and a required one is still refused, and
// names only the required one.
func TestHomePageParameter_OptionalAccepted(t *testing.T) {
	base := homeBase +
		"create page PH.OptOnly ( title: 'h', layout: Atlas_Core.Atlas_Default, params: ( $I: PH.Item optional ) ) { dynamictext t (content: 'x') };\n" +
		"create page PH.Mixed ( title: 'h', layout: Atlas_Core.Atlas_Default, params: ( $Opt: PH.Item optional, $Req: PH.Item ) ) { dynamictext t (content: 'x') };\n"
	for _, nav := range []string{
		"create or modify navigation Responsive home page PH.OptOnly;",
		"create or modify navigation Responsive home page PH.Plain home page PH.OptOnly for Administrator;",
	} {
		if got := pageProgramViolations(t, base+nav+"\n", "MDL123"); len(got) != 0 {
			t.Errorf("%s: optional-only home page reported %q", nav, got)
		}
	}
	got := pageProgramViolations(t, base+"create or modify navigation Responsive home page PH.Mixed;\n", "MDL123")
	if len(got) != 1 || !strings.Contains(got[0], "$Req") || strings.Contains(got[0], "$Opt") {
		t.Errorf("mixed: want one MDL123 naming $Req only, got %q", got)
	}
}

// The same for a home page that lives in the project: its parameters'
// IsRequired decides, not their count.
func TestHomePageParameter_ProjectOptionalAccepted(t *testing.T) {
	mod := &model.Module{Name: "PH"}
	mod.ID = "mod1"
	opt := &pages.Page{Name: "StoredOpt", Parameters: []*pages.PageParameter{{Name: "I", EntityName: "PH.Item", IsRequired: false}}}
	opt.ContainerID = "mod1"
	req := &pages.Page{Name: "StoredReq", Parameters: []*pages.PageParameter{{Name: "I", EntityName: "PH.Item", IsRequired: true}}}
	req.ContainerID = "mod1"
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListPagesFunc:   func() ([]*pages.Page, error) { return []*pages.Page{opt, req}, nil },
	}
	run := func(page string) []linter.Violation {
		prog, errs := visitor.Build("mdl 1;\ncreate or modify navigation Responsive home page PH." + page + ";\n")
		if len(errs) > 0 {
			t.Fatalf("parse: %v", errs[0])
		}
		return ValidateHomePageParameters(prog, func() backend.FullBackend { return mb })
	}
	if got := run("StoredOpt"); len(got) != 0 {
		t.Errorf("stored optional-only home page reported %v", got)
	}
	if got := run("StoredReq"); len(got) != 1 || got[0].RuleID != "MDL123" {
		t.Errorf("stored required: want one MDL123, got %v", got)
	}
}
