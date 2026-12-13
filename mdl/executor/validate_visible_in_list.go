// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// visibleInListRule (MDL-WIDGET58) refuses a visibility or editability
// expression that is the attribute-condition form written as text:
//
//	set (Visible: '"Status" in (Running)') on txtRunning
//
// That is the line DESCRIBE prints for Studio Pro's "based on attribute value",
// pasted into quotes. A Mendix expression has no `in` operator, so it was stored
// as an expression and mxbuild reported CE0117 "Error(s) in expression."
// (ako/mxcli#3011, measured on 11.12.8) — after check and exec both passed.
// Written bare, `Visible: Status in (Running)` is the attribute condition itself.
//
// Only the leading `<attribute> in (` shape is judged; it needs no project.
const visibleInListRule = "MDL-WIDGET58"

var attributeInListText = regexp.MustCompile(`(?i)^\s*(?:"[^"]+"|\$?[A-Za-z_][\w.]*(?:\.(?:"[^"]+"|[A-Za-z_]\w*))*)\s+in\s*\(`)

// conditionExpressionKeys are the properties holding a visibility or
// editability condition as expression text.
var conditionExpressionKeys = []string{"Visible", "VisibleIf", "Editable", "EditableIf"}

func visibleInListViolations(props map[string]any, where string) []linter.Violation {
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []linter.Violation
	for _, key := range keys {
		isCondition := false
		for _, c := range conditionExpressionKeys {
			if strings.EqualFold(key, c) {
				isCondition = true
			}
		}
		s, ok := props[key].(string)
		if !isCondition || !ok {
			continue
		}
		text := s
		if content, isLiteral := mendixStringLiteral(s); isLiteral {
			text = content
		}
		if !attributeInListText.MatchString(text) {
			continue
		}
		prop := strings.TrimSuffix(key, "If")
		out = append(out, linter.Violation{
			RuleID:   visibleInListRule,
			Severity: linter.SeverityError,
			Message: fmt.Sprintf(
				"%s %s: %s is not a Mendix expression — an expression has no `in` operator, so it would be "+
					"stored as one and mxbuild reports CE0117 \"Error(s) in expression.\"",
				where, prop, strings.TrimSpace(s)),
			Suggestion: fmt.Sprintf(
				"for \"%s: based on attribute value\" write the condition bare, as DESCRIBE prints it: %s: %s; "+
					"or write an expression such as `$currentObject/Status = Module.Enum.Value`",
				strings.ToLower(prop), prop, strings.TrimSpace(text)),
		})
	}
	return out
}

// validateVisibleInListExpression is MDL-WIDGET58 for a widget a statement carries.
func validateVisibleInListExpression(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	if w == nil || len(w.Properties) == 0 {
		return nil
	}
	return visibleInListViolations(w.Properties, fmt.Sprintf("%s: widget `%s`", locationPrefix, w.Name))
}

// validateAlterSetVisibleInListExpression is MDL-WIDGET58 for ALTER PAGE … SET.
func validateAlterSetVisibleInListExpression(op *ast.SetPropertyOp, locationPrefix string) []linter.Violation {
	if op == nil {
		return nil
	}
	return visibleInListViolations(op.Properties, fmt.Sprintf("%s: set on `%s`", locationPrefix, op.Target.Name()))
}
