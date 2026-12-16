// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"regexp"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// InMemoryAggregationRule flags an aggregation the database should do but the
// microflow does instead (ako/mxcli#1263, the proposal's PERF003). User
// feedback on generated apps found counts and sums computed by retrieving rows
// and adding them up on the app server. Two shapes:
//
//  1. An aggregate per loop item: inside a loop, a database retrieve whose list
//     an Aggregate list activity in the same loop reads. Each iteration is a
//     query — one per item — where one grouped query (a VIEW ENTITY, or OQL)
//     answers them all.
//  2. A loop that only adds up: a loop over a list retrieved from the
//     database, whose body does nothing but update variables declared before
//     it from their own value (`$Total = $Total + $Order/Amount`). Every row
//     is loaded to compute one number; an Aggregate list activity on the
//     retrieve, or a VIEW ENTITY, lets the database do it.
//
// Not reported: a retrieve whose list only an aggregate reads, outside a loop
// — the runtime turns that pair into one aggregate query — and a list the
// microflow retrieves anyway for other work, where an in-memory count costs
// nothing extra. A retrieve limited to a fixed number of rows is not reported
// either; neither is an association retrieve, nor a loop that builds a String
// a line per row (ako/mxcli#3118).
type InMemoryAggregationRule struct{}

// NewInMemoryAggregationRule creates the rule.
func NewInMemoryAggregationRule() *InMemoryAggregationRule { return &InMemoryAggregationRule{} }

func (r *InMemoryAggregationRule) ID() string                       { return "PERF003" }
func (r *InMemoryAggregationRule) Name() string                     { return "InMemoryAggregation" }
func (r *InMemoryAggregationRule) Category() string                 { return "performance" }
func (r *InMemoryAggregationRule) DefaultSeverity() linter.Severity { return linter.SeverityWarning }
func (r *InMemoryAggregationRule) Description() string {
	return "An aggregation done in the microflow instead of the database: an aggregate over a database retrieve inside a loop (one query per item), or a loop over a database retrieve that only adds values up"
}

func (r *InMemoryAggregationRule) Check(ctx *linter.LintContext) []linter.Violation {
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
		out = append(out, findInMemoryAggregations(full.ObjectCollection, mf, r)...)
	}
	return out
}

// aggregationFinding is one occurrence, before it becomes a violation.
type aggregationFinding struct {
	perItem bool   // shape 1; otherwise shape 2
	list    string // the retrieved list variable
	entity  string
	loop    string // the loop's list variable
	target  string // shape 2: the accumulated variable
}

func findInMemoryAggregations(oc *microflows.MicroflowObjectCollection, mf linter.Microflow, r *InMemoryAggregationRule) []linter.Violation {
	retrieves := map[string]*microflows.DatabaseRetrieveSource{}
	collectDatabaseRetrieves(oc.Objects, retrieves)
	text := map[string]bool{}
	collectTextVariables(oc.Objects, text)

	var findings []aggregationFinding
	walkLoops(oc.Objects, func(loop *microflows.LoopedActivity) {
		if loop.ObjectCollection == nil {
			return
		}
		findings = append(findings, aggregatesPerItem(loop)...)
		if f, ok := accumulatingLoop(loop, retrieves, text); ok {
			findings = append(findings, f)
		}
	})

	var out []linter.Violation
	for _, f := range findings {
		v := linter.Violation{
			RuleID:   r.ID(),
			Severity: r.DefaultSeverity(),
			Location: linter.Location{
				Module:       mf.ModuleName,
				DocumentType: mf.DocumentNoun(),
				DocumentName: mf.Name,
				DocumentID:   mf.ID,
			},
		}
		if f.perItem {
			v.Message = fmt.Sprintf("%s '%s.%s' retrieves $%s (%s) from the database and aggregates it inside the loop over $%s: one query per item.",
				mf.DocumentNounTitle(), mf.ModuleName, mf.Name, f.list, f.entity, f.loop)
			v.Suggestion = "Compute all the values in one query: a VIEW ENTITY that groups by the loop's key (OQL `group by` with `count`/`sum`), retrieved once before the loop and looked up with FIND inside it."
		} else {
			v.Message = fmt.Sprintf("%s '%s.%s' loads every %s of $%s from the database only to add up $%s in a loop.",
				mf.DocumentNounTitle(), mf.ModuleName, mf.Name, f.entity, f.list, f.target)
			v.Suggestion = fmt.Sprintf("Let the database aggregate: an Aggregate list activity directly on the retrieve of $%s (the runtime runs the pair as one aggregate query), or a VIEW ENTITY for a grouped or derived value.", f.list)
		}
		out = append(out, v)
	}
	return out
}

// isListDatabaseRetrieve reports whether src retrieves an unbounded list from
// the database: not the first object, and not a fixed number of rows.
func isListDatabaseRetrieve(src *microflows.DatabaseRetrieveSource) bool {
	if src == nil || src.Range == nil {
		return src != nil
	}
	switch src.Range.RangeType {
	case microflows.RangeTypeFirst:
		return false
	case microflows.RangeTypeCustom:
		return src.Range.Limit == ""
	}
	return true
}

func databaseRetrieveOf(obj microflows.MicroflowObject) (*microflows.RetrieveAction, *microflows.DatabaseRetrieveSource) {
	a, ok := obj.(*microflows.ActionActivity)
	if !ok || a.Action == nil {
		return nil, nil
	}
	ret, ok := a.Action.(*microflows.RetrieveAction)
	if !ok {
		return nil, nil
	}
	src, ok := ret.Source.(*microflows.DatabaseRetrieveSource)
	if !ok || !isListDatabaseRetrieve(src) {
		return nil, nil
	}
	return ret, src
}

// collectDatabaseRetrieves maps each list variable a database retrieve
// produces, anywhere in the flow, to its source.
func collectDatabaseRetrieves(objects []microflows.MicroflowObject, out map[string]*microflows.DatabaseRetrieveSource) {
	for _, obj := range objects {
		if ret, src := databaseRetrieveOf(obj); ret != nil && ret.OutputVariable != "" {
			out[ret.OutputVariable] = src
		}
		if loop, ok := obj.(*microflows.LoopedActivity); ok && loop.ObjectCollection != nil {
			collectDatabaseRetrieves(loop.ObjectCollection.Objects, out)
		}
	}
}

// collectTextVariables notes each variable the flow declares as a String,
// anywhere in it.
func collectTextVariables(objects []microflows.MicroflowObject, out map[string]bool) {
	for _, obj := range objects {
		if a, ok := obj.(*microflows.ActionActivity); ok {
			if cv, ok := a.Action.(*microflows.CreateVariableAction); ok {
				if _, isText := cv.DataType.(*microflows.StringType); isText {
					out[cv.VariableName] = true
				}
			}
		}
		if loop, ok := obj.(*microflows.LoopedActivity); ok && loop.ObjectCollection != nil {
			collectTextVariables(loop.ObjectCollection.Objects, out)
		}
	}
}

// walkLoops calls fn for every loop, nested ones included.
func walkLoops(objects []microflows.MicroflowObject, fn func(*microflows.LoopedActivity)) {
	for _, obj := range objects {
		if loop, ok := obj.(*microflows.LoopedActivity); ok {
			fn(loop)
			if loop.ObjectCollection != nil {
				walkLoops(loop.ObjectCollection.Objects, fn)
			}
		}
	}
}

func loopListName(loop *microflows.LoopedActivity) string {
	if it, ok := loop.LoopSource.(*microflows.IterableList); ok {
		return it.ListVariableName
	}
	return ""
}

// aggregatesPerItem finds shape 1 in one loop's own body: a database retrieve
// and an aggregate of its list, both directly in this loop (a nested loop is
// visited on its own).
func aggregatesPerItem(loop *microflows.LoopedActivity) []aggregationFinding {
	body := loop.ObjectCollection.Objects
	aggregated := map[string]bool{}
	for _, obj := range body {
		if a, ok := obj.(*microflows.ActionActivity); ok {
			if agg, ok := a.Action.(*microflows.AggregateListAction); ok {
				aggregated[agg.InputVariable] = true
			}
		}
	}
	var out []aggregationFinding
	for _, obj := range body {
		ret, src := databaseRetrieveOf(obj)
		if ret == nil || !aggregated[ret.OutputVariable] {
			continue
		}
		out = append(out, aggregationFinding{perItem: true, list: ret.OutputVariable, entity: src.EntityQualifiedName, loop: loopListName(loop)})
	}
	return out
}

// accumulatingLoop finds shape 2: the loop iterates a database-retrieved list
// and its body only changes variables declared before it, at least one of them
// a number from its own value. A String built up a line per row is not an
// aggregate: no Aggregate list activity writes text (ako/mxcli#3118).
func accumulatingLoop(loop *microflows.LoopedActivity, retrieves map[string]*microflows.DatabaseRetrieveSource, text map[string]bool) (aggregationFinding, bool) {
	list := loopListName(loop)
	src, ok := retrieves[list]
	if !ok {
		return aggregationFinding{}, false
	}
	local := map[string]bool{}
	if it, ok := loop.LoopSource.(*microflows.IterableList); ok {
		local[it.VariableName] = true
	}
	target := ""
	for _, obj := range loop.ObjectCollection.Objects {
		switch o := obj.(type) {
		case *microflows.ExclusiveSplit, *microflows.ExclusiveMerge, *microflows.ContinueEvent,
			*microflows.BreakEvent, *microflows.Annotation, *microflows.StartEvent, *microflows.EndEvent:
			continue
		case *microflows.ActionActivity:
			switch a := o.Action.(type) {
			case *microflows.CreateVariableAction:
				local[a.VariableName] = true
				continue
			case *microflows.ChangeVariableAction:
				if local[a.VariableName] {
					continue
				}
				if selfReference(a.VariableName).MatchString(a.Value) && target == "" && !text[a.VariableName] {
					target = a.VariableName
				}
				continue
			}
		}
		return aggregationFinding{}, false // the body does other work with the rows
	}
	if target == "" {
		return aggregationFinding{}, false
	}
	return aggregationFinding{list: list, entity: src.EntityQualifiedName, loop: list, target: target}, true
}

// selfReference matches `$name` as a whole variable reference.
func selfReference(name string) *regexp.Regexp {
	return regexp.MustCompile(`\$` + regexp.QuoteMeta(name) + `\b`)
}
