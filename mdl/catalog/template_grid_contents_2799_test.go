// SPDX-License-Identifier: Apache-2.0

package catalog

import "testing"

// ako/mxcli#2799 (mendixlabs/mxcli#2048), row 3: a template grid keeps its
// content under Contents (Forms$TemplateGridContents), whose Widgets list the
// walk never entered. Every widget inside was missing from the widgets table,
// and because page refs are projected from that table, a microflow called only
// from a button in a template grid was reported as unused.
func TestWalkWidget_TemplateGridContents_Issue2799(t *testing.T) {
	grid := map[string]any{
		"$Type": "Forms$TemplateGrid",
		"Name":  "templateGrid1",
		"DataSource": map[string]any{
			"$Type":     "Forms$GridXPathSource",
			"EntityRef": map[string]any{"$Type": "DomainModels$DirectEntityRef", "Entity": "Mod.Order"},
		},
		"Contents": map[string]any{
			"$Type": "Forms$TemplateGridContents",
			"Widgets": []any{int32(2),
				map[string]any{
					"$Type": "Forms$ActionButton",
					"Name":  "actionButton1",
					"Action": map[string]any{
						"$Type": "Forms$MicroflowAction",
						"MicroflowSettings": map[string]any{
							"$Type":     "Forms$MicroflowSettings",
							"Microflow": "Mod.ACT_InGrid",
						},
					},
				},
			},
		},
	}
	byName := map[string]rawWidgetInfo{}
	for _, w := range walkWidget(grid, "", 0) {
		byName[w.Name] = w
	}
	btn, ok := byName["actionButton1"]
	if !ok {
		t.Fatalf("widgets = %v, want actionButton1 (inside the template grid's Contents) listed", byName)
	}
	if btn.MicroflowRef != "Mod.ACT_InGrid" {
		t.Errorf("actionButton1.MicroflowRef = %q, want Mod.ACT_InGrid", btn.MicroflowRef)
	}
	if btn.ParentID != byName["templateGrid1"].ID {
		t.Errorf("actionButton1 parent = %q, want the grid %q", btn.ParentID, byName["templateGrid1"].ID)
	}
	// The grid's own row keeps its own datasource and does not absorb the
	// button's microflow: the content is a child, not part of the grid.
	if g := byName["templateGrid1"]; g.MicroflowRef != "" || g.EntityRef != "Mod.Order" {
		t.Errorf("templateGrid1 refs = entity %q microflow %q, want Mod.Order and none", g.EntityRef, g.MicroflowRef)
	}
}
