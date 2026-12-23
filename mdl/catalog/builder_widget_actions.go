// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"fmt"
	"sort"
	"strings"
)

// rawWidgetAction is one microflow or nanoflow a widget calls, and the event or
// property that calls it: a widget_actions row (ako/mxcli#3280).
type rawWidgetAction struct {
	Event      string
	TargetType string // RefObjectMicroflow or RefObjectNanoflow
	Target     string
}

// widgetEventName is the Event of a flow a built-in widget stores under key:
// the key with "Action" left off, so OnChangeAction reads OnChange, and every
// click — a button's Action, a list view's ClickAction, a container's
// OnClickAction — reads OnClick. A key that is not an action (DataSource)
// stays as stored.
func widgetEventName(key string) string {
	ev := strings.TrimSuffix(key, "Action")
	switch ev {
	case "", "Click", "OnClick":
		return "OnClick"
	}
	return ev
}

// scanWidgetActions returns the flows a widget calls from its own BSON — not
// from its child widgets, which are rows of their own — with the event that
// calls each, sorted and without duplicates. It reads the same names as
// scanWidgetAllRefs, so every target here is also a refs edge.
//
// For a built-in widget the event is the top-level property the flow sits
// under. For a pluggable widget it is the key of the property (propTypes,
// resolved through the TypePointer), so a Data grid 2's on-click microflow is
// "onClick" and its datasource microflow "datasource", as the package names
// them; a property of an object-list item (a column) is named by its own key.
func scanWidgetActions(w map[string]any, propTypes map[string]widgetPropType) []rawWidgetAction {
	seen := map[rawWidgetAction]bool{}
	var out []rawWidgetAction
	add := func(a rawWidgetAction) {
		if a.Event == "" || seen[a] {
			return
		}
		seen[a] = true
		out = append(out, a)
	}
	var walk func(v any, event string)
	walk = func(v any, event string) {
		switch x := v.(type) {
		case map[string]any:
			if x["$Type"] == "CustomWidgets$WidgetProperty" {
				if key := propTypes[extractBsonID(x["TypePointer"])].Key; key != "" {
					event = key
				}
			}
			if s, ok := x["Microflow"].(string); ok && s != "" {
				add(rawWidgetAction{Event: event, TargetType: RefObjectMicroflow, Target: s})
			}
			if s, ok := x["Nanoflow"].(string); ok && s != "" {
				add(rawWidgetAction{Event: event, TargetType: RefObjectNanoflow, Target: s})
			}
			for k, val := range x {
				if widgetChildKeys[k] {
					continue
				}
				walk(val, event)
			}
		case []any:
			for _, item := range x {
				walk(item, event)
			}
		}
	}
	for k, val := range w {
		// A pluggable widget's Type is its package's definition: property
		// types, not values.
		if widgetChildKeys[k] || k == "Type" {
			continue
		}
		walk(val, widgetEventName(k))
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Event != b.Event {
			return a.Event < b.Event
		}
		if a.TargetType != b.TargetType {
			return a.TargetType < b.TargetType
		}
		return a.Target < b.Target
	})
	return out
}

// prepareWidgetActionStmt prepares the widget_actions insert.
func (b *Builder) prepareWidgetActionStmt() (*Stmt, error) {
	return b.tx.Prepare(`
		INSERT INTO widget_actions_data (Id, WidgetId, Event, TargetType, Target,
			ContainerId, ContainerQualifiedName, ContainerType, ModuleName, ProjectId, SnapshotId)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
}

// insertWidgetActions writes the flows one widget calls.
func (b *Builder) insertWidgetActions(stmt *Stmt, w rawWidgetInfo, containerID, containerQN, containerType, moduleName, projectID, snapshotID string) error {
	for i, a := range w.Actions {
		id := fmt.Sprintf("%s#%d", w.ID, i)
		if _, err := stmt.Exec(id, w.ID, a.Event, a.TargetType, a.Target,
			containerID, containerQN, containerType, moduleName, projectID, snapshotID); err != nil {
			return fmt.Errorf("insert %s action of widget %s in %s: %w", a.Event, w.Name, containerQN, err)
		}
	}
	return nil
}
