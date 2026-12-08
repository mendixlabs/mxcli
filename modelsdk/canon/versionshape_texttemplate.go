// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/version"
)

// nullTextTemplateSince is the first version known to accept a text-template
// widget value holding no template (TextTemplate: null). Studio Pro 11.13 stores
// one for every unset text template of a Data grid 2 column it hides (PedApp's
// Administration.Account_Overview: dynamicText, exportValue, tooltip), and the
// 10.24.24 nightly checks the grids mxcli writes that way.
//
// Mendix 9.24.46 does not: `mx check` stops with a NullReferenceException in
// WidgetValue.IsDefault, and `mx update-widgets` the same, so neither reports
// anything and neither can repair it (ako/mxcli#2928). With an empty
// Forms$ClientTemplate in the one null slot (the column's dynamicText) the same
// page checks with 0 errors. 9.x is the measured side; 10.0–10.23 is unmeasured
// and keeps the shape the writers build.
var nullTextTemplateSince = version.Version{Major: 10}

// textTemplateValueTypes returns, by its $ID, every property type of a custom
// widget whose value is a text template — the widget's own and those of its
// object lists.
func textTemplateValueTypes(widgetType any) map[string]bool {
	out := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case bson.D:
			if typ, _ := shapeString(x, "$Type"); typ == "CustomWidgets$WidgetPropertyType" {
				if vt, ok := shapeValue(x, "ValueType"); ok {
					if vd, ok := vt.(bson.D); ok {
						if t, _ := shapeString(vd, "Type"); t == "TextTemplate" {
							if id, ok := shapeValue(x, "$ID"); ok {
								out[idKey(id)] = true
							}
						}
					}
				}
			}
			for _, e := range x {
				walk(e.Value)
			}
		case bson.A:
			for _, el := range x {
				walk(el)
			}
		}
	}
	walk(widgetType)
	return out
}

// fillNullTextTemplates gives every text-template value of a custom widget that
// holds no template an empty Forms$ClientTemplate, the shape a version before
// nullTextTemplateSince can read. Its $IDs are derived from the value's, so the
// same widget is lowered to the same document on every write.
func (l *shapeLowering) fillNullTextTemplates(widget bson.D) {
	widgetType, _ := shapeValue(widget, "Type")
	textTypes := textTemplateValueTypes(widgetType)
	if len(textTypes) == 0 {
		return
	}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case bson.D:
			if typ, _ := shapeString(x, "$Type"); typ == "CustomWidgets$WidgetProperty" {
				ptr, _ := shapeValue(x, "TypePointer")
				if value, ok := shapeValue(x, "Value"); ok && textTypes[idKey(ptr)] {
					if vd, ok := value.(bson.D); ok {
						if i := shapeIndex(vd, "TextTemplate"); i >= 0 && vd[i].Value == nil {
							vd[i].Value = l.emptyClientTemplate(vd)
							l.changed = true
						}
					}
				}
			}
			for _, e := range x {
				walk(e.Value)
			}
		case bson.A:
			for _, el := range x {
				walk(el)
			}
		}
	}
	if object, ok := shapeValue(widget, "Object"); ok {
		walk(object)
	}
}

// emptyClientTemplate is the template a text-template value with no text holds:
// an empty Template and Fallback, no parameters.
func (l *shapeLowering) emptyClientTemplate(value bson.D) bson.D {
	text := func(key string) bson.D {
		return bson.D{
			{Key: "$ID", Value: l.derivedID(value, "TextTemplate/"+key)},
			{Key: "$Type", Value: "Texts$Text"},
			{Key: "Items", Value: bson.A{int32(3)}},
		}
	}
	return bson.D{
		{Key: "$ID", Value: l.derivedID(value, "TextTemplate")},
		{Key: "$Type", Value: "Forms$ClientTemplate"},
		{Key: "Fallback", Value: text("Fallback")},
		{Key: "Parameters", Value: bson.A{int32(2)}},
		{Key: "Template", Value: text("Template")},
	}
}

// idKey is an $ID or a pointer to one as a comparable string.
func idKey(v any) string {
	if b, ok := v.(bson.Binary); ok {
		return string(b.Data)
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
