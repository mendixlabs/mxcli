// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
)

// ako/mxcli#3337 (upstream mendixlabs/mxcli#2259): `create page` with a Data
// grid 2 `columnsSortable: false` and an attribute-less (dynamicText) column
// wrote the column's `sortable` as false. The grid hides that property then,
// so it must keep its declared default true, or mx check reports CE0463.
func TestColumnSortableFallback_GridHidesSorting_3337(t *testing.T) {
	sortableOf := func(spec backend.ObjectListItemSpec) string {
		for _, p := range spec.Properties {
			if p.PropertyKey == "sortable" {
				return p.PrimitiveVal
			}
		}
		return "<absent>"
	}
	grid := func(v any) *ast.WidgetV3 {
		w := &ast.WidgetV3{Type: "DATAGRID", Properties: map[string]any{}}
		if v != nil {
			w.Properties["columnsSortable"] = v
		}
		return w
	}

	for _, tc := range []struct {
		name     string
		grid     *ast.WidgetV3
		explicit bool
		want     string
	}{
		{"columnsSortable false", grid(false), false, "true"},
		{"columnsSortable 'false'", grid("false"), false, "true"},
		{"control: columnsSortable true", grid(true), false, "false"},
		{"control: columnsSortable left out", grid(nil), false, "false"},
		{"explicit Sortable is the author's", grid(false), true, "<absent>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := backend.ObjectListItemSpec{}
			applyColumnSortableFallback(&spec, tc.explicit, gridHidesColumnSorting(tc.grid))
			if got := sortableOf(spec); got != tc.want {
				t.Errorf("sortable = %s, want %s", got, tc.want)
			}
		})
	}
}
