// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#3316: a data view inside a list view could not take the row as its
// object. `dataview dv (DataSource: $currentObject)` failed at exec with
// "parameter not found: $currentObject", nothing written, because a parameter
// source looked only at the page's parameters.
//
// The stored form is Studio Pro's context source with no variable: the
// enclosing container's entity in a DirectEntityRef and a null SourceVariable.
// It is the zero-step case of the context source over an association, which
// Studio Pro stores the same way with the steps in an IndirectEntityRef — the
// nested dataView1 of Administration.Account_New (testdata/expr-checker) is
// one. MxBuild 11.18.0 reports 0 errors for a list view of Thing holding such a
// data view.

func TestBuildDataView_CurrentObjectInsideAListView(t *testing.T) {
	build := func(t *testing.T, src string) (*pages.ListView, error) {
		t.Helper()
		prog, errs := visitor.Build(src)
		if len(errs) > 0 {
			t.Fatalf("parse: %v", errs)
		}
		page := prog.Statements[0].(*ast.CreatePageStmtV3)
		pb := &pageBuilder{widgetScope: map[string]model.ID{}, paramScope: map[string]model.ID{}, paramEntityNames: map[string]string{}}
		pb.entityContext = "Mod.Thing" // as the list view sets it for its rows
		lv := page.Widgets[0]
		dv, err := pb.buildWidgetV3(lv.Children[0])
		if err != nil {
			return nil, err
		}
		return &pages.ListView{Widgets: []pages.Widget{dv}}, nil
	}
	lv, err := build(t, "create page Mod.P (Title: 'T') {\n  listview lv (DataSource: database Mod.Thing) {\n    dataview dv (DataSource: $currentObject) {\n    }\n  }\n}")
	if err != nil {
		t.Fatalf("a data view on the row: %v", err)
	}
	dv := lv.Widgets[0].(*pages.DataView)
	src, ok := dv.DataSource.(*pages.DataViewSource)
	if !ok {
		t.Fatalf("source %T, want a context source", dv.DataSource)
	}
	if src.EntityName != "Mod.Thing" || src.ParameterName != "" {
		t.Errorf("source entity %q parameter %q, want Mod.Thing and no parameter", src.EntityName, src.ParameterName)
	}
}

// Control: outside any data container there is no object to take, and the
// parameter source still refuses it.
func TestBuildDataView_CurrentObjectAtPageLevelIsRefused(t *testing.T) {
	prog, errs := visitor.Build("create page Mod.P (Title: 'T') {\n  dataview dv (DataSource: $currentObject) {\n  }\n}")
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	page := prog.Statements[0].(*ast.CreatePageStmtV3)
	pb := &pageBuilder{widgetScope: map[string]model.ID{}, paramScope: map[string]model.ID{}, paramEntityNames: map[string]string{}}
	if _, err := pb.buildWidgetV3(page.Widgets[0]); err == nil || !strings.Contains(err.Error(), "currentObject") {
		t.Errorf("got %v, want the parameter refusal", err)
	}
}

func TestDescribeDataView_EnclosingObjectSource(t *testing.T) {
	dv := func(ds map[string]any) map[string]any {
		return map[string]any{"$Type": "Forms$DataView", "Name": "dv", "DataSource": ds}
	}
	out := describeStoredDataView(t, dv(map[string]any{
		"$Type":          "Forms$DataViewSource",
		"EntityRef":      map[string]any{"$Type": "DomainModels$DirectEntityRef", "Entity": "Mod.Thing"},
		"SourceVariable": nil,
	}))
	if !strings.Contains(out, "DataSource: $currentObject") {
		t.Errorf("describe must print the enclosing object's source, got:\n%s", out)
	}
	// Control: an unbound data view (a page template's) has no entity, and
	// no source.
	out = describeStoredDataView(t, dv(map[string]any{
		"$Type": "Forms$DataViewSource", "EntityRef": nil, "SourceVariable": nil,
	}))
	if strings.Contains(out, "DataSource") {
		t.Errorf("an unbound data view was given a source:\n%s", out)
	}
	// Control: a page parameter source is still that parameter.
	out = describeStoredDataView(t, dv(map[string]any{
		"$Type":          "Forms$DataViewSource",
		"EntityRef":      map[string]any{"$Type": "DomainModels$DirectEntityRef", "Entity": "Mod.Thing"},
		"SourceVariable": map[string]any{"$Type": "Forms$PageVariable", "PageParameter": "Thing"},
	}))
	if !strings.Contains(out, "DataSource: $Thing") {
		t.Errorf("a page parameter source, got:\n%s", out)
	}
}

func TestCheck_CurrentObjectDataViewSource(t *testing.T) {
	const head = "mdl 1;\ncreate module P16;\ncreate persistent entity P16.Thing ( Active: Boolean );\n"
	page := func(body string) string {
		return head + "create page P16.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default ) { " + body + " };\n"
	}
	for name, body := range map[string]string{
		"in a list view":     "listview lv (DataSource: database P16.Thing) { dataview dv (DataSource: $currentObject) { checkbox cb (Label: 'A', Attribute: Active) } }",
		"in a data view":     "listview lv (DataSource: database P16.Thing) { dataview outer (DataSource: $currentObject) { dataview dv (DataSource: $currentObject) { checkbox cb (Label: 'A', Attribute: Active) } } }",
		"deeper in a layout": "listview lv (DataSource: database P16.Thing) { container c { dataview dv (DataSource: $currentObject) { checkbox cb (Label: 'A', Attribute: Active) } } }",
	} {
		t.Run(name, func(t *testing.T) {
			if got := dmCheck(t, page(body)); strings.Contains(got, "MDL-PAGE22:") {
				t.Errorf("check must accept this, reported:\n%s", got)
			}
		})
	}
	// Controls: at page level there is no enclosing object, and a list view
	// takes no object.
	for name, body := range map[string]string{
		"a data view at page level":      "dataview dv (DataSource: $currentObject) { checkbox cb (Label: 'A', Attribute: Active) }",
		"a list view inside a list view": "listview lv (DataSource: database P16.Thing) { listview inner (DataSource: $currentObject) { checkbox cb (Label: 'A', Attribute: Active) } }",
	} {
		t.Run("control "+name, func(t *testing.T) {
			if got := dmCheck(t, page(body)); !strings.Contains(got, "MDL-PAGE22:") {
				t.Errorf("check must report MDL-PAGE22, reported:\n%s", got)
			}
		})
	}
}

func TestExec_CurrentObjectDataViewRoundTrip(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	src := `mdl 1;
create persistent entity MyFirstModule.Thing3316 ( Active: Boolean );
create page MyFirstModule.Things3316 ( Title: 'Things', Layout: Atlas_Core.Atlas_Default ) {
  listview lv (DataSource: database MyFirstModule.Thing3316) {
    dataview dv (DataSource: $currentObject) {
      checkbox cb (Label: 'Active', Attribute: Active)
    }
  }
};`
	if err := agreeExec(t, exec, src); err != nil {
		t.Fatalf("exec: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := agreeExec(t, exec, "describe page MyFirstModule.Things3316;"); err != nil {
		t.Fatal(err)
	}
	described := out.String()
	if !strings.Contains(described, "dataview dv (DataSource: $currentObject") {
		t.Fatalf("describe lost the source:\n%s", described)
	}
	out.Reset()
	if err := agreeExec(t, exec, described); err != nil {
		t.Fatalf("re-executing describe: %v", err)
	}
	if !strings.Contains(out.String(), "Unchanged page") {
		t.Errorf("re-executing describe wrote the page:\n%s", out.String())
	}
}

// check --references walks the page's data contexts separately, and refused
// the same data view ("no such parameter is declared in Params").
func TestPageContext_CurrentObjectDataViewSource(t *testing.T) {
	walk := func(t *testing.T, body string) string {
		t.Helper()
		prog, errs := visitor.Build("create page Mod.P (Title: 'T') {\n" + body + "\n}")
		if len(errs) > 0 {
			t.Fatalf("parse: %v", errs)
		}
		page := prog.Statements[0].(*ast.CreatePageStmtV3)
		var got []string
		walkWidgetsWithContext(page.Widgets, map[string]bool{}, map[string]bool{}, false, nil, nil, &got)
		return strings.Join(got, "\n")
	}
	if got := walk(t, "listview lv (DataSource: database Mod.Thing) { dataview dv (DataSource: $currentObject) { checkbox cb (Label: 'A', Attribute: Active) } }"); got != "" {
		t.Errorf("a data view on the row was refused: %s", got)
	}
	// Control: at page level there is no enclosing object.
	if got := walk(t, "dataview dv (DataSource: $currentObject) { checkbox cb (Label: 'A', Attribute: Active) }"); !strings.Contains(got, "currentObject") {
		t.Errorf("a page-level data view on $currentObject was accepted")
	}
}
