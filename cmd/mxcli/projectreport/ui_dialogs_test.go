// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"strings"
	"testing"
)

// dialogsFixture: Obs.Overview (URL) has a "new" button that creates an
// object and shows a pop-up, an edit button per row that shows another, a
// button that calls a microflow, and a show-page to a full page. Its layout
// has a footer snippet with a link to a notice pop-up. Obs.Second (URL) can
// open the same "new" pop-up: it is planned once, where it is first found.
func dialogsFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.module("Obs", "")
	layout := func(qn, typ string) {
		f.exec(`INSERT INTO layouts_data (Id, Name, QualifiedName, ModuleName, LayoutType) VALUES (?, ?, ?, ?, ?)`,
			f.id(), shortName(qn), qn, moduleOf(qn), typ)
	}
	page := func(qn, url, layout string, params int) {
		f.exec(`INSERT INTO pages_data (Id, Name, QualifiedName, ModuleName, URL, LayoutRef, ParameterCount, Title) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			f.id(), shortName(qn), qn, moduleOf(qn), url, layout, params, "Title of "+shortName(qn))
		f.ref(qn, "PAGE", layout, "LAYOUT", "layout")
	}
	src := func(qn, typ, text string) {
		f.exec(`INSERT INTO source (QualifiedName, ObjectType, SourceText, ModuleName, ElementId) VALUES (?, ?, ?, ?, ?)`,
			qn, typ, text, moduleOf(qn), f.id())
	}
	layout("Obs.Main", "Responsive")
	layout("Obs.Popup", "ModalPopup")
	layout("Obs.Pop2", "Popup")
	page("Obs.Overview", "overview", "Obs.Main", 0)
	page("Obs.Second", "second", "Obs.Main", 0)
	page("Obs.Detail", "", "Obs.Main", 1)
	page("Obs.Waarneming_New", "", "Obs.Popup", 1)
	page("Obs.Waarneming_Edit", "", "Obs.Pop2", 1)
	page("Obs.Notice", "", "Obs.Popup", 0)
	page("Obs.Audit_New", "", "Obs.Popup", 1)
	page("Obs.Unreached", "", "Obs.Popup", 1)
	page("Obs.Info", "", "Obs.Popup", 1)
	page("Obs.Cart", "", "Obs.Popup", 1)
	page("Obs.Branchy", "", "Obs.Popup", 1)
	// Flows: one shows a pop-up, one a pop-up the "new" button opens
	// already, one a full page, one either of two pages (which one is
	// logic), and a nanoflow that shows a pop-up.
	f.ref("Obs.ACT_Info", "MICROFLOW", "Obs.Info", "PAGE", "show_page")
	f.ref("Obs.ACT_New", "MICROFLOW", "Obs.Waarneming_New", "PAGE", "show_page")
	f.ref("Obs.ACT_Task_Open", "MICROFLOW", "Obs.Detail", "PAGE", "show_page")
	f.ref("Obs.ACT_Branch", "MICROFLOW", "Obs.Branchy", "PAGE", "show_page")
	f.ref("Obs.ACT_Branch", "MICROFLOW", "Obs.Detail", "PAGE", "show_page")
	f.ref("Obs.NF_Cart", "NANOFLOW", "Obs.Cart", "PAGE", "show_page")
	page("Obs.Results", "", "Obs.Popup", 1)
	f.ref("Obs.ACT_Search", "MICROFLOW", "Obs.Results", "PAGE", "show_page")
	f.exec(`INSERT INTO entities_data (Id, Name, QualifiedName, ModuleName, HasEventHandlers) VALUES (?, 'Waarneming', 'Obs.Waarneming', 'Obs', 0)`, f.id())
	f.exec(`INSERT INTO entities_data (Id, Name, QualifiedName, ModuleName, HasEventHandlers) VALUES (?, 'Audit', 'Obs.Audit', 'Obs', 1)`, f.id())
	src("Obs.Overview", "PAGE", `create or replace page Obs.Overview (Title: 'Waarnemingen', Layout: Obs.Main) {
  actionbutton btnNew (Caption: 'Nieuwe waarneming', Action: create object Obs.Waarneming then show page Obs.Waarneming_New, ButtonStyle: Primary)
  actionbutton btnAudit (Caption: 'Audit', Action: create object Obs.Audit then show page Obs.Audit_New)
  datagrid dg (DataSource: database Obs.Waarneming) {
    column colActions {
      actionbutton btnEdit (
        Caption: 'Openen',
        Action: show page Obs.Waarneming_Edit(Waarneming = $currentObject),
      )
      actionbutton btnDetail (Caption: 'Detail', Action: show page Obs.Detail(Waarneming = $currentObject))
      actionbutton btnTask (Caption: 'Taak', Action: call microflow Obs.ACT_Task_Open)
      container ctnInfo (Class: 'btn', Action: call microflow Obs.ACT_Info(Waarneming = $currentObject)) {
        dynamictext txtInfo (Content: 'info')
      }
      actionbutton btnBranch (Caption: 'Branch', Action: call microflow Obs.ACT_Branch)
    }
  }
}`)
	src("Obs.Second", "PAGE", `create or replace page Obs.Second (Layout: Obs.Main) {
  actionbutton btnNew2 (Caption: 'Nieuw', Action: create object Obs.Waarneming then show page Obs.Waarneming_New)
  actionbutton btnNewFlow (Caption: 'Nieuw', Action: call microflow Obs.ACT_New)
  textbox txtSearch (Attribute: Q, OnEnterKeyPress: call microflow Obs.ACT_Search)
}`)
	f.ref("Obs.Main", "LAYOUT", "Obs.SNIP_Footer", "SNIPPET", "snippet_call")
	f.ref("Obs.SNIP_Footer", "SNIPPET", "Obs.SNIP_Links", "SNIPPET", "snippet_call")
	src("Obs.SNIP_Links", "SNIPPET", `create or replace snippet Obs.SNIP_Links {
  linkbutton lnkNotice (Caption: 'Notice', Action: show page Obs.Notice)
  container ctnCart (Action: call nanoflow Obs.NF_Cart) {
    dynamictext txtCart (Content: 'cart')
  }
}`)
	// ako/mxcli#2965: openers that cannot be clicked. Obs.Admin has no URL;
	// its edit button shows Obs.Account_Edit, its new button calls a flow
	// showing Obs.Account_New. Obs.Notice, a pop-up, opens Obs.Nested.
	// Obs.Shared is opened from Obs.Admin, Obs.Detail and Obs.Notice. Two
	// buttons on Obs.Admin open Obs.Account_Edit; Obs.Nested has a button
	// that shows itself.
	page("Obs.Admin", "", "Obs.Main", 0)
	page("Obs.Account_Edit", "", "Obs.Popup", 1)
	page("Obs.Account_New", "", "Obs.Popup", 1)
	page("Obs.Nested", "", "Obs.Popup", 1)
	page("Obs.Shared", "", "Obs.Popup", 1)
	page("Obs.Banner", "banner", "Obs.Popup", 0) // a pop-up with a URL is loaded by it
	f.ref("Obs.ACT_NewAccount", "MICROFLOW", "Obs.Account_New", "PAGE", "show_page")
	src("Obs.Admin", "PAGE", `create or replace page Obs.Admin (Layout: Obs.Main) {
  actionbutton btnEditAcc (Caption: 'Edit', Action: show page Obs.Account_Edit)
  actionbutton btnEditAcc2 (Caption: 'Edit', Action: show page Obs.Account_Edit)
  actionbutton btnNewAcc (Caption: 'New', Action: call microflow Obs.ACT_NewAccount)
  actionbutton btnShared (Caption: 'Shared', Action: show page Obs.Shared)
  actionbutton btnBanner (Caption: 'Banner', Action: show page Obs.Banner)
}`)
	src("Obs.Detail", "PAGE", `create or replace page Obs.Detail (Layout: Obs.Main) {
  actionbutton btnShared2 (Caption: 'Shared', Action: show page Obs.Shared)
}`)
	src("Obs.Notice", "PAGE", `create or replace page Obs.Notice (Layout: Obs.Popup) {
  actionbutton btnNested (Caption: 'More', Action: show page Obs.Nested)
  actionbutton btnShared3 (Caption: 'Shared', Action: show page Obs.Shared)
}`)
	src("Obs.Nested", "PAGE", `create or replace page Obs.Nested (Layout: Obs.Popup) {
  actionbutton btnAgain (Caption: 'Again', Action: show page Obs.Nested)
}`)
	return f
}

// ako/mxcli#2965: a pop-up that is not planned but has openers says which,
// and what is missing; a pop-up nothing opens keeps its reason.
func TestUIDialogPlan_OpenerReasons(t *testing.T) {
	const param = "needs a page parameter, so it cannot be opened on its own"
	const noURL = "has no URL; it is reached only through navigation or another page"
	for _, flows := range []bool{false, true} {
		f := dialogsFixture(t)
		plan, err := UIPagePlan(f.cat)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := UIDialogPlan(f.cat, plan, flows); err != nil {
			t.Fatal(err)
		}
		reason := map[string]string{}
		for _, p := range plan {
			reason[p.Name] = p.Reason
		}
		want := map[string]string{
			// The same page is not named twice; a pop-up's own button is
			// not an opener.
			"Obs.Account_Edit": "a pop-up, opened by `btnEditAcc` on `Obs.Admin`: `Obs.Admin` is not measured: it " + noURL + "; and 1 more button",
			"Obs.Nested":       "a pop-up, opened only by `btnNested` on `Obs.Notice`: `Obs.Notice` is a pop-up too, and pop-ups are opened only from pages loaded by their URL",
			"Obs.Shared": "a pop-up, opened by `btnShared` on `Obs.Admin`: `Obs.Admin` is not measured: it " + noURL +
				"; and by `btnShared2` on `Obs.Detail`: `Obs.Detail` is not measured: it " + param + "; and 1 more button",
			// Nothing opens these, or only a flow showing two pages, or a key press.
			"Obs.Unreached": param, "Obs.Branchy": param, "Obs.Results": param,
			// Planned from a measured page, though unmeasured ones open them
			// too (the layout's snippet); loaded by its URL.
			"Obs.Notice": noURL, "Obs.Waarneming_New": param, "Obs.Banner": "",
		}
		if flows {
			want["Obs.Account_New"] = "a pop-up, opened only by `btnNewAcc` on `Obs.Admin` calling `Obs.ACT_NewAccount`: `Obs.Admin` is not measured: it " + noURL
		} else {
			want["Obs.Account_New"] = "a pop-up, opened only by `btnNewAcc` on `Obs.Admin` calling `Obs.ACT_NewAccount`: `Obs.Admin` is not measured: it " + noURL +
				", and the flow is clicked only with `--dialog-flows`"
			// On a measured page, the flag first; the snippet's page is named
			// (the layout's snippet is on four pages).
			want["Obs.Info"] = "a pop-up, opened only by `ctnInfo` on `Obs.Overview` calling `Obs.ACT_Info`: the flow is clicked only with `--dialog-flows`"
			want["Obs.Cart"] = "a pop-up, opened by `ctnCart` on `Obs.Overview` calling `Obs.NF_Cart`: the flow is clicked only with `--dialog-flows`" +
				"; and by `ctnCart` on `Obs.Second` calling `Obs.NF_Cart`: the flow is clicked only with `--dialog-flows`; and 2 more buttons"
		}
		for page, w := range want {
			if reason[page] != w {
				t.Errorf("flows=%v %s:\n got %q\nwant %q", flows, page, reason[page], w)
			}
		}
	}
}

func TestUIDialogPlan(t *testing.T) {
	f := dialogsFixture(t)
	plan, err := UIPagePlan(f.cat)
	if err != nil {
		t.Fatal(err)
	}
	lines := dialogPlanLines(t, f, plan, false)
	// Only pop-ups opened without logic: not the microflow button, not the
	// full page. A create runs, event handlers and all. A snippet
	// in the layout's snippet counts. Each pop-up once.
	want := []string{
		"Obs.Overview: btnNew -> Obs.Waarneming_New",
		"Obs.Overview: btnAudit -> Obs.Audit_New",
		"Obs.Overview: btnEdit -> Obs.Waarneming_Edit",
		"Obs.Overview: lnkNotice -> Obs.Notice",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("dialogs:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

func dialogPlanLines(t *testing.T, f *fixture, plan []UIPage, flows bool) []string {
	t.Helper()
	got, err := UIDialogPlan(f.cat, plan, flows)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, p := range plan {
		for _, d := range got[p.Name] {
			l := fmt.Sprintf("%s: %s -> %s", p.Name, d.Widget, d.Page)
			if d.Flow != "" {
				l += " via " + d.Flow + " titled " + d.Title
			}
			lines = append(lines, l)
		}
	}
	return lines
}

// ako/mxcli#2946: with flows, a button that calls a microflow or nanoflow
// showing exactly one page, a pop-up, opens it too — after every no-logic
// button, which keeps its pop-up. Not a flow that shows a full page or one
// of two pages, nor a flow called from a key press.
func TestUIDialogPlan_Flows(t *testing.T) {
	f := dialogsFixture(t)
	plan, err := UIPagePlan(f.cat)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Obs.Overview: btnNew -> Obs.Waarneming_New",
		"Obs.Overview: btnAudit -> Obs.Audit_New",
		"Obs.Overview: btnEdit -> Obs.Waarneming_Edit",
		"Obs.Overview: lnkNotice -> Obs.Notice",
		"Obs.Overview: ctnInfo -> Obs.Info via Obs.ACT_Info titled Title of Info",
		"Obs.Overview: ctnCart -> Obs.Cart via Obs.NF_Cart titled Title of Cart",
	}
	if got := dialogPlanLines(t, f, plan, true); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("dialogs:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
