// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// validateXPathFunctionNames reports (MDL091) a function XPath does not have in
// the XPath constraints that are not a retrieve's: a page data source, an access
// rule, a user task's targeting and an offline sync. The same allow-list as
// checkXPathFunctionNames — the slots share Mendix's XPath parser. Measured on
// mx check 11.17.0: a list view database source with
// `[Datum < addDays('[%CurrentDateTime%]', 1)]` and, under production security,
// an access rule `[Name = toLowerCase('X')]` are CE0161; the same slots with
// `year-from-dateTime(…)`, `ends-with(…)` and `string-length(…)` are clean.
// Targeting and offline sync were not measured separately.
//
// A retrieve is left to the microflow validator, which names its variable and
// enforces the rule at exec.
func validateXPathFunctionNames(prog *ast.Program) []linter.Violation {
	if prog == nil {
		return nil
	}
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		loc, where := xpathConstantLocation(stmt)
		severity := linter.SeverityError
		if _, _, excluded := excludedFlow(stmt); excluded {
			severity = linter.SeverityWarning
		}
		seen := map[string]bool{}
		walkXPathSlots(stmt, func(slot, xpath string) {
			if slot == "retrieve" {
				return
			}
			for _, fn := range xpathExpressionFunctionHits(xpath) {
				if seen[slot+"\x00"+fn] {
					continue
				}
				seen[slot+"\x00"+fn] = true
				out = append(out, linter.Violation{
					RuleID:     "MDL091",
					Severity:   severity,
					Location:   loc,
					Message:    xpathFunctionMessage(fmt.Sprintf("%s%s: the XPath constraint", slot, where), fn),
					Suggestion: xpathFunctionFix(fn, false),
				})
			}
		})
	}
	return out
}
