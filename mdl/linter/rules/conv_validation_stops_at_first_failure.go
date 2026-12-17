// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ValidationStopsAtFirstFailureRule flags a microflow whose validation returns
// after the first failed check: a decision branch that shows validation
// feedback and then ends, while the decision's other branch still reaches
// further checks — another decision followed by validation feedback.
//
// The user then learns about one invalid field per submit (ako/mxcli#2951).
// The collect-all form sets a flag false, carries on to the next check and
// returns the flag at the end; its feedback branches rejoin the main path, so
// it is not flagged. Written as if/elsif, a failed branch rejoins at the final
// merge before the shared end, which the other branch also reaches without
// feedback: that returns once too, and is not flagged (ako/mxcli#3116).
//
// A guard the later checks depend on must stop early: when the failed check
// compares an object or association to empty and a later decision reads
// through it ($Order/Customer = empty, then $Order/Customer/Name), the
// decision is not counted.
type ValidationStopsAtFirstFailureRule struct{}

func NewValidationStopsAtFirstFailureRule() *ValidationStopsAtFirstFailureRule {
	return &ValidationStopsAtFirstFailureRule{}
}

func (r *ValidationStopsAtFirstFailureRule) ID() string       { return "CONV026" }
func (r *ValidationStopsAtFirstFailureRule) Name() string     { return "ValidationStopsAtFirstFailure" }
func (r *ValidationStopsAtFirstFailureRule) Category() string { return "quality" }
func (r *ValidationStopsAtFirstFailureRule) DefaultSeverity() linter.Severity {
	return linter.SeverityWarning
}

func (r *ValidationStopsAtFirstFailureRule) Description() string {
	return "Validation that shows one feedback and returns, while later checks remain, reports one invalid field per submit: check every field, then return"
}

func (r *ValidationStopsAtFirstFailureRule) Check(ctx *linter.LintContext) []linter.Violation {
	if ctx.Reader() == nil {
		return nil
	}
	var violations []linter.Violation
	for mf := range ctx.Microflows() {
		if mf.MicroflowType != "MICROFLOW" || mf.Excluded || ctx.IsExcluded(mf.ModuleName) {
			continue
		}
		full, err := ctx.FullMicroflow(model.ID(mf.ID))
		if err != nil || full == nil || full.ObjectCollection == nil {
			continue
		}
		violations = append(violations, r.scan(mf, full.ObjectCollection)...)
	}
	return violations
}

// scan reports the microflow once, counting the early-returning checks in its
// top-level flow and in its loops.
func (r *ValidationStopsAtFirstFailureRule) scan(mf linter.Microflow, oc *microflows.MicroflowObjectCollection) []linter.Violation {
	n := earlyReturningChecks(oc)
	if n == 0 {
		return nil
	}
	checks := "1 check shows its"
	if n > 1 {
		checks = fmt.Sprintf("%d checks show their", n)
	}
	return []linter.Violation{{
		RuleID:   r.ID(),
		Severity: r.DefaultSeverity(),
		Message: fmt.Sprintf("%s '%s' returns after the first failed check: %s validation feedback and ends "+
			"while later checks still follow, so the user learns about one invalid field per submit.",
			mf.DocumentNounTitle(), mf.QualifiedName, checks),
		Location: linter.Location{
			Module:       mf.ModuleName,
			DocumentType: mf.DocumentNoun(),
			DocumentName: mf.Name,
			DocumentID:   mf.ID,
		},
		Suggestion: "Set a flag ($IsValid) to false, continue to the next check, and return the flag at the end " +
			"(skill validation-microflows); stop early only when the later checks depend on the failed one",
	}}
}

func earlyReturningChecks(oc *microflows.MicroflowObjectCollection) int {
	if oc == nil {
		return 0
	}
	g := newFlowGraph(oc)
	n := 0
	for _, obj := range oc.Objects {
		if loop, ok := obj.(*microflows.LoopedActivity); ok {
			n += earlyReturningChecks(loop.ObjectCollection)
			continue
		}
		d, ok := obj.(*microflows.ExclusiveSplit)
		if !ok {
			continue
		}
		next := g.next[d.ID]
		var failed [][]model.ID // the paths of the branches that show feedback and end
		for _, b := range next {
			if path, ok := g.feedbackThenEnd(b); ok {
				failed = append(failed, path)
			}
		}
		if len(failed) == 0 {
			continue
		}
		for _, b := range next {
			if _, ok := g.feedbackThenEnd(b); ok {
				continue
			}
			// A failed branch that rejoins this branch's own path, one that
			// shows no feedback, ends where the flow ends anyway: the flag form
			// written as if/elsif returns once, at the end (ako/mxcli#3116).
			clean := g.reachableWithoutFeedback(b)
			early := false
			for _, path := range failed {
				if !rejoins(path, clean) {
					early = true
				}
			}
			if !early {
				continue
			}
			later, exprs := g.laterChecks(b)
			if later && !guards(splitExpression(d), exprs) {
				n++
				break
			}
		}
	}
	return n
}

type flowGraph struct {
	objs map[model.ID]microflows.MicroflowObject
	next map[model.ID][]model.ID
}

func newFlowGraph(oc *microflows.MicroflowObjectCollection) flowGraph {
	g := flowGraph{objs: map[model.ID]microflows.MicroflowObject{}, next: map[model.ID][]model.ID{}}
	for _, o := range oc.Objects {
		g.objs[o.GetID()] = o
	}
	for _, f := range oc.Flows {
		if f.IsErrorHandler {
			continue
		}
		g.next[f.OriginID] = append(g.next[f.OriginID], f.DestinationID)
	}
	return g
}

func isFeedback(o microflows.MicroflowObject) bool {
	a, ok := o.(*microflows.ActionActivity)
	if !ok {
		return false
	}
	_, ok = a.Action.(*microflows.ValidationFeedbackAction)
	return ok
}

func isSplit(o microflows.MicroflowObject) bool {
	switch o.(type) {
	case *microflows.ExclusiveSplit, *microflows.InheritanceSplit:
		return true
	}
	return false
}

// feedbackThenEnd says whether the straight path from id shows validation
// feedback and reaches an end event without passing another decision, and
// returns the path.
func (g flowGraph) feedbackThenEnd(id model.ID) ([]model.ID, bool) {
	saw := false
	var path []model.ID
	for steps := 0; steps < 100; steps++ {
		o := g.objs[id]
		switch {
		case o == nil, isSplit(o):
			return nil, false
		case isFeedback(o):
			saw = true
		}
		path = append(path, id)
		if _, ok := o.(*microflows.EndEvent); ok {
			return path, saw
		}
		if len(g.next[id]) != 1 {
			return nil, false
		}
		id = g.next[id][0]
	}
	return nil, false
}

// reachableWithoutFeedback is every object reachable from id along paths that
// show no validation feedback.
func (g flowGraph) reachableWithoutFeedback(id model.ID) map[model.ID]bool {
	seen := map[model.ID]bool{}
	queue := []model.ID{id}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		o := g.objs[cur]
		if seen[cur] || o == nil || isFeedback(o) {
			continue
		}
		seen[cur] = true
		queue = append(queue, g.next[cur]...)
	}
	return seen
}

// rejoins says whether a path reaches an object in clean.
func rejoins(path []model.ID, clean map[model.ID]bool) bool {
	for _, id := range path {
		if clean[id] {
			return true
		}
	}
	return false
}

// laterChecks says whether a decision reachable from id leads on to validation
// feedback, and returns the expressions of the decisions reached.
func (g flowGraph) laterChecks(id model.ID) (bool, []string) {
	type state struct {
		id    model.ID
		split bool
	}
	seen := map[state]bool{}
	queue := []state{{id, false}}
	later := false
	var exprs []string
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if seen[s] {
			continue
		}
		seen[s] = true
		o := g.objs[s.id]
		if o == nil {
			continue
		}
		split := s.split
		if d, ok := o.(*microflows.ExclusiveSplit); ok {
			exprs = append(exprs, splitExpression(d))
			split = true
		} else if isSplit(o) {
			split = true
		}
		if split && isFeedback(o) {
			later = true
		}
		for _, n := range g.next[s.id] {
			queue = append(queue, state{n, split})
		}
	}
	return later, exprs
}

func splitExpression(d *microflows.ExclusiveSplit) string {
	if c, ok := d.SplitCondition.(*microflows.ExpressionSplitCondition); ok {
		return c.Expression
	}
	return ""
}

var emptySubject = regexp.MustCompile(`(\$[A-Za-z_][\w.]*(?:/[\w.]+)*)\s*!?=\s*empty\b|\bempty\s*!?=\s*(\$[A-Za-z_][\w.]*(?:/[\w.]+)*)`)

// guards says whether a check is a guard the later checks depend on: it
// compares a path to empty, and a later decision reads through that path.
func guards(expr string, later []string) bool {
	for _, m := range emptySubject.FindAllStringSubmatch(expr, -1) {
		subject := m[1] + m[2]
		for _, e := range later {
			if strings.Contains(e, subject+"/") {
				return true
			}
		}
	}
	return false
}
