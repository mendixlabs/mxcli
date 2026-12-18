// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"go.mongodb.org/mongo-driver/v2/bson"
)

// storedWidgetLabelKeys are the pluggable-widget properties Mendix 11.18 added
// for a widget's own label layout ("Label orientation" and "Label width" in
// Studio Pro, for widgets with the Label system property). MDL has no spelling
// for either.
var storedWidgetLabelKeys = []string{"LabelOrientation", "LabelWidth"}

// carryStoredWidgetLabels puts each stored pluggable widget's label layout back
// on the rebuilt widget of the same name and widget type, where the rebuild
// does not state it, so a rewrite does not reset what the author set in Studio
// Pro.
//
// Measured: mx convert from 11.17.0 to 11.18.0 gave every CustomWidget
// LabelOrientation "Inherit" and LabelWidth int64 3, and canon's property-set
// table fills those for a widget that has neither — right for a new widget,
// wrong for one an author changed. Pairing is by Name, which Mendix keeps
// unique on a page; a name the stored unit holds twice is skipped, and so is a
// stored widget of another widget type, whose settings were for the widget that
// was replaced. A stored unit without the keys (below 11.18) carries nothing,
// so an older project gains no key its metamodel lacks. The values are carried
// as stored (LabelWidth stays int64). Same reasoning as carryStoredPopupClose.
func carryStoredWidgetLabels(contents, stored []byte) []byte {
	if len(stored) == 0 {
		return contents
	}
	var storedDoc bson.D
	if err := bson.Unmarshal(stored, &storedDoc); err != nil {
		return contents
	}
	byName := map[string]bson.D{}
	ambiguous := map[string]bool{}
	walkCustomWidgets(storedDoc, func(w bson.D) {
		name := docString(w, "Name")
		if name == "" {
			return
		}
		if _, dup := byName[name]; dup {
			ambiguous[name] = true
		}
		byName[name] = w
	})
	if len(byName) == 0 {
		return contents
	}

	var doc bson.D
	if err := bson.Unmarshal(contents, &doc); err != nil {
		return contents
	}
	changed := false
	doc = mapCustomWidgets(doc, func(w bson.D) bson.D {
		name := docString(w, "Name")
		sw, ok := byName[name]
		if !ok || ambiguous[name] || widgetID(sw) != widgetID(w) {
			return w
		}
		for _, k := range storedWidgetLabelKeys {
			if docHasKey(w, k) {
				continue
			}
			for _, e := range sw {
				if e.Key == k {
					w = append(w, e)
					changed = true
				}
			}
		}
		return w
	})
	if !changed {
		return contents
	}
	out, err := bson.Marshal(doc)
	if err != nil {
		return contents
	}
	return out
}

func isCustomWidget(d bson.D) bool {
	return docString(d, "$Type") == "CustomWidgets$CustomWidget"
}

// walkCustomWidgets calls fn for every CustomWidget in d, at any depth.
func walkCustomWidgets(v any, fn func(bson.D)) {
	switch x := v.(type) {
	case bson.D:
		if isCustomWidget(x) {
			fn(x)
		}
		for _, e := range x {
			walkCustomWidgets(e.Value, fn)
		}
	case bson.A:
		for _, item := range x {
			walkCustomWidgets(item, fn)
		}
	}
}

// mapCustomWidgets rebuilds d with fn applied to every CustomWidget, at any
// depth; a widget's children are visited before the widget itself.
func mapCustomWidgets(d bson.D, fn func(bson.D) bson.D) bson.D {
	for i, e := range d {
		d[i].Value = mapCustomWidgetsValue(e.Value, fn)
	}
	if isCustomWidget(d) {
		return fn(d)
	}
	return d
}

func mapCustomWidgetsValue(v any, fn func(bson.D) bson.D) any {
	switch x := v.(type) {
	case bson.D:
		return mapCustomWidgets(x, fn)
	case bson.A:
		for i, item := range x {
			x[i] = mapCustomWidgetsValue(item, fn)
		}
		return x
	}
	return v
}

// widgetID is a CustomWidget's Type.WidgetId, "" when absent.
func widgetID(w bson.D) string {
	for _, e := range w {
		if e.Key == "Type" {
			if t, ok := e.Value.(bson.D); ok {
				return docString(t, "WidgetId")
			}
		}
	}
	return ""
}
