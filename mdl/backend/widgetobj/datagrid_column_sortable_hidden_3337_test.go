// SPDX-License-Identifier: Apache-2.0

package widgetobj

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#3337 (upstream mendixlabs/mxcli#2259): a dynamicText column added by
// `alter page … replace` to a grid with `columnsSortable: false` was written
// with `sortable = false`. Data grid 2 hides a column's `sortable` while the
// grid's `columnsSortable` is false (editorConfig:
// `e.columnsSortable||hidePropertyIn(…,"columns",n,"sortable")`), and a hidden
// property holding anything but its declared default `true` is CE0463.
func TestBuildDataGrid2Column_SortableKeepsDefaultWhenGridHidesIt_3337(t *testing.T) {
	ids := map[string]pages.PropertyTypeIDEntry{
		"sortable": {PropertyTypeID: "00000000000000000000000000003337", ValueTypeID: "00000000000000000000000000003338", ValueType: "Boolean"},
	}
	sortable := func(col *backend.DataGridColumnSpec) string {
		got := fmt.Sprint(BuildDataGrid2Column(nil, col, "", ids))
		switch {
		case strings.Contains(got, `"PrimitiveValue":"true"`):
			return "true"
		case strings.Contains(got, `"PrimitiveValue":"false"`):
			return "false"
		}
		t.Fatalf("no sortable value in %s", got)
		return ""
	}
	dyn := func(hidden bool, props map[string]any) *backend.DataGridColumnSpec {
		return &backend.DataGridColumnSpec{ShowContentAs: "dynamicText", Content: "{1}", SortingHidden: hidden, Properties: props}
	}

	if got := sortable(dyn(true, nil)); got != "true" {
		t.Errorf("attribute-less column on a grid with columnsSortable false: sortable = %s, want the hidden default true (CE0463 otherwise)", got)
	}
	// Control: with sorting enabled on the grid, an attribute-less column is
	// still not sortable ("An attribute is required when column sorting is
	// enabled").
	if got := sortable(dyn(false, nil)); got != "false" {
		t.Errorf("control: attribute-less column on a sortable grid: sortable = %s, want false", got)
	}
	// An explicit value is the author's and is left as written.
	if got := sortable(dyn(true, map[string]any{"Sortable": false})); got != "false" {
		t.Errorf("explicit Sortable: false was overridden: %s", got)
	}
}
