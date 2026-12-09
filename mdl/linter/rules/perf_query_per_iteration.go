// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// QueryPerIterationRule flags a database round trip or an external call made
// once per loop item (ako/mxcli#1263, PERF002): the N+1 shape. A loop over a
// thousand orders with a retrieve inside it runs a thousand queries; with a
// REST call inside it, a thousand HTTP requests the user waits for.
//
// Reported, inside a loop at any depth:
//   - a database retrieve, of a list or a single object. Not one whose list
//     an aggregate in the same loop reads: PERF003 reports that, with a
//     grouped-query suggestion;
//   - a delete;
//   - a call to a REST operation, a REST endpoint, a web service, an OData
//     action, an external object send or delete, or a database connector
//     query.
//
// Not reported: a commit, or a create or change with commit (CONV011); an
// association retrieve, which reads objects already in memory when they are
// there; and a microflow call, whose body is checked on its own.
type QueryPerIterationRule struct{}

// NewQueryPerIterationRule creates the rule.
func NewQueryPerIterationRule() *QueryPerIterationRule { return &QueryPerIterationRule{} }

func (r *QueryPerIterationRule) ID() string                       { return "PERF002" }
func (r *QueryPerIterationRule) Name() string                     { return "QueryPerIteration" }
func (r *QueryPerIterationRule) Category() string                 { return "performance" }
func (r *QueryPerIterationRule) DefaultSeverity() linter.Severity { return linter.SeverityWarning }
func (r *QueryPerIterationRule) Description() string {
	return "A database retrieve, a delete, or a REST, web service, OData or database connector call inside a loop: one round trip per item (N+1)"
}

func (r *QueryPerIterationRule) Check(ctx *linter.LintContext) []linter.Violation {
	if ctx.Reader() == nil {
		return nil
	}
	var out []linter.Violation
	for mf := range ctx.Microflows() {
		if ctx.IsExcluded(mf.ModuleName) {
			continue
		}
		full, err := ctx.FullMicroflow(model.ID(mf.ID))
		if err != nil || full == nil || full.ObjectCollection == nil {
			continue
		}
		for _, f := range findQueriesPerIteration(full.ObjectCollection.Objects) {
			out = append(out, linter.Violation{
				RuleID:   r.ID(),
				Severity: r.DefaultSeverity(),
				Message: fmt.Sprintf("%s '%s.%s' %s inside the loop over %s: one %s per item.",
					mf.DocumentNounTitle(), mf.ModuleName, mf.Name, f.what, f.loop, f.cost),
				Location: linter.Location{
					Module:       mf.ModuleName,
					DocumentType: mf.DocumentNoun(),
					DocumentName: mf.Name,
					DocumentID:   mf.ID,
				},
				Suggestion: f.suggestion,
			})
		}
	}
	return out
}

// perIterationFinding is one activity that costs a round trip per loop item.
type perIterationFinding struct {
	what       string // "retrieves Shop.Order from the database"
	loop       string // "$Customers", or "a while loop"
	cost       string // "query", "delete", "call"
	suggestion string
}

const (
	suggestRetrieveOnce = "Retrieve once before the loop — every row the loop needs, for example with an XPath over the association to the loop's list — and look each one up with FIND or FILTER inside it."
	suggestDeleteOnce   = "Collect the objects in a list inside the loop and delete the list once after it."
	suggestCallOnce     = "Call once for all items if the service offers a batch operation; otherwise move the calls to a task queue so the user does not wait for one round trip per item."
)

// findQueriesPerIteration walks every loop, nested ones included, and reports
// each costly activity once, against its innermost loop.
func findQueriesPerIteration(objects []microflows.MicroflowObject) []perIterationFinding {
	var out []perIterationFinding
	walkLoops(objects, func(loop *microflows.LoopedActivity) {
		if loop.ObjectCollection == nil {
			return
		}
		body := loop.ObjectCollection.Objects
		name := "a while loop"
		if l := loopListName(loop); l != "" {
			name = "$" + l
		}
		aggregated := map[string]bool{}
		for _, obj := range body {
			if a, ok := obj.(*microflows.ActionActivity); ok {
				if agg, ok := a.Action.(*microflows.AggregateListAction); ok {
					aggregated[agg.InputVariable] = true
				}
			}
		}
		for _, obj := range body {
			a, ok := obj.(*microflows.ActionActivity)
			if !ok || a.Action == nil {
				continue
			}
			if f, ok := perIterationCost(a.Action, aggregated); ok {
				f.loop = name
				out = append(out, f)
			}
		}
	})
	return out
}

func perIterationCost(action microflows.MicroflowAction, aggregated map[string]bool) (perIterationFinding, bool) {
	switch a := action.(type) {
	case *microflows.RetrieveAction:
		src, ok := a.Source.(*microflows.DatabaseRetrieveSource)
		if !ok || aggregated[a.OutputVariable] {
			return perIterationFinding{}, false
		}
		return perIterationFinding{what: "retrieves " + orUnknown(src.EntityQualifiedName) + " from the database", cost: "query", suggestion: suggestRetrieveOnce}, true
	case *microflows.DeleteObjectAction:
		return perIterationFinding{what: "deletes $" + a.DeleteVariable, cost: "delete", suggestion: suggestDeleteOnce}, true
	case *microflows.RestOperationCallAction:
		return perIterationFinding{what: "calls REST operation " + orUnknown(a.Operation), cost: "HTTP request", suggestion: suggestCallOnce}, true
	case *microflows.RestCallAction:
		return perIterationFinding{what: "calls a REST endpoint", cost: "HTTP request", suggestion: suggestCallOnce}, true
	case *microflows.WebServiceCallAction:
		return perIterationFinding{what: "calls a web service", cost: "HTTP request", suggestion: suggestCallOnce}, true
	case *microflows.CallExternalAction:
		return perIterationFinding{what: "calls OData action " + orUnknown(a.Name), cost: "HTTP request", suggestion: suggestCallOnce}, true
	case *microflows.SendExternalObjectAction:
		return perIterationFinding{what: "sends external object $" + a.Variable, cost: "HTTP request", suggestion: suggestCallOnce}, true
	case *microflows.DeleteExternalObjectAction:
		return perIterationFinding{what: "deletes external object $" + a.Variable, cost: "HTTP request", suggestion: suggestCallOnce}, true
	case *microflows.ExecuteDatabaseQueryAction:
		q := a.Query
		if q == "" {
			q = "a dynamic query"
		}
		return perIterationFinding{what: "runs database connector query " + q, cost: "query", suggestion: "Run one query for all items (an IN list or a join) before the loop, and look each result up inside it."}, true
	}
	return perIterationFinding{}, false
}

func orUnknown(s string) string {
	if s == "" {
		return "(unresolved)"
	}
	return s
}
