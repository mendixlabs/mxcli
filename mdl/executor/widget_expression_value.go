// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// A pluggable widget property's schema kind decides what its value means, and
// only the executor knows that kind. The grammar reads a bare Mendix expression
// in two ways: `$currentObject/ColorHex` matches the variable-led data source
// form, and anything longer (`if … then … else`, `$a/B + 'x'`) the expression
// form. Both used to reach an Expression-typed property as a non-string, and
// every reader stringified it to "" — so `dynamicBarColor: $currentObject/ColorHex`
// checked clean, executed clean, and wrote an empty expression: the chart drew
// its default colours and DESCRIBE showed nothing.
//
// scalarPropertyText is the one place those values are turned into the text a
// scalar operation stores: an Expression property takes the expression's source
// text, and every other scalar kind refuses it — an error, never an empty value.

// scalarOperations are the engine operations whose value is a single piece of
// text. Datasource, action, widgets and the list operations read their own
// shapes and never pass through here.
var scalarOperations = map[string]bool{
	"expression":   true,
	"texttemplate": true,
	"primitive":    true,
	"attribute":    true,
	"image":        true,
	"selection":    true,
}

// operationForValueType maps a template's ValueType onto the engine operation
// that writes it, for the scalar kinds only ("" for every other kind).
func operationForValueType(valueType string) string {
	switch valueType {
	case "Expression":
		return "expression"
	case "TextTemplate":
		return "texttemplate"
	case "Attribute":
		return "attribute"
	case "String", "Integer", "Decimal", "Boolean", "Enumeration":
		return "primitive"
	}
	return ""
}

// scalarPropertyText returns the text property key of w stores under operation
// op, for the authored value raw. A value that is an expression — written as one
// (*ast.WidgetExpressionV3) or parsed as a variable-led data source whose source
// text the visitor kept — is the expression's text for an Expression property
// and an error for every other scalar kind.
func scalarPropertyText(w *ast.WidgetV3, key string, raw any, op string) (string, error) {
	if !scalarOperations[op] {
		return stringifyAny(raw), nil
	}
	switch v := raw.(type) {
	case []string:
		// `placeholder: [$currentObject/Name]` parses as propertyValueV3's
		// array alternative. An Expression property holds one expression, and
		// the list has lost the expression's whitespace, so there is nothing
		// to store as written: stringified it was "", and the template's
		// default was written in its place with no diagnostic (ako/mxcli#2809).
		// check reports the same spelling as MDL-WIDGET32.
		if op == "expression" && len(v) > 0 {
			return "", bracketedExpressionError(w, key, v)
		}
	case *ast.WidgetExpressionV3:
		if op == "expression" {
			return v.Text, nil
		}
		if text, ok := parameterAttributeValue(v); ok && op == "attribute" {
			return text, nil // `$Param.Attr`, not an expression
		}
		if path, ok := associationAttributePathText(v.Text); ok && op == "attribute" {
			// `Assoc/Attr`, read over associations from the context object —
			// the spelling describe prints and alter page set takes
			// (ako/mxcli#2283, #2295); the engine resolves or refuses it.
			return path, nil
		}
		return "", expressionInScalarPropertyError(w, key, op, v.Text)
	case *ast.DataSourceV3:
		// `$Name/Assoc/Attr` parses as a data source; on an attribute property
		// it is a rooted attribute path, resolved by the engine (ako/mxcli#2107).
		if root, path, rooted := rootedAttributeValue(v); rooted && op == "attribute" {
			return "$" + root + "/" + path, nil
		}
		src, hasSrc := w.ExpressionSource(key)
		if op == "expression" && hasSrc {
			return src, nil
		}
		if !hasSrc {
			src = formatDataSourceV3(v)
		}
		if op == "expression" {
			return "", fmt.Errorf("widget `%s` property `%s` takes an expression, not the data source %s",
				widgetLabelForError(w), key, src)
		}
		return "", expressionInScalarPropertyError(w, key, op, src)
	}
	return stringifyAny(raw), nil
}

// associationAttributePathText reports whether text — a generic property's
// value that parsed as an expression, identifier quotes already stripped — is
// an attribute path over associations, `Assoc/…/Attr` (each segment a name,
// module-qualified or not), optionally read from `$currentObject/`; path is it
// with the spaces around each `/` removed. Unquoted, it parses as a division.
func associationAttributePathText(text string) (path string, ok bool) {
	segs := strings.Split(strings.TrimSpace(text), "/")
	if len(segs) < 2 {
		return "", false
	}
	for i, seg := range segs {
		seg = strings.TrimSpace(seg)
		segs[i] = seg
		if i == 0 && seg == "$currentObject" {
			continue
		}
		if !attributePathSegmentRe.MatchString(seg) {
			return "", false
		}
	}
	if segs[0] == "$currentObject" && len(segs) < 3 {
		return "", false // `$currentObject/Attr` is no path over an association
	}
	return strings.Join(segs, "/"), true
}

// attributePathSegmentRe is one segment of an attribute path: a name, or a
// module-qualified one.
var attributePathSegmentRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)?$`)

// bracketedExpressionError refuses an Expression property written as a
// bracketed list (MDL-WIDGET32).
func bracketedExpressionError(w *ast.WidgetV3, key string, items []string) error {
	return fmt.Errorf("widget `%s` property `%s` holds one Mendix expression, but is written as a bracketed list [%s] — "+
		"write the expression itself, without brackets (MDL-WIDGET32)",
		widgetLabelForError(w), key, strings.Join(items, ", "))
}

func expressionInScalarPropertyError(w *ast.WidgetV3, key, op, text string) error {
	return fmt.Errorf("widget `%s` property `%s` is a %s property and cannot hold the expression %s — "+
		"only an Expression-typed property takes one (MDL-WIDGET42)",
		widgetLabelForError(w), key, operationNoun(op), text)
}

func operationNoun(op string) string {
	switch op {
	case "texttemplate":
		return "text template"
	case "primitive":
		return "plain-value"
	}
	return op
}

func widgetLabelForError(w *ast.WidgetV3) string {
	if w == nil {
		return ""
	}
	if w.Name != "" {
		return w.Name
	}
	return strings.ToLower(w.Type)
}

func isAssociationAttributePath(text string) bool {
	_, ok := associationAttributePathText(text)
	return ok
}
