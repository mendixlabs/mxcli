// SPDX-License-Identifier: Apache-2.0

// The classic layout table, Forms$Table (ako/mxcli#2622, #1004).
//
// Reported: `table comparison { row { cell { … } } }` was refused as
// MDL-WIDGET25 "`table` is not a widget in this project", and `describe`
// printed a stored table as a NOT re-executable comment, so describe → exec
// dropped it with everything in its cells.
package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// buildTableFromMDL runs the real parser and page builder over one widget.
func buildTableFromMDL(t *testing.T, widget string) (*pages.Table, error) {
	t.Helper()
	src := "create page Mod.P (Title: 'T') {\n  " + widget + "\n}"
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse %q: %v", widget, errs)
	}
	page := prog.Statements[0].(*ast.CreatePageStmtV3)
	pb := &pageBuilder{widgetScope: map[string]model.ID{}}
	built, err := pb.buildWidgetV3(page.Widgets[0])
	if err != nil {
		return nil, err
	}
	tbl, ok := built.(*pages.Table)
	if !ok {
		t.Fatalf("built %T, want *pages.Table", built)
	}
	return tbl, nil
}

type cellPos struct{ row, col, rows, cols int }

func tablePositions(tbl *pages.Table) []cellPos {
	var out []cellPos
	for _, c := range tbl.Cells {
		out = append(out, cellPos{c.Row, c.Column, c.RowSpan, c.ColSpan})
	}
	return out
}

// mxObjectTableMDL is the Studio Pro-authored MxModelReflection.MxObject
// table1 (the backend's reference fixture) as MDL: a cell spanning three rows,
// one spanning two, four rows of one full-width cell, and a role-only row.
const mxObjectTableMDL = `table table1 (ColumnWidths: [15, 35, 15, 35]) {
    row {
      cell (Header: true) { dynamictext a (Content: 'a') }
      cell { dynamictext b (Content: 'b') }
      cell (Header: true) { dynamictext c (Content: 'c') }
      cell (RowSpan: 3) { dynamictext d (Content: 'd') }
    }
    row {
      cell (Header: true) { }
      cell { }
      cell (Header: true, RowSpan: 2) { }
    }
    row {
      cell (Header: true) { }
      cell { }
    }
    row { cell (ColSpan: 4) { } }
    row { cell (ColSpan: 4) { } }
    row { cell (ColSpan: 4) { } }
    row (Visible: roles (MxModelReflection.ModelAdministrator)) { cell (ColSpan: 4) { } }
  }`

func TestTable_BuildsStudioProGrid(t *testing.T) {
	tbl, err := buildTableFromMDL(t, mxObjectTableMDL)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if tbl.TypeName != "Forms$Table" || tbl.Name != "table1" {
		t.Errorf("built %s %q", tbl.TypeName, tbl.Name)
	}
	if got := tbl.ColumnWidths; len(got) != 4 || got[0] != 15 || got[1] != 35 || got[2] != 15 || got[3] != 35 {
		t.Errorf("ColumnWidths = %v", got)
	}
	if len(tbl.Rows) != 7 {
		t.Fatalf("%d rows, want 7", len(tbl.Rows))
	}
	// Positions as Studio Pro stored them, in its row-major order: a slot a
	// row span above covers is skipped, as in an HTML table.
	want := []cellPos{
		{0, 0, 1, 1}, {0, 1, 1, 1}, {0, 2, 1, 1}, {0, 3, 3, 1},
		{1, 0, 1, 1}, {1, 1, 1, 1}, {1, 2, 2, 1},
		{2, 0, 1, 1}, {2, 1, 1, 1},
		{3, 0, 1, 4}, {4, 0, 1, 4}, {5, 0, 1, 4}, {6, 0, 1, 4},
	}
	got := tablePositions(tbl)
	if len(got) != len(want) {
		t.Fatalf("cells = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cell %d at %v, want %v", i, got[i], want[i])
		}
	}
	if !tbl.Cells[0].IsHeader || tbl.Cells[1].IsHeader || !tbl.Cells[6].IsHeader {
		t.Error("Header: true not carried to the right cells")
	}
	if len(tbl.Cells[0].Widgets) != 1 || tbl.Cells[0].Widgets[0].GetName() != "a" {
		t.Errorf("first cell's widgets = %v", tbl.Cells[0].Widgets)
	}
	cvs := tbl.Rows[6].ConditionalVisibility
	if cvs == nil || len(cvs.ModuleRoles) != 1 || cvs.ModuleRoles[0] != "MxModelReflection.ModelAdministrator" {
		t.Errorf("last row's visibility = %+v, want the module role", cvs)
	}
	if tbl.Rows[0].ConditionalVisibility != nil {
		t.Error("a plain row got a visibility condition")
	}
}

// Without ColumnWidths the column count comes from the rows and the weights
// share 100, as every Studio Pro table measured sums to 100.
func TestTable_DefaultColumnWidths(t *testing.T) {
	tbl, err := buildTableFromMDL(t, "table t { row { cell { } cell { } cell { } } }")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	sum := 0
	for _, w := range tbl.ColumnWidths {
		sum += w
	}
	if len(tbl.ColumnWidths) != 3 || sum != 100 {
		t.Errorf("ColumnWidths = %v, want three summing to 100", tbl.ColumnWidths)
	}
}

// A grid Studio Pro cannot store is refused, not written: every position must
// be covered by exactly one cell.
func TestTable_RefusesBrokenGrids(t *testing.T) {
	for name, mdl := range map[string]string{
		"short row":          "table t (ColumnWidths: [50, 50]) { row { cell { } cell { } } row { cell { } } }",
		"long row":           "table t (ColumnWidths: [50, 50]) { row { cell { } cell { } cell { } } }",
		"span past the end":  "table t (ColumnWidths: [50, 50]) { row { cell (ColSpan: 3) { } } }",
		"row span past last": "table t (ColumnWidths: [50, 50]) { row { cell (RowSpan: 2) { } cell { } } }",
		"not a row":          "table t { cell { } }",
		"not a cell":         "table t { row { dynamictext x (Content: 'x') } }",
		"no rows":            "table t { }",
		"bad width unit":     "table t (WidthUnit: Percent) { row { cell { } } }",
		"zero span":          "table t { row { cell (ColSpan: 0) { } } }",
	} {
		if _, err := buildTableFromMDL(t, mdl); err == nil {
			t.Errorf("%s: built without error: %s", name, mdl)
		}
	}
}

// describe prints a stored table as the MDL that builds it again.
func TestDescribeTable_RoundTrips(t *testing.T) {
	cell := func(row, col, rows, cols int64, header bool, widgets ...any) map[string]any {
		return map[string]any{
			"$Type": "Forms$DbTableCell", "TopRowIndex": row, "LeftColumnIndex": col,
			"Height": rows, "Width": cols, "IsHeader": header,
			"Appearance": map[string]any{"$Type": "Forms$Appearance", "Class": "", "Style": ""},
			"Widgets":    append([]any{int32(2)}, widgets...),
		}
	}
	row := func(cvs any) map[string]any {
		return map[string]any{"$Type": "Forms$TableRow",
			"Appearance":                    map[string]any{"$Type": "Forms$Appearance", "Class": "r"},
			"ConditionalVisibilitySettings": cvs}
	}
	col := func(v int64) map[string]any { return map[string]any{"$Type": "Forms$TableColumn", "Value": v} }
	text := func(name string) map[string]any {
		return map[string]any{"$Type": "Forms$DynamicText", "Name": name}
	}
	stored := map[string]any{
		"$Type": "Forms$Table", "Name": "table1", "WidthUnit": "Weight", "TabIndex": int64(0),
		"ColumnWidths": []any{int32(2), col(20), col(30), col(50)},
		"Rows": []any{int32(2), row(nil), row(nil), row(map[string]any{
			"$Type": "Forms$ConditionalVisibilitySettings", "Expression": "", "Attribute": "",
			"ModuleRoles": []any{int32(1), "Mod.Admin"}})},
		"Cells": []any{int32(2),
			cell(0, 0, 1, 1, true, text("tA")), cell(0, 1, 2, 1, false), cell(0, 2, 1, 1, false, text("tB")),
			cell(1, 0, 1, 1, false), cell(1, 2, 1, 1, false),
			cell(2, 0, 1, 3, false, text("tC")),
		},
	}
	got := describeStoredWidget(t, stored)
	if strings.Contains(got, "NOT re-executable") {
		t.Fatalf("a table describe can rebuild is still flagged:\n%s", got)
	}
	for _, want := range []string{"table table1 (ColumnWidths: [20, 30, 50])", "cell (Header: true)",
		"cell (RowSpan: 2)", "cell (ColSpan: 3)", "Class: 'r'", "Visible: roles (Mod.Admin)"} {
		if !strings.Contains(got, want) {
			t.Errorf("description lacks %q:\n%s", want, got)
		}
	}

	tbl, err := buildTableFromMDL(t, got)
	if err != nil {
		t.Fatalf("describe output does not rebuild: %v\n%s", err, got)
	}
	want := []cellPos{{0, 0, 1, 1}, {0, 1, 2, 1}, {0, 2, 1, 1}, {1, 0, 1, 1}, {1, 2, 1, 1}, {2, 0, 1, 3}}
	gotPos := tablePositions(tbl)
	if len(gotPos) != len(want) {
		t.Fatalf("rebuilt cells %v, want %v", gotPos, want)
	}
	for i := range want {
		if gotPos[i] != want[i] {
			t.Errorf("rebuilt cell %d at %v, want %v", i, gotPos[i], want[i])
		}
	}
	if len(tbl.Cells[0].Widgets) != 1 || tbl.Cells[0].Widgets[0].GetName() != "tA" {
		t.Errorf("rebuilt first cell's widgets = %v", tbl.Cells[0].Widgets)
	}
	if tbl.Rows[0].Class != "r" {
		t.Errorf("rebuilt row class = %q", tbl.Rows[0].Class)
	}
	if cvs := tbl.Rows[2].ConditionalVisibility; cvs == nil || len(cvs.ModuleRoles) != 1 {
		t.Errorf("rebuilt last row's visibility = %+v", cvs)
	}
}
