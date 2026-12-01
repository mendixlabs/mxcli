// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// The outcome half of CE6686 (check-gap sweep 4, batch C), which MDL-WF06 left
// to this reference pass because it needs the enumeration's definition.
// Measured on MxBuild 11.16.1, one workflow per case, enumeration Sp.Color
// (Red, Blue), context entity Sp.Ctx:
//
//	call microflow returning Boolean   true + false, or no outcomes   clean
//	                                   true only, or an enum value    CE6686
//	call microflow returning Color     Red + Blue + ''                clean
//	                                   the same plus `default`        clean
//	                                   no outcomes, Red + '' (+ default),
//	                                   or true + false                CE6686
//	call microflow returning nothing   no outcomes                    clean
//	                                   true + false                   CE6686
//	decision on a Boolean attribute    no outcomes, or true only      CE6686
//	decision on a Color attribute      Red + Blue + ''                clean
//	                                   no outcomes, or Red + ''       CE6686
//	an outcome Sp.Color.Green          CE1613 "The selected enumeration value
//	                                   'Sp.Color.Green' no longer exists."
//
// So the outcomes must be exactly the result's values: true and false, or each
// enumeration value plus the empty one. A `default` outcome is not counted. A
// call microflow returning a Boolean may also have none, a decision may not.
// A set missing only the empty value is MDL-WF06's report, not repeated here;
// a result whose type or values cannot be established is not judged.

const (
	ce6686CallText     = "The current outcomes of the call microflow activity do not match the configured microflow."
	ce6686DecisionText = "The current outcomes of the decision activity do not match the configured expression."
)

// checkWorkflowOutcomes judges one activity's outcomes against the type it
// branches on. kind is ast.TypeBoolean, ast.TypeEnumeration (with enumQN) or
// ast.TypeVoid; isCall tells a call microflow from a decision.
func (c *workflowTaskSignatureChecker) checkWorkflowOutcomes(label string, kind ast.DataTypeKind, enumQN string,
	outcomes []ast.WorkflowConditionOutcomeNode, isCall bool) []string {
	ceText := ce6686DecisionText
	if isCall {
		ceText = ce6686CallText
	}
	var hasTrue, hasFalse, hasEmpty bool
	var enumGiven []string
	counted := 0
	for _, o := range outcomes {
		switch o.Value {
		case "Default":
			continue
		case "True":
			hasTrue = true
		case "False":
			hasFalse = true
		case "":
			hasEmpty = true
		default:
			enumGiven = append(enumGiven, o.Value)
		}
		counted++
	}
	mismatch := func(what string) []string {
		return []string{fmt.Sprintf("%s: %s — the outcomes must be exactly the result's values; the build fails CE6686 %q",
			label, what, ceText)}
	}
	switch kind {
	case ast.TypeVoid:
		if !isCall || counted == 0 {
			return nil
		}
		return mismatch("the microflow returns nothing, so the activity takes no outcomes")
	case ast.TypeBoolean:
		switch {
		case counted == 0 && isCall:
			return nil
		case counted == 0:
			return mismatch("a Boolean condition needs a true and a false outcome, and this decision has none")
		case len(enumGiven) > 0 || hasEmpty:
			return mismatch("the result is a Boolean, so its outcomes are true and false, not enumeration values")
		case !hasTrue || !hasFalse:
			missing := "false"
			if !hasTrue {
				missing = "true"
			}
			return mismatch("a Boolean result needs a true and a false outcome, and " + missing + " is missing")
		}
		return nil
	case ast.TypeEnumeration:
		values, ok := c.sc.enumerationValues(c.ctx, enumQN)
		if !ok || len(values) == 0 {
			return nil
		}
		if hasTrue || hasFalse {
			return mismatch(fmt.Sprintf("the result is a %s, so its outcomes are that enumeration's values and '', not true and false", enumQN))
		}
		var errs []string
		given := map[string]bool{}
		for _, v := range enumGiven {
			name, ok := enumOutcomeValueName(v, enumQN)
			if !ok {
				continue // another rule reports an unqualified value
			}
			found := false
			for _, ev := range values {
				if ev == name {
					found, given[ev] = true, true
				}
			}
			if !found {
				errs = append(errs, fmt.Sprintf("%s: the outcome '%s' is not a value of %s (%s); the build fails "+
					"CE1613 \"The selected enumeration value '%s' no longer exists.\"",
					label, v, enumQN, strings.Join(values, ", "), v))
			}
		}
		if len(errs) > 0 {
			return errs
		}
		var missing []string
		for _, ev := range values {
			if !given[ev] {
				missing = append(missing, "'"+enumQN+"."+ev+"'")
			}
		}
		switch {
		case counted == 0:
			return mismatch(fmt.Sprintf("the result is a %s and the activity has no outcomes; it needs one per value (%s) and one for ''",
				enumQN, strings.Join(values, ", ")))
		case len(missing) == 0:
			return nil // at most '' is missing: MDL-WF06
		}
		if !hasEmpty {
			missing = append(missing, "''")
		}
		return mismatch(fmt.Sprintf("the result is a %s and the outcomes leave out %s", enumQN, strings.Join(missing, ", ")))
	}
	return nil
}

// enumOutcomeValueName is the value name an outcome `'Module.Enum.Value'`
// names, when it names a value of enumQN; a value of another enumeration is
// returned whole, so it is reported as not belonging. false for a value that
// is not qualified.
func enumOutcomeValueName(v, enumQN string) (string, bool) {
	if !strings.Contains(v, ".") {
		return "", false
	}
	if prefix := enumQN + "."; len(v) > len(prefix) && strings.EqualFold(v[:len(prefix)], prefix) {
		return v[len(prefix):], true
	}
	return v, true
}
