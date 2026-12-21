// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3214: an ALTER binds `$grid` as the grid's selection only on a
// widget in that grid's control bar, the place CREATE PAGE binds it.
func TestControlBarHolds_3214(t *testing.T) {
	legacy := bson.D{
		{Key: "$Type", Value: "Forms$DataGrid"},
		{Key: "Name", Value: "grid1"},
		{Key: "ControlBar", Value: bson.D{
			{Key: "$Type", Value: "Forms$GridControlBar"},
			{Key: "Items", Value: bson.A{int32(2), bson.D{{Key: "$Type", Value: "Forms$GridActionButton"}, {Key: "Name", Value: "btnLegacy"}}}},
		}},
	}
	outside := bson.D{{Key: "$Type", Value: "Forms$ActionButton"}, {Key: "Name", Value: "btnOutside"}}
	m := New(makeRawPage(dataGrid2WithControlBar("btnEdit"), legacy, outside), model.ID("u"), &stubWidgetDeps{})

	for _, tc := range []struct {
		grid, widget string
		want         bool
	}{
		{"dataGrid21", "btnEdit", true},
		{"dataGrid21", "dataGrid21.controlbar", true},
		{"dataGrid21", "dataGrid21.ControlBar", true},
		{"grid1", "btnLegacy", true},
		// Controls: not in that grid's control bar.
		{"dataGrid21", "btnOutside", false},
		{"dataGrid21", "btnLegacy", false},
		{"grid1", "btnEdit", false},
		{"btnOutside", "btnOutside", false},
		{"missing", "btnEdit", false},
	} {
		if got := m.ControlBarHolds(tc.grid, tc.widget); got != tc.want {
			t.Errorf("ControlBarHolds(%q, %q) = %v, want %v", tc.grid, tc.widget, got, tc.want)
		}
	}
}
