// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// validateTemplateParamKinds is MDL-TEMPLATE03 on a page: a text-template
// parameter (ContentParams, CaptionParams, a pluggable widget's `<name>Params`)
// stored as an expression whose kind is known and is not String.
//
// The microflow half of the rule already refused `log … with ({1} = 42)`; the
// page half did not, so `{1} = floor(daysBetween(…))` on a dynamic text passed
// check and exec and mx check answered CE0117 "Error(s) in expression." at the
// text (ako/mxcli#3189, upstream mendixlabs/mxcli#2219). toString(…) around the
// same value builds.
//
// Only the expression form is judged. A parameter bound to an attribute
// (`{1} = DueDate`, `$Order.Total`) is an attribute reference, which the runtime
// formats by the attribute's type — any type is fine there (#823). And only a
// kind the text states is refused: a literal, an operator, a built-in's result.
// A variable path (`$Order/Total`) types nothing without the catalog and passes.
func validateTemplateParamKinds(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	if w == nil || len(w.Properties) == 0 {
		return nil
	}
	return templateParamKindViolations(w.Properties, locationPrefix+": "+widgetLabel(w.Name, w.Type))
}

// validateAlterSetTemplateParamKinds is the same rule on `alter page … set
// (ContentParams: …) on <widget>`, which writes the parameters through the
// builder CREATE PAGE uses.
func validateAlterSetTemplateParamKinds(op *ast.SetPropertyOp, locationPrefix string) []linter.Violation {
	if op == nil || len(op.Properties) == 0 {
		return nil
	}
	return templateParamKindViolations(op.Properties, fmt.Sprintf("%s: set on `%s`", locationPrefix, op.Target.Name()))
}

func templateParamKindViolations(props map[string]any, subject string) []linter.Violation {
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []linter.Violation
	for _, key := range keys {
		if !strings.HasSuffix(key, "Params") {
			continue
		}
		params, ok := props[key].([]ast.ParamAssignmentV3)
		if !ok {
			continue
		}
		for _, p := range params {
			src, ok := p.Value.(string)
			if !ok {
				continue
			}
			src = strings.TrimSpace(src)
			if src == "" || !isTemplateExpression(src) {
				continue
			}
			kind := exprcheck.InferSourceKind(src, nil)
			switch kind {
			case exprcheck.KindUnknown, exprcheck.KindString:
				continue
			}
			convert := fmt.Sprintf("toString(%s)", src)
			if kind == exprcheck.KindEnumeration {
				convert = fmt.Sprintf("getCaption(%s)", src)
			}
			out = append(out, linter.Violation{
				RuleID:   templateArgumentStringRule,
				Severity: linter.SeverityError,
				Message: fmt.Sprintf(
					"%s `%s` {%d} = %s is %s, not a String — a text-template parameter's expression must "+
						"return a String, and the build refuses it with CE0117 \"Error(s) in expression.\"; convert it with %s",
					subject, key, p.Index, src, exprcheck.KindName(kind), convert),
				Suggestion: fmt.Sprintf("Write {%d} = %s, or formatDecimal/formatDateTime for a formatted value.",
					p.Index, convert),
			})
		}
	}
	return out
}
