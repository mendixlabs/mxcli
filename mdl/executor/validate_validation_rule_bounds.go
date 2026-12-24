// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// MDL142 — a range validation rule whose bound the attribute's type cannot hold.
//
// Measured on MxBuild 11.18.0, one project per case (check-gap sweep 13):
//
//	Integer attribute, range from 1.5 to 10          CE7247 "Value must be empty or a whole number."
//	Decimal attribute, range from 1 to 10            clean
//	DateTime attribute, range from 1 to 10           CE7247 "Value should be empty or a valid date (and
//	DateTime attribute, range from 1                 time) in the format 'yyyy-mm-dd [hh:mm[:ss]]'."
//	DateTime attribute, range from '2020-01-01' …    CE7247, the same message
//
// The quoted date fails because a bound is stored as written, quotes included,
// so no DateTime bound MDL can spell is accepted today; the rule says so rather
// than call a quoted date wrong. A range on a String attribute builds (f101) and
// is not judged; nor is a type the sweep did not measure.
const validationRuleBoundRule = "MDL142"

var wholeNumberBound = regexp.MustCompile(`^[+-]?[0-9]+$`)

func ValidateValidationRuleBounds(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	var r *attrKindResolver
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateValidationRuleStmt)
		if !ok || s.Kind != ast.ValidationRuleRange {
			continue
		}
		module, entityName, attr, err := splitAttributeQN(s.Attribute)
		if err != nil {
			continue
		}
		entity := module + "." + entityName
		if r == nil {
			r = newAttrKindResolver(prog, open)
		}
		k, known := r.kind(entity, attr)
		if !known {
			continue
		}
		for _, b := range []*string{s.Min, s.Max} {
			if b == nil {
				continue
			}
			bound := strings.TrimSpace(*b)
			var msg, fix string
			switch k {
			case attrWholeNumber:
				if wholeNumberBound.MatchString(bound) {
					continue
				}
				msg = fmt.Sprintf("range bound %s on %s, a whole-number attribute — mxbuild reports CE7247 "+
					"\"Value must be empty or a whole number.\"", bound, s.Attribute)
				fix = "Use whole-number bounds, or make the attribute a Decimal."
			case attrDateTime:
				if strings.HasPrefix(bound, "'") {
					msg = fmt.Sprintf("range bound %s on %s, a DateTime attribute: the bound is stored as written, quotes "+
						"included, and mxbuild reports CE7247 \"Value should be empty or a valid date (and time) in the "+
						"format 'yyyy-mm-dd [hh:mm[:ss]]'.\" — MDL cannot write a DateTime range bound yet", bound, s.Attribute)
					fix = "Add the range rule in Studio Pro, or check the date in a before-commit microflow."
				} else {
					msg = fmt.Sprintf("range bound %s on %s, a DateTime attribute, is not a date — mxbuild reports CE7247 "+
						"\"Value should be empty or a valid date (and time) in the format 'yyyy-mm-dd [hh:mm[:ss]]'.\"",
						bound, s.Attribute)
					fix = "Range a numeric attribute, or check the date in a before-commit microflow."
				}
			default:
				continue
			}
			out = append(out, linter.Violation{
				RuleID:     validationRuleBoundRule,
				Severity:   linter.SeverityError,
				Message:    "validation rule for " + s.Attribute.String() + ": " + msg,
				Suggestion: fix,
				Location:   linter.Location{Module: s.Attribute.Module, DocumentType: "entity", DocumentName: entityName},
			})
		}
	}
	return out
}
