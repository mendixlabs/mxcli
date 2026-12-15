// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// builtinTextTemplateKeys are the built-in widgets' text-template properties,
// by widget keyword, with the property that fills their placeholders.
var builtinTextTemplateKeys = map[string][2]string{
	"dynamictext":  {"Content", "ContentParams"},
	"text":         {"Content", "ContentParams"},
	"statictext":   {"Content", "ContentParams"},
	"title":        {"Content", "ContentParams"},
	"label":        {"Content", "ContentParams"},
	"button":       {"Caption", "CaptionParams"},
	"actionbutton": {"Caption", "CaptionParams"},
	"linkbutton":   {"Caption", "CaptionParams"},
}

// validateBarePathWidgetText is MDL-WIDGET42 for a built-in widget's text
// written as a bare attribute path: `content: $currentObject/Name` on a dynamic
// text, `caption: $currentObject/Name` on a button. The text is a template, not
// an expression, and a path there was stored as an empty text — a blank text
// and a blank button at runtime, with check, exec and mx check all quiet
// (ako/mxcli#3107, upstream mendixlabs/mxcli#2163). Any other expression in the
// same place is refused by validateWidgetExpressionValues; the bare path parses
// as a data source and got past it.
func validateBarePathWidgetText(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	if w == nil {
		return nil
	}
	keys, ok := builtinTextTemplateKeys[strings.ToLower(w.Type)]
	if !ok {
		return nil
	}
	key, paramsKey := keys[0], keys[1]
	raw, ok := lookupPropCI(w, key)
	if !ok {
		return nil
	}
	if _, isDS := raw.(*ast.DataSourceV3); !isDS {
		return nil
	}
	src, ok := w.ExpressionSource(key)
	if !ok || !strings.HasPrefix(src, "$") {
		return nil
	}
	attr := src
	if i := strings.Index(src, "/"); i >= 0 && strings.HasPrefix(src, "$currentObject/") {
		attr = src[i+1:]
	}
	lower := strings.ToLower(key)
	return []linter.Violation{{
		RuleID:   "MDL-WIDGET42",
		Severity: linter.SeverityError,
		Message: fmt.Sprintf(
			"%s: widget `%s` property `%s` is a text template and cannot hold the attribute path %s — "+
				"it would be stored as an empty text. Write `%s: '{1}', %s: ({1} = %s)`",
			locationPrefix, widgetLabelForError(w), lower, src, lower, strings.ToLower(paramsKey), attr),
		Suggestion: fmt.Sprintf("Fill a placeholder: %s: '{1}', %s: ({1} = %s)", lower, strings.ToLower(paramsKey), attr),
	}}
}
