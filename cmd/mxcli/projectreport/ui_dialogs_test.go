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
		f.exec(`INSERT INTO pages_data (Id, Name, QualifiedName, ModuleName, URL, LayoutRef, ParameterCount) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			f.id(), shortName(qn), qn, moduleOf(qn), url, layout, params)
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
    }
  }
}`)
	src("Obs.Second", "PAGE", `create or replace page Obs.Second (Layout: Obs.Main) {
  actionbutton btnNew2 (Caption: 'Nieuw', Action: create object Obs.Waarneming then show page Obs.Waarneming_New)
}`)
	f.ref("Obs.Main", "LAYOUT", "Obs.SNIP_Footer", "SNIPPET", "snippet_call")
	f.ref("Obs.SNIP_Footer", "SNIPPET", "Obs.SNIP_Links", "SNIPPET", "snippet_call")
	src("Obs.SNIP_Links", "SNIPPET", `create or replace snippet Obs.SNIP_Links {
  linkbutton lnkNotice (Caption: 'Notice', Action: show page Obs.Notice)
}`)
	return f
}

func TestUIDialogPlan(t *testing.T) {
	f := dialogsFixture(t)
	plan, err := UIPagePlan(f.cat)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UIDialogPlan(f.cat, plan)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, p := range plan {
		for _, d := range got[p.Name] {
			lines = append(lines, fmt.Sprintf("%s: %s -> %s", p.Name, d.Widget, d.Page))
		}
	}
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
