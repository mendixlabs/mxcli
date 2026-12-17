// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// buildTableV3 builds the classic layout table, Forms$Table (ako/mxcli#2622,
// #1004):
//
//	table table1 (ColumnWidths: [20, 80]) {
//	  row {
//	    cell (Header: true) { label l1 (Content: 'Name') }
//	    cell { textbox t1 (Attribute: Name) }
//	  }
//	  row { cell (ColSpan: 2) { … } }
//	}
//
// Rows and cells carry no name — Studio Pro stores none — and a cell's position
// is where it is written: the next grid slot of its row that no row span from
// above already covers, as in an HTML table. Studio Pro stores one cell per
// grid slot it covers exactly once (33 of 33 measured tables), so a grid with a
// gap or an overlap is refused here rather than written.
func (pb *pageBuilder) buildTableV3(w *ast.WidgetV3) (*pages.Table, error) {
	tbl := &pages.Table{
		BaseWidget: pages.BaseWidget{
			BaseElement: model.BaseElement{
				ID:       model.ID(types.GenerateID()),
				TypeName: "Forms$Table",
			},
			Name: w.Name,
		},
		WidthUnit: pages.DefaultTableWidthUnit,
	}
	fail := func(format string, args ...any) (*pages.Table, error) {
		return nil, mdlerrors.NewValidation(fmt.Sprintf("table %s: ", w.Name) + fmt.Sprintf(format, args...))
	}

	if raw, ok := lookupPropCI(w, "WidthUnit"); ok {
		unit, _ := raw.(string)
		switch {
		case strings.EqualFold(unit, "Weight"):
			tbl.WidthUnit = "Weight"
		case strings.EqualFold(unit, "Pixels"):
			tbl.WidthUnit = "Pixels"
		default:
			return fail("WidthUnit %v is not a width unit (expected Weight or Pixels)", raw)
		}
	}
	columns := 0
	if raw, ok := lookupPropCI(w, "ColumnWidths"); ok {
		items, ok := raw.([]string)
		if !ok || len(items) == 0 {
			return fail("ColumnWidths must be a list of whole numbers, one per column: [20, 80]")
		}
		for _, it := range items {
			n, ok := nonNegativeInt32(it)
			if !ok {
				return fail("ColumnWidths: %q is not a whole number of 0 or more", it)
			}
			tbl.ColumnWidths = append(tbl.ColumnWidths, int(n))
		}
		columns = len(tbl.ColumnWidths)
	}

	var rowWidgets []*ast.WidgetV3
	for _, child := range w.Children {
		if strings.ToLower(child.Type) != "row" {
			return fail("%s %s is not a row — a table holds rows, and a row holds cells",
				strings.ToLower(child.Type), child.Name)
		}
		rowWidgets = append(rowWidgets, child)
	}
	if len(rowWidgets) == 0 {
		return fail("a table needs at least one row")
	}

	// covered[r][c]: the slot is taken by a cell placed earlier.
	covered := make([][]bool, len(rowWidgets))
	ensureWidth := func(n int) {
		for r := range covered {
			for len(covered[r]) < n {
				covered[r] = append(covered[r], false)
			}
		}
	}
	for r, rw := range rowWidgets {
		// Built here, not by buildWidgetV3 (ako/mxcli#1698).
		if err := refuseNativeWidgetProps(pb.ctx, "table row", rw); err != nil {
			return nil, err
		}
		row, err := pb.buildTableRowV3(rw)
		if err != nil {
			return nil, err
		}
		tbl.Rows = append(tbl.Rows, row)

		col := 0
		for _, cw := range rw.Children {
			if strings.ToLower(cw.Type) != "cell" {
				return fail("row %d: %s %s is not a cell — a row holds cells, and a cell holds widgets",
					r+1, strings.ToLower(cw.Type), cw.Name)
			}
			if err := refuseNativeWidgetProps(pb.ctx, "table cell", cw); err != nil {
				return nil, err
			}
			cell, err := pb.buildTableCellV3(w.Name, r, cw)
			if err != nil {
				return nil, err
			}
			ensureWidth(col + 1)
			for col < len(covered[r]) && covered[r][col] {
				col++
			}
			cell.Row, cell.Column = r, col
			if r+cell.RowSpan > len(rowWidgets) {
				return fail("row %d: a cell spans %d rows, past the table's last row", r+1, cell.RowSpan)
			}
			if columns > 0 && col+cell.ColSpan > columns {
				return fail("row %d: cells cover more than the table's %d columns", r+1, columns)
			}
			ensureWidth(col + cell.ColSpan)
			for dr := 0; dr < cell.RowSpan; dr++ {
				for dc := 0; dc < cell.ColSpan; dc++ {
					if covered[r+dr][col+dc] {
						return fail("row %d: a cell overlaps one a row span already covers", r+dr+1)
					}
					covered[r+dr][col+dc] = true
				}
			}
			col += cell.ColSpan
			tbl.Cells = append(tbl.Cells, cell)
		}
		if columns == 0 {
			// The first row, with the spans from above, fixes the width.
			columns = len(covered[r])
			if columns == 0 {
				return fail("row %d has no cells", r+1)
			}
		}
	}
	ensureWidth(columns)
	for r := range covered {
		if len(covered[r]) > columns {
			return fail("row %d: cells cover more than the table's %d columns", r+1, columns)
		}
		for c, ok := range covered[r] {
			if !ok {
				return fail("row %d has no cell at column %d — every row must fill all %d columns "+
					"(Studio Pro stores a cell for every position; use ColSpan / RowSpan to merge)", r+1, c+1, columns)
			}
		}
	}
	if len(tbl.ColumnWidths) == 0 {
		tbl.ColumnWidths = shareTableWidths(columns)
	}
	return tbl, nil
}

// shareTableWidths is the default weights for n columns: equal shares of 100,
// the remainder going to the first columns. Every measured table's weights
// sum to 100.
func shareTableWidths(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = 100 / n
		if i < 100%n {
			out[i]++
		}
	}
	return out
}

func (pb *pageBuilder) buildTableRowV3(w *ast.WidgetV3) (*pages.TableRow, error) {
	row := &pages.TableRow{
		BaseElement: model.BaseElement{
			ID:       model.ID(types.GenerateID()),
			TypeName: "Forms$TableRow",
		},
		Class:          w.GetClass(),
		Style:          w.GetStyle(),
		DynamicClasses: w.GetDynamicClasses(),
	}
	var err error
	if row.DesignProperties, err = designPropertyValuesV3(w, "TableRow", pb.themeRegistry); err != nil {
		return nil, fmt.Errorf("table row: %w", err)
	}
	if row.ConditionalVisibility, err = pb.childVisibility(w); err != nil {
		return nil, err
	}
	return row, nil
}

func (pb *pageBuilder) buildTableCellV3(table string, r int, w *ast.WidgetV3) (*pages.TableCell, error) {
	cell := &pages.TableCell{
		BaseElement: model.BaseElement{
			ID:       model.ID(types.GenerateID()),
			TypeName: "Forms$DbTableCell",
		},
		RowSpan:        1,
		ColSpan:        1,
		Class:          w.GetClass(),
		Style:          w.GetStyle(),
		DynamicClasses: w.GetDynamicClasses(),
	}
	span := func(key string, raw any) (int, error) {
		n, ok := nonNegativeInt32(raw)
		if !ok || n < 1 {
			return 0, mdlerrors.NewValidation(fmt.Sprintf(
				"table %s row %d: %s must be a whole number of 1 or more (got %v)", table, r+1, key, raw))
		}
		return int(n), nil
	}
	if raw, ok := lookupPropCI(w, "RowSpan"); ok {
		n, err := span("RowSpan", raw)
		if err != nil {
			return nil, err
		}
		cell.RowSpan = n
	}
	if raw, ok := lookupPropCI(w, "ColSpan"); ok {
		n, err := span("ColSpan", raw)
		if err != nil {
			return nil, err
		}
		cell.ColSpan = n
	}
	if raw, ok := lookupPropCI(w, "Header"); ok {
		h, err := propBool(raw)
		if err != nil {
			return nil, mdlerrors.NewValidation(fmt.Sprintf("table %s row %d: Header: %v", table, r+1, err))
		}
		cell.IsHeader = h
	}
	var err error
	if cell.DesignProperties, err = designPropertyValuesV3(w, "TableCell", pb.themeRegistry); err != nil {
		return nil, fmt.Errorf("table cell: %w", err)
	}
	for _, child := range w.Children {
		widget, err := pb.buildWidgetV3(child)
		if err != nil {
			return nil, err
		}
		cell.Widgets = append(cell.Widgets, widget)
	}
	return cell, nil
}
