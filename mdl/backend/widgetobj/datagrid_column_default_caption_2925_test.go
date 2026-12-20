// SPDX-License-Identifier: Apache-2.0

package widgetobj

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#2925 (upstream mendixlabs/mxcli#2066): a Data Grid 2 column added
// with `alter page … insert` and no Caption got the qualified attribute name
// (`MyFirstModule.Item.Note`) as its header. create page, through the widget
// engine's applyColumnHeaderFallback, writes the attribute's own name (`Note`),
// as Studio Pro does.
func TestBuildDataGrid2Column_DefaultCaptionIsAttributeName_2925(t *testing.T) {
	ids := map[string]pages.PropertyTypeIDEntry{
		"header": {PropertyTypeID: "00000000000000000000000000002925", ValueTypeID: "00000000000000000000000000002926", ValueType: "TextTemplate"},
	}
	for _, tc := range []struct{ attr, caption, want, notWant string }{
		{"MyFirstModule.Item.Note", "", "Note", "MyFirstModule.Item.Note"},
		{"MyFirstModule.Item_Customer/MyFirstModule.Customer.Name", "", "Name", "MyFirstModule.Customer.Name"},
		// Control: an explicit caption is kept as written.
		{"MyFirstModule.Item.Note", "Remarks", "Remarks", "MyFirstModule.Item.Note"},
	} {
		col := BuildDataGrid2Column(nil, &backend.DataGridColumnSpec{Attribute: tc.attr, Caption: tc.caption}, "", ids)
		got := fmt.Sprint(col)
		if !strings.Contains(got, `"Text":"`+tc.want+`"`) {
			t.Errorf("%s: header does not hold %q:\n%s", tc.attr, tc.want, got)
		}
		if strings.Contains(got, tc.notWant) {
			t.Errorf("%s: header holds %q:\n%s", tc.attr, tc.notWant, got)
		}
	}
}

// ako/mxcli#3191 (upstream mendixlabs/mxcli#2220): `Caption: ”` on an attribute
// column — an icon or action column with no header — was stored as the
// attribute's name, like a column with no Caption at all. A stated empty
// caption is an empty header.
func TestBuildDataGrid2Column_StatedEmptyCaptionStaysEmpty_2220(t *testing.T) {
	ids := map[string]pages.PropertyTypeIDEntry{
		"header": {PropertyTypeID: "00000000000000000000000000002220", ValueTypeID: "00000000000000000000000000002221", ValueType: "TextTemplate"},
	}
	col := BuildDataGrid2Column(nil, &backend.DataGridColumnSpec{Attribute: "MyFirstModule.Order.State", Caption: "", CaptionStated: true}, "", ids)
	got := fmt.Sprint(col)
	if strings.Contains(got, `"Text":"State"`) {
		t.Errorf("a stated empty caption was filled with the attribute name:\n%s", got)
	}
	if !strings.Contains(got, `"Text":""`) {
		t.Errorf("the header is not an empty text:\n%s", got)
	}
	// Control: the same column with the caption left out still takes the name.
	col = BuildDataGrid2Column(nil, &backend.DataGridColumnSpec{Attribute: "MyFirstModule.Order.State"}, "", ids)
	if got := fmt.Sprint(col); !strings.Contains(got, `"Text":"State"`) {
		t.Errorf("control: a column with no Caption lost its fallback header:\n%s", got)
	}
}
