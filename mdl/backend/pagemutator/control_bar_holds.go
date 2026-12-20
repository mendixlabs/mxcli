// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
)

// ControlBarHolds reports whether widget sits in the control bar of the stored
// data grid named grid — a classic grid's ControlBar or a Data grid 2's
// `controlbar` slot — or is that control bar itself, addressed as
// `grid.controlbar`. In a control bar, `$grid` is the grid's selection, which a
// show page argument binds as a PageVariable naming the grid (mendixlabs/mxcli#122).
// CREATE PAGE knows it is in a control bar as it walks the tree; an ALTER builds
// one widget, so it asks the stored document. Without this, REPLACE, INSERT and
// SET wrote `show page P(Order = $dataGrid1)` on a control-bar button with no
// mapping at all — CE1571 (ako/mxcli#3214).
func (m *Mutator) ControlBarHolds(grid, widget string) bool {
	if grid == "" || widget == "" {
		return false
	}
	if owner, slot, ok := strings.Cut(widget, "."); ok && strings.EqualFold(owner, grid) {
		return strings.EqualFold(slot, "controlbar")
	}
	res := m.widgetFinder(m.rawData, grid)
	if res == nil || res.widget == nil || res.item != nil {
		return false
	}
	if controlBar := bsonnav.DGetDoc(res.widget, "ControlBar"); controlBar != nil {
		return holdsWidgetNamed(controlBar, widget)
	}
	for _, slot := range pluggableSlots(res) {
		if slot.alias || slot.keyword != "controlbar" {
			continue
		}
		return holdsWidgetNamed(slot.value, widget)
	}
	return false
}
