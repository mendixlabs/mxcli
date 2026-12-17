// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/modelsdk/element"
	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// tableToGen writes the classic layout table, Forms$Table (ako/mxcli#2622,
// #1004), in the shape Studio Pro stores — not the metamodel's.
//
// modelsdk/gen/pages has a Table, but its column list is Columns of
// Forms$TableColumn{Width} and its cells are Forms$TableCell. Studio Pro
// stores ColumnWidths of Forms$TableColumn{Value} and Forms$DbTableCell, and
// Mendix 11's type cache refuses Forms$TableCell outright (`mx convert`, see
// widget_list_markers.go). Measured on 33 Studio Pro-authored tables
// (MxModelReflection 9.1.0 and Excel Importer 11.2.3, Studio Pro 10.24, and
// the same modules after `mx module-import` 11.17.0 — identical):
//
//	Forms$Table       Appearance, Cells [2,…], ColumnWidths [2,…],
//	                  ConditionalVisibilitySettings, Name, Rows [2,…],
//	                  TabIndex (int64), WidthUnit
//	Forms$TableRow    Appearance, ConditionalVisibilitySettings
//	Forms$TableColumn Value (int64)
//	Forms$DbTableCell Appearance, Height, IsHeader, LeftColumnIndex,
//	                  TopRowIndex, Widgets [2,…], Width (all int64)
//
// So the table is assembled as a document and handed to the codec as a clean
// element, whose bytes the encoder passes through. Its parts that ARE gen
// types — the appearances, a visibility condition, the cells' widgets — are
// encoded by the codec first, so they carry every default their own writers
// register.
func tableToGen(x *pages.Table) (element.Element, error) {
	enc := &codec.Encoder{}
	encode := func(e element.Element) (bson.Raw, error) {
		b, err := enc.Encode(e)
		return bson.Raw(b), err
	}

	appearance, err := encode(newAppearance(x.Class, x.Style, x.DynamicClasses, x.DesignProperties))
	if err != nil {
		return nil, err
	}
	visibility, err := tableVisibility(encode, x.ConditionalVisibility)
	if err != nil {
		return nil, err
	}

	columns := bson.A{int32(2)}
	for _, w := range x.ColumnWidths {
		columns = append(columns, bson.D{
			{Key: "$ID", Value: newTableID()},
			{Key: "$Type", Value: "Forms$TableColumn"},
			{Key: "Value", Value: int64(w)},
		})
	}

	rows := bson.A{int32(2)}
	for _, r := range x.Rows {
		ra, err := encode(newAppearance(r.Class, r.Style, r.DynamicClasses, r.DesignProperties))
		if err != nil {
			return nil, err
		}
		rv, err := tableVisibility(encode, r.ConditionalVisibility)
		if err != nil {
			return nil, err
		}
		rows = append(rows, bson.D{
			{Key: "$ID", Value: tableElementID(r.ID)},
			{Key: "$Type", Value: "Forms$TableRow"},
			{Key: "Appearance", Value: ra},
			{Key: "ConditionalVisibilitySettings", Value: rv},
		})
	}

	cells := bson.A{int32(2)}
	for _, c := range x.Cells {
		ca, err := encode(newAppearance(c.Class, c.Style, c.DynamicClasses, c.DesignProperties))
		if err != nil {
			return nil, err
		}
		widgets := bson.A{int32(2)}
		for _, w := range c.Widgets {
			g, err := widgetToGen(w)
			if err != nil {
				return nil, err
			}
			raw, err := encode(g)
			if err != nil {
				return nil, fmt.Errorf("table %q cell (%d,%d): %w", x.Name, c.Row+1, c.Column+1, err)
			}
			widgets = append(widgets, raw)
		}
		cells = append(cells, bson.D{
			{Key: "$ID", Value: tableElementID(c.ID)},
			{Key: "$Type", Value: "Forms$DbTableCell"},
			{Key: "Appearance", Value: ca},
			{Key: "Height", Value: int64(spanOrOne(c.RowSpan))},
			{Key: "IsHeader", Value: c.IsHeader},
			{Key: "LeftColumnIndex", Value: int64(c.Column)},
			{Key: "TopRowIndex", Value: int64(c.Row)},
			{Key: "Widgets", Value: widgets},
			{Key: "Width", Value: int64(spanOrOne(c.ColSpan))},
		})
	}

	unit := x.WidthUnit
	if unit == "" {
		unit = pages.DefaultTableWidthUnit
	}
	doc := bson.D{
		{Key: "$ID", Value: tableElementID(x.ID)},
		{Key: "$Type", Value: "Forms$Table"},
		{Key: "Appearance", Value: appearance},
		{Key: "Cells", Value: cells},
		{Key: "ColumnWidths", Value: columns},
		{Key: "ConditionalVisibilitySettings", Value: visibility},
		{Key: "Name", Value: x.Name},
		{Key: "Rows", Value: rows},
		{Key: "TabIndex", Value: int64(x.TabIndex)},
		{Key: "WidthUnit", Value: unit},
	}
	return decodeRawBSON(doc)
}

// tableVisibility is a table's or row's ConditionalVisibilitySettings: the
// encoded settings, or Studio Pro's null.
func tableVisibility(encode func(element.Element) (bson.Raw, error), cvs *pages.ConditionalVisibilitySettings) (any, error) {
	if cvs == nil {
		return nil, nil
	}
	return encode(conditionalVisibilityToGen(cvs))
}

func spanOrOne(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

// tableElementID is the $ID of a table part: a carried one, or a fresh one.
func tableElementID[T ~string](id T) any {
	if id == "" {
		return newTableID()
	}
	return mmpr.IDToBsonBinary(string(id))
}

func newTableID() any {
	return mmpr.IDToBsonBinary(mmpr.GenerateID())
}
