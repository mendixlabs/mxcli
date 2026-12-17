// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// validateWidgetExpressionValues is MDL-WIDGET42: a generic property written as
// an expression whose schema kind does not take one.
//
// The visitor keeps every expression a generic key is given — as an
// *ast.WidgetExpressionV3, or, for the bare `$var/Attr` spelling that parses as a
// data source, as that data source plus its source text — because only the
// widget's schema says whether the key is Expression-typed (widget_expression_value.go).
// This is the check-time half of that decision, so that `caption: $a + 'x'` on a
// text-template property is refused before exec rather than written empty.
//
// item is the object-list mapping when w is an item (a chart series, an HTML
// element attribute), nil for a widget; def is w's own definition, nil for a
// built-in widget or an item.
func validateWidgetExpressionValues(w *ast.WidgetV3, def *WidgetDefinition, item *ObjectListMapping,
	isObjectListItem bool, locationPrefix string) []linter.Violation {
	return validateWidgetExpressionValuesIn(w, def, item, isObjectListItem, nil, locationPrefix)
}

// validateWidgetExpressionValuesIn is validateWidgetExpressionValues for a
// widget that may have an embedded schema (embeddedSchemaFor), which stands in
// for the definition a check without a project does not have: the kind it
// declares for a key decides, and a key it does not declare is left to
// MDL-WIDGET07 rather than called a plain-value property.
func validateWidgetExpressionValuesIn(w *ast.WidgetV3, def *WidgetDefinition, item *ObjectListMapping,
	isObjectListItem bool, schema *embeddedWidgetSchema, locationPrefix string) []linter.Violation {
	if w == nil || len(w.Properties) == 0 {
		return nil
	}
	keys := make([]string, 0, len(w.Properties))
	for k := range w.Properties {
		keys = append(keys, k)
	}
	sort.Strings(keys) // deterministic report order

	var out []linter.Violation
	for _, key := range keys {
		var text string
		isExpr := false
		var list []string
		switch v := w.Properties[key].(type) {
		case []string:
			if len(v) == 0 {
				continue // `[]` is MDL-WIDGET27's
			}
			list = v
		case *ast.WidgetExpressionV3:
			text, isExpr = v.Text, true
		case *ast.DataSourceV3:
			src, ok := w.ExpressionSource(key)
			if !ok {
				continue
			}
			text = src
			// `$Name/Assoc/Attr` parses as a data source; on an attribute
			// property it is a rooted attribute path (ako/mxcli#2107).
			if root, path, rooted := rootedAttributeValue(v); rooted {
				text, isExpr = "$"+root+"/"+path, true
			}
		default:
			continue
		}
		op, known := expressionValueOperation(key, def, item)
		if !known && item == nil {
			if def == nil {
				op, known = schema.operation(key)
			} else {
				// A key the definition knows but does not map — a combo box's
				// `emptyOptionText` — is written by the explicit-property pass
				// with the kind its template declares, and a kind other than
				// Expression refuses the expression at exec. Decide it here
				// from the same template (mendixlabs/mxcli#1586).
				op, known = loadEmbeddedSchema(def.WidgetID, "").operation(key)
			}
		}
		if list != nil {
			// An Expression property written in brackets parses as a list, and
			// the writer has no list to store: exec used to write the template
			// default in its place (ako/mxcli#2809). The same spelling on
			// DynamicClasses is MDL-WIDGET32 already (validateExpressionPropertyLists).
			if op == "expression" && !isListValuedExpressionProp(key) {
				out = append(out, bracketedExpressionViolation(w, key, locationPrefix))
			}
			continue
		}
		switch {
		case op == "expression":
			continue
		case isExpr && isNamedObjectAttributeText(text) && (op == "attribute" || !known):
			// `$Param.Attr` reads an attribute of a page or snippet parameter
			// (mendixlabs/mxcli#1591); exec resolves the parameter. It is no
			// Mendix expression (that is `$Param/Attr`), so a key whose kind is
			// out of sight — no project, no schema — is not refused as one.
			continue
		case isExpr && op == "attribute" && isAssociationAttributePath(text):
			// `Assoc/Attr` over associations from the context object
			// (ako/mxcli#2295); exec resolves or refuses the path.
			continue
		case op == "image" && isImageObjectVariable(text):
			// `Image: $currentObject` binds the object in context (#1476).
			continue
		case op == "file" && isImageObjectVariable(text):
			// So does a file property's `file: $currentObject` (#3106).
			continue
		case isExpr && !known && (def != nil || item != nil || schema != nil):
			// A key the definition does not map: MDL-WIDGET01 (unknown) or
			// MDL-WIDGET06 (known, unmapped) already speaks for it, and the
			// builder resolves its kind from the template.
			continue
		case isExpr && !known && isObjectListItem:
			continue // an item of a list whose mapping is out of sight
		case !isExpr && !scalarOperations[op]:
			// `$var/Assoc` in a datasource or action slot is exactly that.
			continue
		}
		kind := "a plain-value property"
		if op != "" {
			kind = "a " + operationNoun(op) + " property"
		}
		out = append(out, linter.Violation{
			RuleID:   "MDL-WIDGET42",
			Severity: linter.SeverityError,
			Message: fmt.Sprintf(
				"%s: widget `%s` property `%s` is %s and cannot hold the expression %s — "+
					"only an Expression-typed property of a pluggable widget takes one",
				locationPrefix, widgetLabelForError(w), key, kind, text),
			Suggestion: "Write a plain value here, or set the expression on an Expression property " +
				"(`mxcli widget describe <widget> -p app.mpr` lists each property's type).",
		})
	}
	return out
}

// expressionValueOperation is the engine operation the definition gives key —
// the object-list item's mapping when item is set, the widget's own (and its
// modes') mappings otherwise. known is false when nothing maps the key.
func expressionValueOperation(key string, def *WidgetDefinition, item *ObjectListMapping) (string, bool) {
	matches := func(propertyKey, source string, aliases []string) bool {
		if strings.EqualFold(propertyKey, key) || (source != "" && strings.EqualFold(source, key)) {
			return true
		}
		for _, a := range aliases {
			if strings.EqualFold(a, key) {
				return true
			}
		}
		return false
	}
	if item != nil {
		for _, ip := range item.ItemProperties {
			if matches(ip.PropertyKey, ip.Source, ip.MdlAliases) {
				return ip.Operation, true
			}
		}
		return "", false
	}
	if def == nil {
		return "", false
	}
	mappings := append([]PropertyMapping(nil), def.PropertyMappings...)
	for _, m := range def.Modes {
		mappings = append(mappings, m.PropertyMappings...)
	}
	for _, m := range mappings {
		if matches(m.PropertyKey, m.Source, m.MdlAliases) {
			return m.Operation, true
		}
	}
	return "", false
}
