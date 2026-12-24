// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// MDL142 — a range validation rule whose bound the attribute's type cannot hold.
//
// Measured on MxBuild 11.18.0, one project per case (check-gap sweep 13 and
// ako/mxcli#3315). A bound is stored as plain text, a quoted one unquoted:
//
//	Integer attribute, range from 1.5 to 10        CE7247 "Value must be empty or a whole number."
//	Integer attribute, range from '5' to '10'      clean
//	Decimal attribute, range from 1 to 10          clean
//	DateTime, '2020-01-01', '2020-01-01 12:30',
//	          '2030-12-31 23:59:59'                clean
//	DateTime, 1, 'tomorrow', '01-01-2020',         CE7247 "Value should be empty or a valid date (and
//	          '2020-1-5', '2020-01-01T12:00',      time) in the format 'yyyy-mm-dd [hh:mm[:ss]]'."
//	          '2020-01-01 12', '2020-02-30'
//
// A range on a String attribute builds (f101) and is not judged; nor is a type
// not measured.
const validationRuleBoundRule = "MDL142"

var wholeNumberBound = regexp.MustCompile(`^[+-]?[0-9]+$`)

// dateTimeBoundLayouts are the forms MxBuild accepts for a DateTime bound.
var dateTimeBoundLayouts = []string{"2006-01-02", "2006-01-02 15:04", "2006-01-02 15:04:05"}

// validDateTimeBound reports whether bound is a calendar date in one of those
// forms: two-digit fields, and a day the month has.
func validDateTimeBound(bound string) bool {
	for _, layout := range dateTimeBoundLayouts {
		if len(bound) == len(layout) {
			if _, err := time.Parse(layout, bound); err == nil {
				return true
			}
		}
	}
	return false
}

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
				if validDateTimeBound(bound) {
					continue
				}
				msg = fmt.Sprintf("range bound '%s' on %s, a DateTime attribute, is not a date in the form "+
					"yyyy-mm-dd [hh:mm[:ss]] — mxbuild reports CE7247 \"Value should be empty or a valid date (and time) "+
					"in the format 'yyyy-mm-dd [hh:mm[:ss]]'.\"", bound, s.Attribute)
				fix = "Write the bound as a quoted date, e.g. range from '2020-01-01' or '2020-01-01 12:30'."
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
