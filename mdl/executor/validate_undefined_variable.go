// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// undefinedVariableRule is MDL098: an expression reads `$name` and nothing in the
// flow defines it.
const undefinedVariableRule = "MDL098"

// implicitVariables are the names MxBuild accepts with no declaration, lower-cased.
//
// Measured on 11.16.1, one `mx check -j` over 55 flows (11 names x plain flow,
// loop body, error handler, filter predicate, after a loop): $currentUser,
// $currentSession, $latestError, $latestHttpResponse and $latestSoapFault are
// accepted in every position, $currentIndex and the loop iterator inside the
// loop, and $currentObject inside a filter predicate. $latestJavaException and a
// made-up $IteratorItem are undefined like any other name.
//
// $currentResult is a reduce expression's running total (ako/mxcli#3080), the
// same kind of name as $currentObject; the reduce expression became an
// expression site then, and the name is Mendix's own.
//
// The rule treats $currentIndex and $currentResult as defined everywhere. MxBuild
// is stricter (CE0109 outside the loop or reduce), but a missed report costs
// less than a false one: exec refuses what check reports.
//
// $currentObject is judged by position (check-gap sweep 12 f238-f240, MxBuild
// 11.18.0): clean in a find/filter predicate, a sum-by-expression and an
// any-where, also inside a loop and in a nanoflow; CE0109 in a plain microflow,
// nanoflow or rule expression, in a loop body and in a range bound. Its entry
// here stands only for the iterator positions (iteratorExpr).
var implicitVariables = map[string]bool{
	"currentuser": true, "currentsession": true,
	"latesterror": true, "latesthttpresponse": true, "latestsoapfault": true,
	"currentindex": true, "currentobject": true, "currentresult": true,
}

// microflowOnlyVariables are implicit in a microflow and undefined in a nanoflow.
// $currentDeviceType: mx check on 11.12.8 accepts it in a microflow and reports
// CE0109 in a nanoflow (mendixlabs/mxcli#2104).
var microflowOnlyVariables = map[string]bool{
	"currentdevicetype": true,
}

// initDefinedVariables records every name the flow defines: the parameters and
// every variable a statement produces, at any depth, loop iterators included.
// Where a name is defined is not asked — a name defined only in a branch, or used
// before it is declared, is CE0108 / CE0109 for other reasons that other checks
// (MDL-SCOPE, MDL052) own. This one is only for a name defined NOWHERE.
//
// Names compare case-insensitively: whether Mendix distinguishes `$count` from
// `$Count` is unmeasured, and treating them as one can only silence a report.
func (v *microflowValidator) initDefinedVariables(body []ast.MicroflowStatement) {
	v.definedVars = map[string]bool{}
	for _, p := range v.params {
		v.definedVars[strings.ToLower(p.Name)] = true
	}
	for _, n := range FlowDefinedVariables(body) {
		v.definedVars[strings.ToLower(n)] = true
	}
	if v.returnType != nil && v.returnType.Variable != "" {
		// The `as $R` name is the end event's own variable (MDL097 owns it).
		v.definedVars[strings.ToLower(v.returnType.Variable)] = true
	}
	v.undefinedReported = map[string]bool{}
}

// checkUndefinedVariables reports each `$name` an expression reads that the flow
// does not define, once per name per flow. label says where the expression is.
func (v *microflowValidator) checkUndefinedVariables(label, src string) {
	if v.definedVars == nil || v.skipCEGapRules() {
		return
	}
	for _, r := range exprcheck.VariableReferences(src) {
		key := strings.ToLower(r.Name)
		if key == "currentobject" && !v.iteratorExpr && !v.definedVars[key] {
			if v.undefinedReported[key] {
				continue
			}
			v.undefinedReported[key] = true
			v.addViolation(undefinedVariableRule, linter.SeverityError,
				fmt.Sprintf("%s reads $%s, which a %s defines only inside a find/filter predicate or an "+
					"aggregate's expression — the build fails CE0109 \"Undefined variable '%s'\"",
					label, r.Name, v.docType, r.Name),
				"Name the object: pass it as a parameter, or use the loop variable (`loop $Item in $List`) inside a loop.")
			continue
		}
		if v.definedVars[key] || implicitVariables[key] || v.undefinedReported[key] ||
			(microflowOnlyVariables[key] && v.docType == "microflow") {
			continue
		}
		v.undefinedReported[key] = true
		v.addViolation(undefinedVariableRule, linter.SeverityError,
			fmt.Sprintf("%s reads $%s, which nothing in this %s defines — the build fails CE0109 \"Undefined variable '%s'\"",
				label, r.Name, v.docType, r.Name),
			fmt.Sprintf("Declare $%s (`declare $%s <type> = …;`), take it as a parameter, or check the spelling.", r.Name, r.Name))
	}
}
