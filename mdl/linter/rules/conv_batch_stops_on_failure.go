// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// BatchStopsOnFailureRule flags a loop, in a flow a scheduled event runs
// (directly or through sub-microflows), that goes over a retrieved list and
// changes data, with no error handling on any activity inside it
// (ako/mxcli#3369, rule 3).
//
// The scheduled event runs the whole loop in one transaction. When one record
// throws, the default error handling rolls the transaction back, so none of
// the records move; the next run meets the same record first and fails the
// same way. Nothing in check, mx check or a test with good data shows it.
//
// What counts:
//   - the loop's list is a database or association retrieve in the same flow,
//     or a list parameter (a sub-microflow handed the scheduled flow's list);
//   - its body changes data: a Create, Change, Commit or Delete activity, or a
//     call into a microflow whose call tree has one;
//   - no activity in the body (nested loops included), and none in the call
//     tree of a microflow the body calls, has custom error handling, with or
//     without rollback, or Continue.
//
// Calls are followed through microflow calls and through Java actions that
// take a microflow as a typed parameter. A call that runs in a task queue is
// not followed: it runs in its own transaction. A microflow named in a string
// (a Java timer, for example) is not seen; MPR018 reports that name.
//
// CONV023 is the opposite case: there an error handler keeps a partial commit.
type BatchStopsOnFailureRule struct{}

// NewBatchStopsOnFailureRule creates the rule.
func NewBatchStopsOnFailureRule() *BatchStopsOnFailureRule { return &BatchStopsOnFailureRule{} }

func (r *BatchStopsOnFailureRule) ID() string       { return "CONV032" }
func (r *BatchStopsOnFailureRule) Name() string     { return "BatchStopsOnFailure" }
func (r *BatchStopsOnFailureRule) Category() string { return "quality" }
func (r *BatchStopsOnFailureRule) DefaultSeverity() linter.Severity {
	return linter.SeverityInfo
}

func (r *BatchStopsOnFailureRule) Description() string {
	return "A scheduled event's flow loops over retrieved records and changes data with no per-record error handling, so one failing record rolls back the whole batch every run"
}

// Check follows every scheduled event's microflow.
func (r *BatchStopsOnFailureRule) Check(ctx *linter.LintContext) []linter.Violation {
	if ctx.Reader() == nil {
		return nil
	}
	ix := newFlowEffectsIndex(ctx)
	full := func(name string) *microflows.Microflow {
		f, ok := ix.flows[name]
		if !ok || f.MicroflowType != "MICROFLOW" {
			return nil
		}
		mf, err := ctx.FullMicroflow(model.ID(f.ID))
		if err != nil {
			return nil
		}
		return mf
	}

	type finding struct {
		flow  string
		loop  batchLoop
		event string
	}
	reported := map[string]bool{}
	var findings []finding
	for ev := range ctx.ScheduledEvents() {
		if ev.MicroflowName == "" {
			continue
		}
		seen := map[string]bool{}
		var visit func(name string)
		visit = func(name string) {
			if seen[name] {
				return
			}
			seen[name] = true
			mf := full(name)
			if mf == nil {
				return
			}
			for _, l := range batchLoops(mf, ix.effects) {
				key := name + "|" + l.Iterator + "|" + l.List
				if reported[key] {
					continue
				}
				reported[key] = true
				findings = append(findings, finding{flow: name, loop: l, event: ev.QualifiedName})
			}
			for _, c := range microflowEffects(mf).Calls {
				visit(c)
			}
		}
		visit(ev.MicroflowName)
	}
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].flow < findings[j].flow })

	// Only the user's own modules are reported; a Marketplace module's
	// scheduled flow is followed, but not the user's to change.
	owned := map[string]bool{}
	for m := range ctx.Modules() {
		owned[m.Name] = true
	}
	var violations []linter.Violation
	for _, f := range findings {
		info := ix.flows[f.flow]
		if !owned[info.ModuleName] || ctx.IsExcluded(info.ModuleName) {
			continue
		}
		via := ""
		if f.loop.Writer != "" {
			via = fmt.Sprintf(" (through %s)", f.loop.Writer)
		}
		violations = append(violations, linter.Violation{
			RuleID:   r.ID(),
			Severity: r.DefaultSeverity(),
			Message: fmt.Sprintf("Microflow %s, run by scheduled event %s, loops over $%s and changes data%s with no error handling inside the loop. "+
				"One record that keeps failing rolls back the whole run, every run, and no record is processed.",
				f.flow, f.event, f.loop.List, via),
			Location: linter.Location{
				Module:       info.ModuleName,
				DocumentType: "microflow",
				DocumentName: info.Name,
				DocumentID:   info.ID,
			},
			Suggestion: "Handle errors per record: move the loop body into a sub-microflow whose activities catch the error (`on error without rollback begin … end error;`, logging the record), since inside the loop itself Mendix accepts only rollback. Or process the records in a task queue.",
		})
	}
	return violations
}

// batchLoop is a loop that changes data with no error handling inside.
type batchLoop struct {
	List, Iterator string
	// Writer is the called microflow that changes data, when no activity of
	// the loop body itself does.
	Writer string
}

// batchLoops is every loop in mf (nested ones included) that iterates a
// retrieved list or a list parameter, changes data, and handles no error.
func batchLoops(mf *microflows.Microflow, effects func(string) *flowEffects) []batchLoop {
	if mf == nil || mf.ObjectCollection == nil {
		return nil
	}
	lists := map[string]bool{}
	for _, p := range mf.Parameters {
		switch p.Type.(type) {
		case *microflows.ListType, microflows.ListType:
			lists[p.Name] = true
		}
	}
	var out []batchLoop
	var walk func(oc *microflows.MicroflowObjectCollection)
	walk = func(oc *microflows.MicroflowObjectCollection) {
		for _, obj := range oc.Objects {
			if a, ok := obj.(*microflows.ActionActivity); ok {
				if ra, ok := a.Action.(*microflows.RetrieveAction); ok && ra.OutputVariable != "" {
					switch ra.Source.(type) {
					case *microflows.DatabaseRetrieveSource, *microflows.AssociationRetrieveSource:
						lists[ra.OutputVariable] = true
					}
				}
			}
		}
		for _, obj := range oc.Objects {
			l, ok := obj.(*microflows.LoopedActivity)
			if !ok || l.ObjectCollection == nil {
				continue
			}
			if it, ok := l.LoopSource.(*microflows.IterableList); ok && lists[it.ListVariableName] {
				if !bodyHandlesErrors(l.ObjectCollection, effects) {
					if changes, writer := bodyChangesData(l.ObjectCollection, effects); changes {
						out = append(out, batchLoop{List: it.ListVariableName, Iterator: it.VariableName, Writer: writer})
						continue
					}
				}
			}
			walk(l.ObjectCollection)
		}
	}
	walk(mf.ObjectCollection)
	return out
}

// bodyHandlesErrors: some activity in oc, nested loops included, has custom
// error handling or Continue, or a microflow the body calls handles errors
// somewhere in its call tree. Inside a loop Mendix accepts only Rollback on
// most activities (CE0644, MDL006), so per-record handling usually lives in
// a sub-microflow the loop calls: that is what the second half finds.
func bodyHandlesErrors(oc *microflows.MicroflowObjectCollection, effects func(string) *flowEffects) bool {
	own := &flowEffects{}
	collectionEffects(oc, own)
	if own.HandlesErrors {
		return true
	}
	for _, c := range own.Calls {
		if callTreeFind(c, effects, func(e *flowEffects) bool { return e.HandlesErrors }) != "" {
			return true
		}
	}
	return false
}

// bodyChangesData reports whether the loop body changes data, and, when only
// a called microflow does, which one.
func bodyChangesData(oc *microflows.MicroflowObjectCollection, effects func(string) *flowEffects) (bool, string) {
	own := &flowEffects{}
	collectionEffects(oc, own)
	if own.Changes {
		return true, ""
	}
	for _, c := range own.Calls {
		if w := callTreeFind(c, effects, func(e *flowEffects) bool { return e.Changes }); w != "" {
			return true, w
		}
	}
	return false, ""
}
