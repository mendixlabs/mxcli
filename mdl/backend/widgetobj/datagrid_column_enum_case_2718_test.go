// SPDX-License-Identifier: Apache-2.0

package widgetobj

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/bsonutil"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#2718 (upstream mendixlabs/mxcli#1999): a column inserted with
// `alter page … insert` stored `ColumnWidth: autoFit` as `autofit`. The column
// builder lowercased every enumeration value, and Data Grid 2's keys are
// case-sensitive (autoFill, autoFit, manual): the client's width getter fell
// through to auto-fill. minWidth was hard-coded `auto`, so `minWidth:
// minContent` was dropped. CREATE PAGE goes through the widget engine and
// stored both as written.

const (
	col2718Width    = "00000000000000000000000000002718"
	col2718MinWidth = "00000000000000000000000000002719"
	col2718MinLimit = "00000000000000000000000000002720"
	col2718Align    = "00000000000000000000000000002721"
)

func col2718PropertyIDs() map[string]pages.PropertyTypeIDEntry {
	return map[string]pages.PropertyTypeIDEntry{
		"width":         {PropertyTypeID: col2718Width, ValueTypeID: "00000000000000000000000000002800", ValueType: "Enumeration", DefaultValue: "autoFill", EnumerationKeys: []string{"autoFill", "autoFit", "manual"}},
		"minWidth":      {PropertyTypeID: col2718MinWidth, ValueTypeID: "00000000000000000000000000002801", ValueType: "Enumeration", DefaultValue: "auto", EnumerationKeys: []string{"auto", "minContent", "manual"}},
		"minWidthLimit": {PropertyTypeID: col2718MinLimit, ValueTypeID: "00000000000000000000000000002802", ValueType: "Integer", DefaultValue: "100"},
		"alignment":     {PropertyTypeID: col2718Align, ValueTypeID: "00000000000000000000000000002803", ValueType: "Enumeration", DefaultValue: "left", EnumerationKeys: []string{"left", "center", "right"}},
	}
}

func primitiveAt(t *testing.T, col bson.D, typePointer string) string {
	t.Helper()
	for _, e := range col {
		if e.Key != "Properties" {
			continue
		}
		for _, p := range e.Value.(bson.A)[1:] {
			pd := p.(bson.D)
			var tp string
			var val bson.D
			for _, f := range pd {
				switch f.Key {
				case "TypePointer":
					if b, ok := f.Value.(bson.Binary); ok {
						tp = bsonutil.BsonBinaryToID(b)
					}
				case "Value":
					val, _ = f.Value.(bson.D)
				}
			}
			if strings.ReplaceAll(tp, "-", "") != typePointer {
				continue
			}
			for _, f := range val {
				if f.Key == "PrimitiveValue" {
					s, _ := f.Value.(string)
					return s
				}
			}
		}
	}
	t.Fatalf("no property with type pointer %s", typePointer)
	return ""
}

func TestBuildDataGrid2Column_EnumerationKeysKeepTheirCase_2718(t *testing.T) {
	for _, tc := range []struct {
		props                      map[string]any
		width, minWidth, limit, al string
	}{
		{map[string]any{"ColumnWidth": "autoFit"}, "autoFit", "auto", "100", "left"},
		{map[string]any{"ColumnWidth": "autoFill"}, "autoFill", "auto", "100", "left"},
		// Another case names the declared key, as in the widget engine (#854).
		{map[string]any{"ColumnWidth": "AUTOFIT", "Alignment": "Right"}, "autoFit", "auto", "100", "right"},
		{map[string]any{"ColumnWidth": "autoFit", "minWidth": "minContent"}, "autoFit", "minContent", "100", "left"},
		{map[string]any{"minWidth": "manual", "minWidthLimit": 120}, "autoFill", "manual", "120", "left"},
		// Control: unset keeps the defaults.
		{nil, "autoFill", "auto", "100", "left"},
	} {
		col := BuildDataGrid2Column(nil, &backend.DataGridColumnSpec{Properties: tc.props}, "", col2718PropertyIDs())
		if got := primitiveAt(t, col, col2718Width); got != tc.width {
			t.Errorf("%v: width = %q, want %q", tc.props, got, tc.width)
		}
		if got := primitiveAt(t, col, col2718MinWidth); got != tc.minWidth {
			t.Errorf("%v: minWidth = %q, want %q", tc.props, got, tc.minWidth)
		}
		if got := primitiveAt(t, col, col2718MinLimit); got != tc.limit {
			t.Errorf("%v: minWidthLimit = %q, want %q", tc.props, got, tc.limit)
		}
		if got := primitiveAt(t, col, col2718Align); got != tc.al {
			t.Errorf("%v: alignment = %q, want %q", tc.props, got, tc.al)
		}
	}
}
