// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// visibilityContextRefs adds the members a page or snippet widget's visibility
// expression reads off its context object (`Visible: $currentObject/IsTruck`).
//
// The member walk resolves a variable only when the document declares its
// entity, and `$currentObject` is declared by no one: it is the object of the
// data container around the widget. So the read was never an edge, `impact`
// did not list it and SEC012 missed it, while mxbuild reports CE2729 for it —
// measured on 11.18.0, the one widget expression that it checks for read
// access (ako/mxcli#3357). A visibility expression cannot traverse an
// association, so the context entity is all it needs.
//
// The context is the entity of the nearest enclosing data source: a data
// view's or list view's DataSource, or the one data source of a pluggable
// widget (a data grid's columns, a gallery's items). A source whose entity is
// not stated here — a microflow, an unconfigured source, a pluggable widget
// with two — gives no context, and nothing under it is resolved: a wrong
// entity would be a CE2729 mxbuild does not report. A widget's own visibility
// is evaluated in the context around it, not in the one its data source opens.
func visibilityContextRefs(doc bson.D, idx *memberRefIndex, set *edgeSet) {
	var walk func(v any, ctx string)
	walk = func(v any, ctx string) {
		switch t := v.(type) {
		case bson.D:
			inner, opens := dataSourceContext(t, idx)
			for _, e := range t {
				if e.Key == "ConditionalVisibilitySettings" {
					visibilityExpressionRefs(e.Value, ctx, idx, set)
					continue
				}
				if opens {
					walk(e.Value, inner)
				} else {
					walk(e.Value, ctx)
				}
			}
		case bson.A:
			for _, x := range t {
				walk(x, ctx)
			}
		case []any:
			for _, x := range t {
				walk(x, ctx)
			}
		}
	}
	walk(doc, "")
}

// visibilityExpressionRefs scans one ConditionalVisibilitySettings' Expression
// with `$currentObject` typed as ctx.
func visibilityExpressionRefs(v any, ctx string, idx *memberRefIndex, set *edgeSet) {
	d, ok := v.(bson.D)
	if !ok || ctx == "" {
		return
	}
	expr := bsonString(d, "Expression")
	if !strings.Contains(expr, "$currentObject") {
		return
	}
	saved, had := idx.vars["currentObject"]
	if idx.vars == nil {
		idx.vars = map[string]string{}
	}
	idx.vars["currentObject"] = ctx
	scanPaths(expr, "", idx, func(targetType, name string) {
		kind := RefKindMember
		if targetType == RefObjectEnumerationValue || targetType == RefObjectEnumeration {
			kind = RefKindValue
		}
		set.add(targetType, name, kind)
	})
	if had {
		idx.vars["currentObject"] = saved
	} else {
		delete(idx.vars, "currentObject")
	}
}

// dataSourceContext reports whether the widget d opens a data context for what
// it contains, and its entity ("" when it opens one whose entity is unknown).
func dataSourceContext(d bson.D, idx *memberRefIndex) (string, bool) {
	switch bsonString(d, "$Type") {
	case "CustomWidgets$CustomWidget":
		obj, _ := bsonValue(d, "Object").(bson.D)
		var found []bson.D
		collectPluggableDataSources(obj, &found)
		if len(found) == 0 {
			return "", false
		}
		if len(found) > 1 {
			return "", true
		}
		return dataSourceEntity(found[0], idx), true
	case "CustomWidgets$WidgetValue":
		// Every value has a DataSource key, null on all but a data source
		// property's: the widget holding them decides (above).
		return "", false
	default:
		v, ok := keyValue(d, "DataSource")
		if !ok {
			return "", false
		}
		src, _ := v.(bson.D)
		return dataSourceEntity(src, idx), true
	}
}

// collectPluggableDataSources gathers the data sources of a pluggable widget's
// own properties, not those of widgets nested in it.
func collectPluggableDataSources(v any, out *[]bson.D) {
	switch t := v.(type) {
	case bson.D:
		for _, e := range t {
			switch e.Key {
			case "Widgets":
				continue
			case "DataSource":
				if src, ok := e.Value.(bson.D); ok {
					*out = append(*out, src)
				}
				continue
			}
			collectPluggableDataSources(e.Value, out)
		}
	case bson.A:
		for _, x := range t {
			collectPluggableDataSources(x, out)
		}
	case []any:
		for _, x := range t {
			collectPluggableDataSources(x, out)
		}
	}
}

// dataSourceEntity is the entity a data source's objects have: its EntityRef's
// entity (the last step's destination over associations), else the entity of
// the page or snippet parameter it shows.
func dataSourceEntity(src bson.D, idx *memberRefIndex) string {
	if src == nil {
		return ""
	}
	if ref, ok := bsonValue(src, "EntityRef").(bson.D); ok {
		switch bsonString(ref, "$Type") {
		case "DomainModels$DirectEntityRef":
			return knownEntity(bsonString(ref, "Entity"), idx)
		case "DomainModels$IndirectEntityRef":
			var last string
			if steps, ok := bsonValue(ref, "Steps").(bson.A); ok {
				for _, s := range steps {
					if sd, ok := s.(bson.D); ok {
						last = bsonString(sd, "DestinationEntity")
					}
				}
			}
			return knownEntity(last, idx)
		}
		return ""
	}
	if bsonString(src, "$Type") == "Forms$MicroflowSource" || bsonString(src, "$Type") == "Forms$NanoflowSource" {
		return ""
	}
	if sv, ok := bsonValue(src, "SourceVariable").(bson.D); ok {
		for _, k := range []string{"PageParameter", "SnippetParameter"} {
			if p := bsonString(sv, k); p != "" && bsonString(sv, "Widget") == "" && bsonString(sv, "SubKey") == "" {
				return knownEntity(idx.vars[p], idx)
			}
		}
	}
	return ""
}

func knownEntity(name string, idx *memberRefIndex) string {
	if name != "" && idx.entities[name] {
		return name
	}
	return ""
}

func keyValue(d bson.D, key string) (any, bool) {
	for _, e := range d {
		if e.Key == key {
			return e.Value, true
		}
	}
	return nil, false
}

func bsonValue(d bson.D, key string) any {
	v, _ := keyValue(d, key)
	return v
}

func bsonString(d bson.D, key string) string {
	s, _ := bsonValue(d, key).(string)
	return s
}
