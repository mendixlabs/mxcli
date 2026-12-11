// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"reflect"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// NestedLoopJoinRule flags two lists matched by nesting one loop in the other
// (ako/mxcli#1263, PERF004): for each item of one list, walk the whole of
// another and compare. N×M comparisons, where one FIND or FILTER per outer
// item does the lookup — and the patterns-data-processing skill already
// forbids the nested form.
//
// Reported: a loop over a list, inside a loop over another, whose body has a
// decision comparing the inner loop's item with the outer loop's. The inner
// list must come from outside the outer loop: a list the outer loop retrieves,
// builds or changes per item (an order's lines, retrieved over the
// association) is iterating children, not joining, and is not reported. Neither is a nested
// loop that matches nothing (it processes every pair on purpose).
type NestedLoopJoinRule struct{}

// NewNestedLoopJoinRule creates the rule.
func NewNestedLoopJoinRule() *NestedLoopJoinRule { return &NestedLoopJoinRule{} }

func (r *NestedLoopJoinRule) ID() string                       { return "PERF004" }
func (r *NestedLoopJoinRule) Name() string                     { return "NestedLoopJoin" }
func (r *NestedLoopJoinRule) Category() string                 { return "performance" }
func (r *NestedLoopJoinRule) DefaultSeverity() linter.Severity { return linter.SeverityWarning }
func (r *NestedLoopJoinRule) Description() string {
	return "Two lists matched with nested loops: a loop inside a loop over another list, with a decision comparing the two items (N×M); FIND or FILTER does the lookup"
}

func (r *NestedLoopJoinRule) Check(ctx *linter.LintContext) []linter.Violation {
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
		for _, j := range findNestedLoopJoins(full.ObjectCollection.Objects) {
			out = append(out, linter.Violation{
				RuleID:   r.ID(),
				Severity: r.DefaultSeverity(),
				Message: fmt.Sprintf("%s '%s.%s' walks all of $%s for every item of $%s to match $%s with $%s: N×M comparisons.",
					mf.DocumentNounTitle(), mf.ModuleName, mf.Name, j.inner, j.outer, j.innerItem, j.outerItem),
				Location: linter.Location{
					Module:       mf.ModuleName,
					DocumentType: mf.DocumentNoun(),
					DocumentName: mf.Name,
					DocumentID:   mf.ID,
				},
				Suggestion: fmt.Sprintf("Drop the inner loop: inside the loop over $%s, look the match up with `$Match = find $%s by <Key> = $%s/<Key>;` (or `filter … by` for several), one list operation per item instead of a pass over the whole list.",
					j.outer, j.inner, j.outerItem),
			})
		}
	}
	return out
}

type nestedLoopJoin struct {
	outer, outerItem string
	inner, innerItem string
}

// findNestedLoopJoins checks every loop over a list against every list loop
// anywhere inside it.
func findNestedLoopJoins(objects []microflows.MicroflowObject) []nestedLoopJoin {
	var out []nestedLoopJoin
	walkLoops(objects, func(outer *microflows.LoopedActivity) {
		oit, ok := outer.LoopSource.(*microflows.IterableList)
		if !ok || outer.ObjectCollection == nil {
			return
		}
		produced := map[string]bool{}
		collectProduced(outer.ObjectCollection.Objects, produced)
		walkLoops(outer.ObjectCollection.Objects, func(inner *microflows.LoopedActivity) {
			iit, ok := inner.LoopSource.(*microflows.IterableList)
			if !ok || inner.ObjectCollection == nil || produced[iit.ListVariableName] {
				return
			}
			if decisionCompares(inner.ObjectCollection.Objects, iit.VariableName, oit.VariableName) {
				out = append(out, nestedLoopJoin{
					outer: oit.ListVariableName, outerItem: oit.VariableName,
					inner: iit.ListVariableName, innerItem: iit.VariableName,
				})
			}
		})
	})
	return out
}

// decisionCompares reports whether a decision directly in the body mentions
// both items.
func decisionCompares(body []microflows.MicroflowObject, a, b string) bool {
	ra, rb := selfReference(a), selfReference(b)
	for _, obj := range body {
		split, ok := obj.(*microflows.ExclusiveSplit)
		if !ok {
			continue
		}
		cond, ok := split.SplitCondition.(*microflows.ExpressionSplitCondition)
		if ok && ra.MatchString(cond.Expression) && rb.MatchString(cond.Expression) {
			return true
		}
	}
	return false
}

// collectProduced records every variable an action anywhere in objects
// writes, nested loops included.
func collectProduced(objects []microflows.MicroflowObject, out map[string]bool) {
	for _, obj := range objects {
		switch o := obj.(type) {
		case *microflows.ActionActivity:
			for _, v := range producedVariables(o.Action) {
				out[v] = true
			}
		case *microflows.LoopedActivity:
			if it, ok := o.LoopSource.(*microflows.IterableList); ok {
				out[it.VariableName] = true
			}
			if o.ObjectCollection != nil {
				collectProduced(o.ObjectCollection.Objects, out)
			}
		}
	}
}

// outputFieldNames are the fields actions name their result in. Read by
// reflection so an action type added later is covered without a list here.
var outputFieldNames = map[string]bool{
	"OutputVariable": true, "ResultVariableName": true, "OutputVariableName": true,
	"VariableName": true, "ChangeVariable": true,
}

// producedVariables returns the variables an action creates or changes:
// string fields with a result-variable name, and the VariableName of a struct
// held in one (a REST call's output variable).
func producedVariables(action microflows.MicroflowAction) []string {
	v := reflect.ValueOf(action)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if !outputFieldNames[t.Field(i).Name] {
			continue
		}
		f := v.Field(i)
		switch f.Kind() {
		case reflect.String:
			if s := f.String(); s != "" {
				out = append(out, s)
			}
		case reflect.Pointer:
			if !f.IsNil() && f.Elem().Kind() == reflect.Struct {
				if n := f.Elem().FieldByName("VariableName"); n.IsValid() && n.Kind() == reflect.String && n.String() != "" {
					out = append(out, n.String())
				}
			}
		}
	}
	return out
}
