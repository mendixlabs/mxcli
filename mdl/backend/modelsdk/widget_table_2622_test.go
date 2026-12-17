// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// tableReferenceFixture is a Studio Pro-authored Forms$Table: table1 of the
// MxModelReflection.MxObject snippet (Marketplace MxModelReflection 9.1.0,
// saved by Studio Pro 10.24), as `mx module-import` 11.17.0 stores it. Every
// cell's Widgets is emptied to its [2] marker — the cells' own widgets are
// their writers' business, and are tested there. It has what a table can
// carry: column weights, header cells, a column span (row 4..7), two row
// spans (3 and 2), an empty cell, and a row visible only to a module role.
const tableReferenceFixture = "testdata/MxModelReflection.MxObject.table1.cells-emptied.11_17.bson"

// mxObjectTable is that table as the page builder hands it to the writer.
func tableMxObjectFixture() *pages.Table {
	cell := func(row, col, rows, cols int, header bool) *pages.TableCell {
		return &pages.TableCell{Row: row, Column: col, RowSpan: rows, ColSpan: cols, IsHeader: header}
	}
	rows := make([]*pages.TableRow, 7)
	for i := range rows {
		rows[i] = &pages.TableRow{}
	}
	rows[6].ConditionalVisibility = &pages.ConditionalVisibilitySettings{
		ModuleRoles: []string{"MxModelReflection.ModelAdministrator"},
	}
	return &pages.Table{
		BaseWidget:   pages.BaseWidget{Name: "table1"},
		ColumnWidths: []int{15, 35, 15, 35},
		Rows:         rows,
		Cells: []*pages.TableCell{
			cell(0, 0, 1, 1, true), cell(0, 1, 1, 1, false), cell(0, 2, 1, 1, true), cell(0, 3, 3, 1, false),
			cell(1, 0, 1, 1, true), cell(1, 1, 1, 1, false), cell(1, 2, 2, 1, true),
			cell(2, 0, 1, 1, true), cell(2, 1, 1, 1, false),
			cell(3, 0, 1, 4, false),
			cell(4, 0, 1, 4, false),
			cell(5, 0, 1, 4, false),
			cell(6, 0, 1, 4, false),
		},
	}
}

func encodeTableTestWidget(t *testing.T, w pages.Widget) bson.Raw {
	t.Helper()
	g, err := widgetToGen(w)
	if err != nil {
		t.Fatalf("widgetToGen: %v", err)
	}
	raw, err := (&codec.Encoder{}).Encode(g)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return bson.Raw(raw)
}

// comparable renders a BSON value as a string that ignores key order and $ID
// values but keeps every key, every value and every value's BSON type — the
// width of an integer included (Studio Pro stores these int64).
func tableComparableBSON(v bson.RawValue) string {
	switch v.Type {
	case bson.TypeEmbeddedDocument:
		els, _ := v.Document().Elements()
		parts := make([]string, 0, len(els))
		for _, e := range els {
			val := tableComparableBSON(e.Value())
			if e.Key() == "$ID" {
				val = "<" + v.Type.String() + "-id:" + e.Value().Type.String() + ">"
			}
			parts = append(parts, e.Key()+"="+val)
		}
		sort.Strings(parts)
		return "{" + strings.Join(parts, ", ") + "}"
	case bson.TypeArray:
		vals, _ := v.Array().Values()
		parts := make([]string, 0, len(vals))
		for _, x := range vals {
			parts = append(parts, tableComparableBSON(x))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return fmt.Sprintf("%s(%s)", v.Type, v.String())
	}
}

func tableDocValue(raw bson.Raw) bson.RawValue {
	return bson.RawValue{Type: bson.TypeEmbeddedDocument, Value: raw}
}

// emptyCellWidgets empties every cell's Widgets the way the fixture was.
func tableEmptyCellWidgets(t *testing.T, raw bson.Raw) bson.Raw {
	t.Helper()
	var d bson.D
	if err := bson.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	for i, e := range d {
		if e.Key != "Cells" {
			continue
		}
		cells, _ := e.Value.(bson.A)
		for _, c := range cells[1:] {
			cd := c.(bson.D)
			for j := range cd {
				if cd[j].Key == "Widgets" {
					cd[j].Value = bson.A{int32(2)}
				}
			}
		}
		d[i].Value = cells
	}
	out, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// ako/mxcli#2622, #1004: MDL could not write a Forms$Table. The table it
// writes now must be Studio Pro's, key for key and type for type — not the
// metamodel's, which names the column list Columns, a column's width Width
// and a cell Forms$TableCell, none of which Studio Pro stores.
func TestTableToGen_MatchesStudioProReference(t *testing.T) {
	ref, err := os.ReadFile(tableReferenceFixture)
	if err != nil {
		t.Fatal(err)
	}
	got := tableEmptyCellWidgets(t, encodeTableTestWidget(t, tableMxObjectFixture()))

	want, have := tableComparableBSON(tableDocValue(ref)), tableComparableBSON(tableDocValue(got))
	if want != have {
		t.Errorf("written table differs from Studio Pro's:\nwant %s\n got %s", want, have)
	}
}

// A cell's widgets are written into its Widgets list, after the marker 2
// Studio Pro writes (255 of 255 populated cells, 29 of 29 empty ones).
func TestTableToGen_WritesCellWidgets(t *testing.T) {
	tbl := &pages.Table{
		BaseWidget:   pages.BaseWidget{Name: "table1"},
		ColumnWidths: []int{50, 50},
		Rows:         []*pages.TableRow{{}},
		Cells: []*pages.TableCell{
			{Row: 0, Column: 0, RowSpan: 1, ColSpan: 1, IsHeader: true,
				Widgets: []pages.Widget{&pages.Container{BaseWidget: pages.BaseWidget{Name: "inCell"}}}},
			{Row: 0, Column: 1, RowSpan: 1, ColSpan: 1, Class: "c", Style: "color: red"},
		},
	}
	raw := encodeTableTestWidget(t, tbl)
	cells, _ := raw.Lookup("Cells").Array().Values()
	if len(cells) != 3 || cells[0].Type != bson.TypeInt32 || cells[0].Int32() != 2 {
		t.Fatalf("Cells = %v, want [2, cell, cell]", raw.Lookup("Cells"))
	}
	first := cells[1].Document()
	widgets, _ := first.Lookup("Widgets").Array().Values()
	if len(widgets) != 2 || widgets[0].Int32() != 2 {
		t.Fatalf("first cell's Widgets = %v, want [2, container]", first.Lookup("Widgets"))
	}
	if n := widgets[1].Document().Lookup("Name").StringValue(); n != "inCell" {
		t.Errorf("cell widget Name = %q, want inCell", n)
	}
	second := cells[2].Document()
	if c := second.Lookup("Appearance", "Class").StringValue(); c != "c" {
		t.Errorf("second cell's class = %q, want c", c)
	}
	if s := second.Lookup("Appearance", "Style").StringValue(); s != "color: red" {
		t.Errorf("second cell's style = %q", s)
	}
	if got := raw.Lookup("WidthUnit").StringValue(); got != "Weight" {
		t.Errorf("WidthUnit = %q, want Weight", got)
	}
}

// The comparison sees what it claims to: a table written with one column
// weight changed is reported.
func TestTableToGen_ReferenceComparisonDetectsADifference(t *testing.T) {
	ref, err := os.ReadFile(tableReferenceFixture)
	if err != nil {
		t.Fatal(err)
	}
	tbl := tableMxObjectFixture()
	tbl.ColumnWidths[0] = 16
	got := tableEmptyCellWidgets(t, encodeTableTestWidget(t, tbl))
	if reflect.DeepEqual(tableComparableBSON(tableDocValue(ref)), tableComparableBSON(tableDocValue(got))) {
		t.Error("a different column weight compared equal to the reference")
	}
}
