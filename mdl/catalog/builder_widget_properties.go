// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"encoding/json"
	"fmt"
)

// A pluggable widget's settings, by the key its package declares
// (ako/mxcli#2725), and its object-list items — a Data grid 2's columns — as
// rows of their own (ako/mxcli#2633).
//
// A stored setting does not carry its key. It carries a TypePointer to a
// property type in the widget's own Type.ObjectType (or, for an object-list
// item, in that list's item ObjectType), and the property type holds the key
// and the value kind. Reading the key from the document's stored Type, the
// definition the value was written against, means nothing here is a list of
// widgets or keys; `describe page` resolves keys the same way
// (cmd_pages_describe_bykey.go).
//
// Measured on TestApp's Studio Pro-authored Administration.Account_Overview:
// every value of every kind stores Selection "None", so Selection is read only
// for a Selection-typed property; a primitive stores its value as text under
// PrimitiveValue whatever its type.

// widgetPropType is one property type of a stored pluggable widget: its key
// and its value kind ("Boolean", "Enumeration", "Expression", "Object", …).
type widgetPropType struct {
	Key  string
	Kind string
}

// rawWidgetObject is one item of an object-list property.
type rawWidgetObject struct {
	ID             string
	ParentObjectID string // the item whose object list holds this one; "" at the widget
	ListKey        string // the object-list property's key, e.g. "columns"
	Ordinal        int    // 0-based position in that list
	Props          map[string]string
	PropTexts      map[string]map[string]string
}

// widgetPropTypes reads the property types of a stored pluggable widget, those
// of its object lists' item types included, keyed by the property type's $ID
// (what a stored property's TypePointer holds). $IDs are unique within the
// unit, so one map serves the widget and every nested item.
func widgetPropTypes(w map[string]any) map[string]widgetPropType {
	typ, _ := w["Type"].(map[string]any)
	if typ == nil {
		return nil
	}
	out := map[string]widgetPropType{}
	var add func(objectType any)
	add = func(objectType any) {
		ot, ok := objectType.(map[string]any)
		if !ok {
			return
		}
		for _, pt := range getBsonArrayElements(ot["PropertyTypes"]) {
			m, ok := pt.(map[string]any)
			if !ok {
				continue
			}
			key := extractString(m["PropertyKey"])
			id := extractBsonID(m["$ID"])
			if key == "" || id == "" {
				continue
			}
			vt, _ := m["ValueType"].(map[string]any)
			out[id] = widgetPropType{Key: key, Kind: extractString(vt["Type"])}
			if vt != nil {
				add(vt["ObjectType"])
			}
		}
	}
	add(typ["ObjectType"])
	return out
}

// readWidgetProperties returns the settings a property bag (a widget's Object
// or an object-list item) holds, by key. Text templates are returned per
// language, to be resolved to the project's default language at insert time.
// A value that is unset, or of a kind that has no single text (a datasource, a
// widget slot, an object list, an icon, an image), is left out.
func readWidgetProperties(bag map[string]any, types map[string]widgetPropType) (props map[string]string, texts map[string]map[string]string) {
	for _, p := range getBsonArrayElements(bag["Properties"]) {
		pm, ok := p.(map[string]any)
		if !ok {
			continue
		}
		pt, ok := types[extractBsonID(pm["TypePointer"])]
		if !ok {
			continue
		}
		value, ok := pm["Value"].(map[string]any)
		if !ok {
			continue
		}
		var v string
		switch pt.Kind {
		case "Boolean", "Integer", "Decimal", "String", "Enumeration":
			v = extractString(value["PrimitiveValue"])
		case "Selection":
			v = extractString(value["Selection"])
		case "Expression":
			v = extractString(value["Expression"])
		case "Attribute":
			if ref, ok := value["AttributeRef"].(map[string]any); ok {
				v = extractString(ref["Attribute"])
			}
		case "Action":
			if a, ok := value["Action"].(map[string]any); ok {
				if t := extractString(a["$Type"]); t != "Forms$NoAction" {
					v = t
				}
			}
		case "TextTemplate":
			if tr := textTranslations(value["TextTemplate"]); len(tr) > 0 {
				if texts == nil {
					texts = map[string]map[string]string{}
				}
				texts[pt.Key] = tr
			}
			continue
		}
		if v == "" {
			continue
		}
		if props == nil {
			props = map[string]string{}
		}
		props[pt.Key] = v
	}
	return props, texts
}

// walkWidgetObjects returns every item of the object-list properties in bag,
// and of theirs, in stored order.
func walkWidgetObjects(bag map[string]any, types map[string]widgetPropType, parentObjectID string) []rawWidgetObject {
	var out []rawWidgetObject
	for _, p := range getBsonArrayElements(bag["Properties"]) {
		pm, ok := p.(map[string]any)
		if !ok {
			continue
		}
		value, ok := pm["Value"].(map[string]any)
		if !ok {
			continue
		}
		key := types[extractBsonID(pm["TypePointer"])].Key
		ordinal := 0
		for _, o := range getBsonArrayElements(value["Objects"]) {
			om, ok := o.(map[string]any)
			if !ok {
				continue
			}
			id := extractBsonID(om["$ID"])
			if id == "" {
				continue
			}
			props, texts := readWidgetProperties(om, types)
			out = append(out, rawWidgetObject{
				ID: id, ParentObjectID: parentObjectID, ListKey: key, Ordinal: ordinal,
				Props: props, PropTexts: texts,
			})
			ordinal++
			out = append(out, walkWidgetObjects(om, types, id)...)
		}
	}
	return out
}

// widgetPropertiesJSON is the Properties column: the settings as a JSON object
// with sorted keys, text templates in lang; "{}" when there are none. Always
// valid JSON: SQLite's json_extract raises "malformed JSON" on ” and fails
// the whole query, so a query over every widget would break on the first
// built-in one.
func widgetPropertiesJSON(props map[string]string, texts map[string]map[string]string, lang string) string {
	if len(props) == 0 && len(texts) == 0 {
		return "{}"
	}
	all := make(map[string]string, len(props)+len(texts))
	for k, v := range props {
		all[k] = v
	}
	for k, tr := range texts {
		if t := pickTranslation(tr, lang); t != "" {
			all[k] = t
		}
	}
	data, err := json.Marshal(all) // encoding/json sorts map keys
	if err != nil {
		return "{}"
	}
	return string(data)
}

// prepareWidgetObjectStmt prepares the widget_objects insert.
func (b *Builder) prepareWidgetObjectStmt() (*Stmt, error) {
	return b.tx.Prepare(`
		INSERT INTO widget_objects_data (Id, WidgetId, ParentObjectId, ListKey, Ordinal, Properties,
			ContainerId, ContainerQualifiedName, ContainerType, ModuleName, ProjectId, SnapshotId)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
}

// insertWidgetObjects writes the object-list items of one widget.
func (b *Builder) insertWidgetObjects(stmt *Stmt, w rawWidgetInfo, containerID, containerQN, containerType, moduleName, projectID, snapshotID string) error {
	for _, o := range w.Objects {
		if _, err := stmt.Exec(o.ID, w.ID, o.ParentObjectID, o.ListKey, o.Ordinal,
			widgetPropertiesJSON(o.Props, o.PropTexts, b.defaultLanguage()),
			containerID, containerQN, containerType, moduleName, projectID, snapshotID); err != nil {
			return fmt.Errorf("insert %s item of widget %s in %s: %w", o.ListKey, w.Name, containerQN, err)
		}
	}
	return nil
}
