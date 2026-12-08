// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"bytes"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// REPLACE of a pluggable widget by one of the same widget type keeps what the
// statement does not state (mendixlabs/mxcli#1247) — the passthrough principle
// of ako/mxcli#830, at property granularity.
//
// A pluggable widget is rebuilt from its package TEMPLATE plus what MDL maps
// onto it, so a REPLACE wrote every property MDL has no word for at the
// template's value: measured on TestApp's Studio Pro-authored
// Rules.BusinessRule_NewEdit, adding `sort by Name asc` to comboBox1's data
// source also turned its stored Editable "Never" into "Always" and an
// expression property's PrimitiveValue "" into "false"; the reporter's
// translated placeholder (emptyOptionText) and readOnlyStyle were reset the
// same way. exec reported success, mx check stayed green.
//
// "What the statement states" is measured, not listed: the executor builds the
// stored widget as describe prints it (the BASELINE) next to the replacement.
// A property that comes out the same from both is one the statement did not
// change — the template filled it either way — so the stored value stays. A
// property that differs is the statement's, and its new value is grafted into
// the stored widget, its type pointers re-aimed at the stored Type by property
// key. The stored Type is kept whole, as #830 keeps it.
//
// Anything that cannot be matched up — a different widget package, a stated
// property the stored schema does not declare, a type pointer with no
// counterpart — leaves the plain replacement, which is what REPLACE did before.
//
// Kept whole, a stored Type older than the installed package wrote its CE0463
// back on every change (ako/mxcli#2759). When the statement changes the widget,
// reconcile (the executor's, which knows the installed packages) first brings
// the stored widget up to its package and the merge runs on that. A statement
// that changes nothing keeps the stored widget as it is.

// ReplacePluggableKeepingUnstated replaces the pluggable widget widgetRef names
// with replacement, keeping every stored property on which replacement and
// baseline agree. handled is false when the merge does not apply; the caller
// then replaces as usual.
//
// A merge that would keep content describe cannot show, bound to an entity the
// replacement no longer uses, is refused instead (StaleWidgetContentError,
// ako/mxcli#1563): handled is then true and nothing is written.
//
// reconcile, when not nil, brings a stale stored widget up to its installed
// package; it reports false when there is nothing to do.
func (m *Mutator) ReplacePluggableKeepingUnstated(widgetRef string, replacement, baseline pages.Widget, reconcile func(bson.D) (bson.D, bool)) (handled bool, err error) {
	result, merged, ok := m.mergePluggableReplace(widgetRef, replacement, baseline, reconcile)
	if !ok {
		return false, nil
	}
	if stale := staleLinkedContent(result.widget, merged); stale != nil {
		stale.Widget = widgetRef
		return true, stale
	}
	result.parentArr[result.index] = merged
	bsonnav.DSetArray(result.parentDoc, result.parentKey, result.parentArr)
	return true, nil
}

// CheckPluggableReplace is ReplacePluggableKeepingUnstated without the write:
// the refusal it would give, for `check` to report before exec runs.
func (m *Mutator) CheckPluggableReplace(widgetRef string, replacement, baseline pages.Widget, reconcile func(bson.D) (bson.D, bool)) error {
	result, merged, ok := m.mergePluggableReplace(widgetRef, replacement, baseline, reconcile)
	if !ok {
		return nil
	}
	if stale := staleLinkedContent(result.widget, merged); stale != nil {
		stale.Widget = widgetRef
		return stale
	}
	return nil
}

// mergePluggableReplace finds the stored pluggable widget and merges the
// replacement into it; ok is false when the merge does not apply.
func (m *Mutator) mergePluggableReplace(widgetRef string, replacement, baseline pages.Widget, reconcile func(bson.D) (bson.D, bool)) (*bsonWidgetResult, bson.D, bool) {
	if replacement == nil || baseline == nil {
		return nil, nil, false
	}
	result := m.widgetFinder(m.rawData, widgetRef)
	if result == nil || len(result.colPropKeys) > 0 {
		return nil, nil, false
	}
	if bsonnav.DGetString(result.widget, "$Type") != "CustomWidgets$CustomWidget" {
		return nil, nil, false
	}
	newDoc, baseDoc := m.deps.SerializeWidget(replacement), m.deps.SerializeWidget(baseline)
	merged, ok := mergeUnstatedPluggable(result.widget, newDoc, baseDoc)
	if !ok {
		return nil, nil, false
	}
	// Only a widget the statement changes is brought up to its package.
	if reconcile != nil && !sameIgnoringIdentity(merged, result.widget) {
		if current, ok := reconcile(result.widget); ok {
			if again, ok := mergeUnstatedPluggable(current, newDoc, baseDoc); ok {
				merged = again
			}
		}
	}
	return result, merged, true
}

// staleLinkedContent reports the widgets a merge keeps in a Widgets property
// while the data source that property is built for — its DataSourceProperty in
// the stored Type — now names another entity (ako/mxcli#1563).
//
// Content describe prints is always stated, so the merge only ever keeps
// content describe cannot print; that is the content this is about. An entity
// that cannot be read on either side reports nothing: the refusal is for what
// is provably bound to the wrong entity.
func staleLinkedContent(stored, merged bson.D) *backend.StaleWidgetContentError {
	storedProps, mergedProps := propertiesByKey(stored), propertiesByKey(merged)
	for _, pt := range bsonnav.DGetArrayElements(bsonnav.DGet(bsonnav.DGetDoc(bsonnav.DGetDoc(stored, "Type"), "ObjectType"), "PropertyTypes")) {
		ptd, ok := pt.(bson.D)
		if !ok {
			continue
		}
		vt := bsonnav.DGetDoc(ptd, "ValueType")
		key, linked := bsonnav.DGetString(ptd, "PropertyKey"), bsonnav.DGetString(vt, "DataSourceProperty")
		if bsonnav.DGetString(vt, "Type") != "Widgets" || linked == "" {
			continue
		}
		content := listElements(bsonnav.DGetDoc(storedProps[key], "Value"), "Widgets")
		if len(content) == 0 ||
			!sameIgnoringIdentity(bsonnav.DGet(bsonnav.DGetDoc(mergedProps[key], "Value"), "Widgets"),
				bsonnav.DGet(bsonnav.DGetDoc(storedProps[key], "Value"), "Widgets")) {
			continue // nothing to carry, or the statement's own content
		}
		was := dataSourceEntity(bsonnav.DGetDoc(storedProps[linked], "Value"))
		now := dataSourceEntity(bsonnav.DGetDoc(mergedProps[linked], "Value"))
		if was == "" || now == "" || strings.EqualFold(was, now) {
			continue
		}
		stale := &backend.StaleWidgetContentError{Property: key, DataSource: linked, StoredEntity: was, NewEntity: now}
		for _, w := range content {
			wd, _ := w.(bson.D)
			stale.Widgets = append(stale.Widgets, bsonnav.DGetString(wd, "Name"))
			stale.WidgetTypes = append(stale.WidgetTypes, bsonnav.DGetString(wd, "$Type"))
		}
		return stale
	}
	return nil
}

// dataSourceEntity is the entity a DataSource-typed WidgetValue's source
// names, "" when it names none this can read.
func dataSourceEntity(value bson.D) string {
	ref := bsonnav.DGetDoc(bsonnav.DGetDoc(value, "DataSource"), "EntityRef")
	if e := bsonnav.DGetString(ref, "Entity"); e != "" {
		return e
	}
	// An IndirectEntityRef: the entity the last step arrives at.
	steps := bsonnav.DGetArrayElements(bsonnav.DGet(ref, "Steps"))
	if len(steps) > 0 {
		if last, ok := steps[len(steps)-1].(bson.D); ok {
			return bsonnav.DGetString(last, "DestinationEntity")
		}
	}
	return ""
}

// mergeUnstatedPluggable returns stored with the replacement's stated changes
// applied, or false when the three cannot be lined up.
func mergeUnstatedPluggable(stored, replacement, baseline bson.D) (bson.D, bool) {
	if stored == nil || replacement == nil || baseline == nil {
		return nil, false
	}
	id := pluggableWidgetID(stored)
	if id == "" || pluggableWidgetID(replacement) != id || pluggableWidgetID(baseline) != id {
		return nil, false
	}
	out := cloneDoc(stored)

	// The widget's own fields (name, label, editability, appearance, …).
	for _, e := range replacement {
		switch e.Key {
		case "$ID", "$Type", "Type", "Object":
			continue
		}
		if sameIgnoringIdentity(e.Value, bsonnav.DGet(baseline, e.Key)) {
			if _, has := docField(out, e.Key); has {
				continue
			}
		}
		if !bsonnav.DSet(out, e.Key, e.Value) {
			out = append(out, bson.E{Key: e.Key, Value: e.Value})
		}
	}

	// The widget's properties, by the path of their property type — which
	// names a nested object's properties (a DataGrid 2 column's) as well.
	m := pluggableMerge{
		newPaths:    typeIDPaths(bsonnav.DGetDoc(replacement, "Type")),
		basePaths:   typeIDPaths(bsonnav.DGetDoc(baseline, "Type")),
		storedPaths: typeIDPaths(bsonnav.DGetDoc(out, "Type")),
	}
	m.storedIDs = invertPaths(m.storedPaths)
	storedObj := bsonnav.DGetDoc(out, "Object")
	merged, ok := m.mergeObject(storedObj, bsonnav.DGetDoc(replacement, "Object"), bsonnav.DGetDoc(baseline, "Object"))
	if !ok {
		return nil, false
	}
	bsonnav.DSet(out, "Object", merged)
	return out, true
}

// pluggableMerge carries the three Types' ID→path maps through a merge.
type pluggableMerge struct {
	newPaths, basePaths, storedPaths map[string]string
	storedIDs                        map[string]string
}

// propertiesByPath indexes a WidgetObject's properties by their TypePointer's
// path in the Type paths names. The documents are the ones inside obj.
func propertiesByPath(obj bson.D, paths map[string]string) map[string]bson.D {
	out := map[string]bson.D{}
	for _, p := range bsonnav.DGetArrayElements(bsonnav.DGet(obj, "Properties")) {
		d, ok := p.(bson.D)
		if !ok {
			continue
		}
		if path := paths[idKey(bsonnav.DGet(d, "TypePointer"))]; path != "" {
			out[path] = d
		}
	}
	return out
}

// mergeObject returns stored (a WidgetObject) with every property on which
// replacement and baseline differ taken from replacement, and every other
// property kept as stored.
func (m pluggableMerge) mergeObject(stored, replacement, baseline bson.D) (bson.D, bool) {
	if stored == nil || replacement == nil {
		return nil, false
	}
	out := cloneDoc(stored)
	newProps := propertiesByPath(replacement, m.newPaths)
	baseProps := propertiesByPath(baseline, m.basePaths)
	storedProps := propertiesByPath(out, m.storedPaths)
	if len(newProps) == 0 || len(storedProps) == 0 {
		return nil, false
	}
	for path, np := range newProps {
		newValue := bsonnav.DGetDoc(np, "Value")
		var baseValue bson.D
		if bp, ok := baseProps[path]; ok {
			baseValue = bsonnav.DGetDoc(bp, "Value")
			if sameIgnoringIdentity(newValue, baseValue) {
				continue // not the statement's: the stored value stays
			}
		}
		sp, ok := storedProps[path]
		if !ok {
			return nil, false
		}
		merged, ok := m.mergeValue(bsonnav.DGetDoc(sp, "Value"), newValue, baseValue)
		if !ok {
			return nil, false
		}
		bsonnav.DSet(sp, "Value", merged)
	}
	return out, true
}

// mergeValue is one property's new value. When the property is an object
// list (a DataGrid 2's columns) whose objects line up one for one with the
// baseline's, and nothing outside the list changed, each object is merged in
// turn, so changing one column's caption keeps every other column — and the
// changed column's unstated properties — as stored. Otherwise the
// statement's value is grafted whole, re-aimed at the stored Type.
func (m pluggableMerge) mergeValue(stored, replacement, baseline bson.D) (any, bool) {
	newObjs := listElements(replacement, "Objects")
	baseObjs := listElements(baseline, "Objects")
	storedObjs := listElements(stored, "Objects")
	if len(newObjs) > 0 && len(newObjs) == len(baseObjs) && len(newObjs) == len(storedObjs) &&
		sameIgnoringIdentity(withoutField(replacement, "Objects"), withoutField(baseline, "Objects")) {
		out := cloneDoc(stored)
		objs := bson.A{}
		if raw := bsonnav.ToBsonA(bsonnav.DGet(out, "Objects")); len(raw) > 0 && isListMarker(raw[0]) {
			objs = append(objs, raw[0])
		}
		for i := range newObjs {
			nd, ok1 := newObjs[i].(bson.D)
			bd, ok2 := baseObjs[i].(bson.D)
			sd, ok3 := storedObjs[i].(bson.D)
			if !ok1 || !ok2 || !ok3 {
				return nil, false
			}
			merged, ok := m.mergeObject(sd, nd, bd)
			if !ok {
				return nil, false
			}
			objs = append(objs, merged)
		}
		bsonnav.DSet(out, "Objects", objs)
		return out, true
	}
	return remapTypePointers(replacement, m.newPaths, m.storedIDs)
}

// listElements is a list field's elements without the list marker.
func listElements(d bson.D, key string) []any {
	if d == nil {
		return nil
	}
	return bsonnav.DGetArrayElements(bsonnav.DGet(d, key))
}

// withoutField is d without one field, for comparing the rest of it.
func withoutField(d bson.D, key string) bson.D {
	out := make(bson.D, 0, len(d))
	for _, e := range d {
		if e.Key != key {
			out = append(out, e)
		}
	}
	return out
}

func pluggableWidgetID(w bson.D) string {
	return bsonnav.DGetString(bsonnav.DGetDoc(w, "Type"), "WidgetId")
}

func docField(d bson.D, key string) (any, bool) {
	for _, e := range d {
		if e.Key == key {
			return e.Value, true
		}
	}
	return nil, false
}

// propertiesByKey indexes a pluggable widget's Object properties by their
// PropertyKey, read through the widget's own Type. The returned documents are
// the ones inside w, so setting a field on one changes w.
func propertiesByKey(w bson.D) map[string]bson.D {
	keyByID := map[string]string{}
	for _, pt := range bsonnav.DGetArrayElements(bsonnav.DGet(bsonnav.DGetDoc(bsonnav.DGetDoc(w, "Type"), "ObjectType"), "PropertyTypes")) {
		if d, ok := pt.(bson.D); ok {
			keyByID[idKey(bsonnav.DGet(d, "$ID"))] = bsonnav.DGetString(d, "PropertyKey")
		}
	}
	obj := bsonnav.DGetDoc(w, "Object")
	if obj == nil || len(keyByID) == 0 {
		return nil
	}
	out := map[string]bson.D{}
	for _, p := range bsonnav.DGetArrayElements(bsonnav.DGet(obj, "Properties")) {
		d, ok := p.(bson.D)
		if !ok {
			continue
		}
		if key := keyByID[idKey(bsonnav.DGet(d, "TypePointer"))]; key != "" {
			out[key] = d
		}
	}
	return out
}

// typeIDPaths maps every element ID in a widget Type to a path that names it
// independently of IDs: the chain of field names, with list elements named by
// their PropertyKey (or Key, or position).
func typeIDPaths(typ bson.D) map[string]string {
	out := map[string]string{}
	var walk func(d bson.D, path string)
	walk = func(d bson.D, path string) {
		if id := idKey(bsonnav.DGet(d, "$ID")); id != "" {
			out[id] = path
		}
		for _, e := range d {
			switch v := e.Value.(type) {
			case bson.D:
				walk(v, path+"/"+e.Key)
			case bson.A:
				for i, el := range v {
					ed, ok := el.(bson.D)
					if !ok {
						continue
					}
					name := bsonnav.DGetString(ed, "PropertyKey")
					if name == "" {
						name = bsonnav.DGetString(ed, "Key")
					}
					if name == "" {
						name = "#" + strconv.Itoa(i)
					}
					walk(ed, path+"/"+e.Key+"["+name+"]")
				}
			}
		}
	}
	walk(typ, "")
	return out
}

// invertPaths turns ID→path into path→stored ID value.
func invertPaths(byID map[string]string) map[string]string {
	out := make(map[string]string, len(byID))
	for id, p := range byID {
		out[p] = id
	}
	return out
}

// remapTypePointers deep-copies v with every TypePointer re-aimed from the
// replacement's Type to the stored one, by path. false when one has no
// counterpart.
func remapTypePointers(v any, newPaths, storedIDs map[string]string) (any, bool) {
	switch x := v.(type) {
	case bson.D:
		// A pluggable widget nested in the value (a column's filter) carries
		// its own Type, and its pointers aim into that; they stay as built.
		if bsonnav.DGetString(x, "$Type") == "CustomWidgets$CustomWidget" {
			return cloneDoc(x), true
		}
		out := make(bson.D, 0, len(x))
		for _, e := range x {
			if e.Key == "TypePointer" {
				if id := idKey(e.Value); id != "" {
					path, ok := newPaths[id]
					if !ok {
						return nil, false
					}
					stored, ok := storedIDs[path]
					if !ok {
						return nil, false
					}
					out = append(out, bson.E{Key: e.Key, Value: idValue(stored, e.Value)})
					continue
				}
			}
			nv, ok := remapTypePointers(e.Value, newPaths, storedIDs)
			if !ok {
				return nil, false
			}
			out = append(out, bson.E{Key: e.Key, Value: nv})
		}
		return out, true
	case bson.A:
		out := make(bson.A, 0, len(x))
		for _, el := range x {
			nv, ok := remapTypePointers(el, newPaths, storedIDs)
			if !ok {
				return nil, false
			}
			out = append(out, nv)
		}
		return out, true
	}
	return v, true
}

// idKey renders an element ID — binary as stored, or a string — as a map key.
func idKey(v any) string {
	switch x := v.(type) {
	case bson.Binary:
		return "b:" + string(x.Data)
	case []byte:
		return "b:" + string(x)
	case string:
		return "s:" + x
	}
	return ""
}

// idValue turns a key from idKey back into the stored representation, in the
// shape like (the pointer it replaces).
func idValue(key string, like any) any {
	switch key[:2] {
	case "b:":
		data := []byte(key[2:])
		if b, ok := like.(bson.Binary); ok {
			return bson.Binary{Subtype: b.Subtype, Data: data}
		}
		return bson.Binary{Data: data}
	default:
		return key[2:]
	}
}

// sameIgnoringIdentity compares two values with every $ID and TypePointer
// left out: two builds of the same widget mint different IDs for the same
// content.
func sameIgnoringIdentity(a, b any) bool {
	ea, errA := bson.Marshal(bson.D{{Key: "v", Value: stripIdentity(a)}})
	eb, errB := bson.Marshal(bson.D{{Key: "v", Value: stripIdentity(b)}})
	return errA == nil && errB == nil && bytes.Equal(ea, eb)
}

func stripIdentity(v any) any {
	switch x := v.(type) {
	case bson.D:
		out := make(bson.D, 0, len(x))
		for _, e := range x {
			if e.Key == "$ID" || e.Key == "TypePointer" {
				continue
			}
			out = append(out, bson.E{Key: e.Key, Value: stripIdentity(e.Value)})
		}
		return out
	case bson.A:
		out := make(bson.A, 0, len(x))
		for _, el := range x {
			out = append(out, stripIdentity(el))
		}
		return out
	}
	return v
}

// cloneDoc deep-copies a document through its encoding.
func cloneDoc(d bson.D) bson.D {
	raw, err := bson.Marshal(d)
	if err != nil {
		return d
	}
	var out bson.D
	if err := bson.Unmarshal(raw, &out); err != nil {
		return d
	}
	return out
}
