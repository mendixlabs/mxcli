// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// UnusedVariableRule reports a variable a microflow, nanoflow or rule declares
// and never reads (ako/mxcli#1432): Studio Pro's CW0094 "Variable '…' is never
// used", for projects linted without Studio Pro.
//
// Declared: a parameter, and every variable an object defines — a create or
// retrieve output, a used call result, a list operation or aggregate result, a
// created variable, a loop's iterator. Read: a `$Name` in any expression or
// XPath constraint of the flow, or the name given bare to an object that works
// on it (a commit's object, a list operation's list, a retrieve over
// association's start). Both come from the catalog's flow_expressions table.
// Names compare without regard to case, which only ever reports less.
//
// Measured against Studio Pro: on the committed TestApp the rule reports
// exactly the 14 variables `mx check -w` (11.14.0) reports as CW0094, the
// parameters of workflow event handlers included — Studio Pro warns about
// those too, although the handler's signature is fixed. A project that does
// not want those excludes parameters:
//
//	rules:
//	  QUAL007:
//	    options:
//	      exclude_parameters: true
//
// Off by default: Studio Pro already shows the warning to whoever opens the
// project, and an unused parameter is often a contract (an event handler, a
// microflow called from Java) rather than a mistake.
type UnusedVariableRule struct {
	excludeParameters bool
}

func NewUnusedVariableRule() *UnusedVariableRule { return &UnusedVariableRule{} }

func (r *UnusedVariableRule) ID() string       { return "QUAL007" }
func (r *UnusedVariableRule) Name() string     { return "UnusedVariable" }
func (r *UnusedVariableRule) Category() string { return "quality" }
func (r *UnusedVariableRule) DefaultSeverity() linter.Severity {
	return linter.SeverityWarning
}
func (r *UnusedVariableRule) OffByDefault() bool { return true }

func (r *UnusedVariableRule) Description() string {
	return "A variable or parameter a flow declares and never reads, as Studio Pro's CW0094 (opt-in)"
}

// RequiredCatalogMode: flow_expressions and activities are full-catalog tables.
func (r *UnusedVariableRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogFull
}

// Configure takes exclude_parameters (bool).
func (r *UnusedVariableRule) Configure(options map[string]any) {
	if v, ok := options["exclude_parameters"].(bool); ok {
		r.excludeParameters = v
	}
}

// unreportedOutputActions are the actions whose unused result Studio Pro does
// not report as CW0094. Measured on TestApp (mx check 11.14.0): every unused
// result of a web-service call and of a consumed OData/external action is
// left unreported, while unused retrieve, aggregate, list and microflow-call
// results are reported. Other actions are reported until measured otherwise.
var unreportedOutputActions = map[string]bool{
	"WebServiceCallAction": true,
	"CallExternalAction":   true,
}

// unusedVariable is one finding.
type unusedVariable struct {
	FlowID, Flow, Module, DocName, DocNoun, Variable string
	IsParameter                                      bool
}

// unusedVariables returns every declared variable no expression or object of
// its flow reads, by flow and then declaration order.
func unusedVariables(ctx *linter.LintContext, withParameters bool) []unusedVariable {
	var out []unusedVariable
	for mf := range ctx.Microflows() {
		if mf.Excluded || ctx.IsExcluded(mf.ModuleName) {
			continue
		}
		read := map[string]bool{}
		for e := range ctx.FlowExpressions(mf.QualifiedName) {
			for _, v := range e.Variables {
				read[strings.ToLower(v)] = true
			}
		}
		seen := map[string]bool{}
		declare := func(name string, isParam bool) {
			key := strings.ToLower(name)
			if name == "" || seen[key] || read[key] {
				return
			}
			seen[key] = true
			out = append(out, unusedVariable{
				FlowID: mf.ID, Flow: mf.QualifiedName, Module: mf.ModuleName, DocName: mf.Name,
				DocNoun: mf.DocumentNoun(), Variable: name, IsParameter: isParam,
			})
		}
		if withParameters {
			for p := range ctx.MicroflowParameters(mf.QualifiedName) {
				declare(p.Name, true)
			}
		}
		for a := range ctx.ActivitiesIn(mf.QualifiedName, true) {
			if unreportedOutputActions[a.ActionType] {
				continue
			}
			declare(a.OutputVariable, false)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Flow < out[j].Flow })
	return out
}

func (r *UnusedVariableRule) Check(ctx *linter.LintContext) []linter.Violation {
	var violations []linter.Violation
	for _, u := range unusedVariables(ctx, !r.excludeParameters) {
		what := "Variable"
		if u.IsParameter {
			what = "Parameter"
		}
		violations = append(violations, linter.Violation{
			RuleID:   r.ID(),
			Severity: r.DefaultSeverity(),
			Message:  fmt.Sprintf("%s '%s' of %s '%s' is never used", what, u.Variable, u.DocNoun, u.Flow),
			Location: linter.Location{
				Module:       u.Module,
				DocumentType: u.DocNoun,
				DocumentName: u.DocName,
				DocumentID:   u.FlowID,
			},
			Suggestion: "Remove it, or read it where it was meant to be used. A parameter a caller's signature " +
				"requires (an event handler's) can be excluded with the rule's exclude_parameters option",
		})
	}
	return violations
}
