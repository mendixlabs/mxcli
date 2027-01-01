// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/wfnames"
	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// MDL108 for a workflow activity a microflow targets.
//
// `notify workflow … target M.WF.X` and `activate adhoc activity … target M.WF.X`
// store the element's qualified name, and the notify also its kind. Editing the
// workflow does not touch the microflow, so the build breaks there. Measured on
// mx check 11.18.0, one project per case; `check -p` passed every one and exec
// wrote it:
//
//	drop X, or whatever holds it (task, outcome, path, event)  CE1613 at the microflow
//	replace X under another name                               CE1613
//	replace X by another kind of element, same name            CE1613 (notify)
//	event sub-process start made non interrupting              CE1613 (notify)
//	X moved out of its ad-hoc sub-process                      CE9109 (activate)
//	X no longer the first activity of its path                 CE3742 (activate)
//
// The state the SCRIPT leaves is judged, not each operation: what a later
// statement puts back is no loss. Only a target the stored workflow resolves is
// judged, so a reference that was already broken is not blamed on the script, and
// a workflow whose edits cannot be followed gets no verdict.

// workflowTargets is what a microflow can target in a workflow.
type workflowTargets struct {
	names  map[string]bool   // every named element, boundary events included
	notify map[string]string // element → the target type a notify stores for it
	first  map[string]bool   // first activities of an ad-hoc sub-process's paths
	adHoc  map[string]bool   // everything inside an ad-hoc sub-process
}

func workflowTargetsOf(wf *workflows.Workflow) *workflowTargets {
	t := &workflowTargets{names: map[string]bool{}, notify: map[string]string{}, first: map[string]bool{}, adHoc: map[string]bool{}}
	wfnames.WalkActivities(wf, func(a workflows.WorkflowActivity) {
		for _, n := range workflowElementNames([]workflows.WorkflowActivity{a}, false) {
			t.names[n] = true
			if typeName, problem, _ := notifyTargetType(wf, n); typeName != "" && problem == "" {
				t.notify[n] = typeName
			}
		}
		if ah, ok := a.(*workflows.AdHocSubProcessActivity); ok {
			for _, f := range ah.Flows {
				if f != nil {
					for _, n := range workflowElementNames(f.Activities, true) {
						t.adHoc[n] = true
					}
				}
			}
		}
	})
	for _, n := range adHocFirstActivities(wf) {
		t.first[n] = true
	}
	return t
}

// workflowElementNames lists the names of activities and of their boundary
// events; nested adds everything in the flows they hold.
func workflowElementNames(acts []workflows.WorkflowActivity, nested bool) []string {
	var out []string
	for _, a := range acts {
		if a == nil {
			continue
		}
		if n := a.GetName(); n != "" {
			out = append(out, n)
		}
		for _, be := range activityBoundaryEvents(a) {
			if be != nil && be.Name != "" {
				out = append(out, be.Name)
			}
		}
		if nested {
			for _, f := range wfnames.SubFlows(a) {
				out = append(out, workflowElementNames(f.Activities, true)...)
			}
		}
	}
	return out
}

func (t *workflowTargets) remove(names []string) {
	for _, n := range names {
		delete(t.names, n)
		delete(t.notify, n)
		delete(t.first, n)
		delete(t.adHoc, n)
	}
}

// add records what inserted activities offer. A name still taken is left as it
// is: the write gives the newcomer another one (CE0495).
func (t *workflowTargets) add(acts []workflows.WorkflowActivity) {
	in := workflowTargetsOf(&workflows.Workflow{Flow: &workflows.Flow{Activities: acts}})
	for n := range in.names {
		if t.names[n] {
			continue
		}
		t.names[n] = true
		if typeName := in.notify[n]; typeName != "" {
			t.notify[n] = typeName
		}
		if in.first[n] {
			t.first[n] = true
		}
		if in.adHoc[n] {
			t.adHoc[n] = true
		}
	}
}

// workflowTargetKey is one way a microflow targets an element.
type workflowTargetKey struct{ name, refKind string }

// lostWorkflowTarget is a target the project's workflow resolves and the script's
// no longer does.
type lostWorkflowTarget struct {
	workflow ast.QualifiedName
	workflowTargetKey
	what  string // the statement that broke it
	after *workflowTargets
}

// workflowTargetState follows one stored workflow through the script.
type workflowTargetState struct {
	name   ast.QualifiedName
	stored *workflowTargets
	base   *workflows.Workflow // what an alter's references resolve against
	now    *workflowTargets    // nil while the workflow is dropped
	// edited is set once an operation moved activities: an `@N` place counted on
	// base no longer names the same one.
	edited  bool
	unknown bool
	lostTo  map[workflowTargetKey]string
}

// settle notes, after a statement, which targets it broke or put back.
func (st *workflowTargetState) settle(what string) {
	note := func(k workflowTargetKey, ok bool) {
		if ok {
			delete(st.lostTo, k)
		} else if st.lostTo[k] == "" {
			st.lostTo[k] = what
		}
	}
	for n, typeName := range st.stored.notify {
		note(workflowTargetKey{n, catalog.RefKindNotify}, st.now.notify[n] == typeName)
	}
	for n := range st.stored.first {
		note(workflowTargetKey{n, catalog.RefKindActivate}, st.now.first[n])
	}
}

// lostWorkflowTargets replays the script's workflow statements over the stored
// workflows they name. It reads no catalog, so a script that breaks nothing does
// not pay for one.
func lostWorkflowTargets(ctx *ExecContext, prog *ast.Program) []lostWorkflowTarget {
	states := map[string]*workflowTargetState{}
	var order []string
	stateOf := func(name ast.QualifiedName) *workflowTargetState {
		k := strings.ToLower(name.String())
		if st, ok := states[k]; ok {
			return st
		}
		st := &workflowTargetState{name: name, lostTo: map[workflowTargetKey]string{}}
		if wf := findStoredWorkflow(ctx, name); wf != nil {
			st.base, st.stored, st.now = wf, workflowTargetsOf(wf), workflowTargetsOf(wf)
		} else {
			st.unknown = true
		}
		states[k], order = st, append(order, k)
		return st
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.DropWorkflowStmt:
			stateOf(s.Name).now = nil
		case *ast.RenameStmt:
			// The rename rewrites the microflows' targets with it.
			if s.ObjectType == "workflow" {
				stateOf(s.Name).unknown = true
				stateOf(ast.QualifiedName{Module: s.Name.Module, Name: s.NewName}).unknown = true
			}
		case *ast.CreateWorkflowStmt:
			st := stateOf(s.Name)
			// Without `or modify` a workflow that exists is left alone or refused.
			if st.unknown || (st.now != nil && !s.CreateOrModify) {
				continue
			}
			existing := st.base
			if st.now == nil {
				existing = nil
			}
			flow, esps, err := buildWorkflowFlows(ctx, s, existing)
			if err != nil {
				st.unknown = true
				continue
			}
			st.base, st.edited = &workflows.Workflow{Flow: flow, EventSubProcesses: esps}, false
			st.now, st.lostTo = workflowTargetsOf(st.base), map[workflowTargetKey]string{}
			what := "create workflow "
			if s.CreateOrModify {
				what = "create or modify workflow "
			}
			st.settle(what + s.Name.String())
		case *ast.AlterWorkflowStmt:
			st := stateOf(s.Name)
			for _, op := range s.Operations {
				if st.unknown || st.now == nil {
					break
				}
				st.unknown = !st.apply(ctx, op)
			}
			if !st.unknown && st.now != nil {
				st.settle("alter workflow " + s.Name.String())
			}
		}
	}

	var out []lostWorkflowTarget
	for _, k := range order {
		st := states[k]
		if st.unknown || st.now == nil { // a workflow left dropped is reported whole
			continue
		}
		from := len(out)
		for key, what := range st.lostTo {
			out = append(out, lostWorkflowTarget{workflow: st.name, workflowTargetKey: key, what: what, after: st.now})
		}
		lost := out[from:]
		sort.Slice(lost, func(i, j int) bool {
			if lost[i].name != lost[j].name {
				return lost[i].name < lost[j].name
			}
			return lost[i].refKind < lost[j].refKind
		})
	}
	return out
}

// apply plays one ALTER operation. It reports false when the operation's target
// cannot be told, which leaves the workflow without a verdict.
func (st *workflowTargetState) apply(ctx *ExecContext, op ast.AlterWorkflowOp) bool {
	find := func(ref string, at int) workflows.WorkflowActivity {
		if at > 0 && st.edited {
			return nil
		}
		return resolveStoredActivity(st.base.Flow, ref, at)
	}
	removeFlow := func(f *workflows.Flow) {
		if f != nil {
			st.now.remove(workflowElementNames(f.Activities, true))
		}
	}
	insert := func(nodes []ast.WorkflowActivityNode) { st.now.add(buildAndBindActivities(ctx, nodes)) }
	dropOutcome := func(ref string, at int, value string) bool {
		f, ok := workflowOutcomeFlow(find(ref, at), value)
		if ok {
			removeFlow(f)
		}
		return ok
	}

	switch o := op.(type) {
	case *ast.SetWorkflowPropertyOp, *ast.SetActivityPropertyOp:
		return true
	case *ast.InsertAfterOp:
		insert(o.NewActivities)
	case *ast.InsertBeforeOp:
		insert(o.NewActivities)
	case *ast.InsertOutcomeOp:
		insert(o.Activities)
	case *ast.InsertPathOp:
		insert(o.Activities)
	case *ast.InsertBranchOp:
		insert(o.Activities)
	case *ast.InsertBoundaryEventOp:
		insert(o.Activities)
	case *ast.DropActivityOp:
		act := find(o.ActivityRef, o.AtPosition)
		if act == nil {
			return false
		}
		st.now.remove(workflowElementNames([]workflows.WorkflowActivity{act}, true))
	case *ast.ReplaceActivityOp:
		act := find(o.ActivityRef, o.AtPosition)
		if act == nil {
			return false
		}
		st.now.remove(workflowElementNames([]workflows.WorkflowActivity{act}, true))
		insert(o.NewActivities)
	case *ast.DropOutcomeOp:
		if !dropOutcome(o.ActivityRef, o.AtPosition, o.OutcomeName) {
			return false
		}
	case *ast.DropBranchOp:
		if !dropOutcome(o.ActivityRef, o.AtPosition, o.BranchName) {
			return false
		}
	case *ast.DropPathOp:
		split, ok := find(o.ActivityRef, o.AtPosition).(*workflows.ParallelSplitActivity)
		if !ok {
			return false
		}
		i, err := backend.ParallelPathIndex(o.PathCaption, o.ActivityRef, len(split.Outcomes))
		if err != nil || split.Outcomes[i] == nil {
			return false
		}
		removeFlow(split.Outcomes[i].Flow)
	case *ast.DropBoundaryEventOp:
		events := storedBoundaryEvents(find(o.ActivityRef, o.AtPosition))
		i, err := backend.BoundaryEventIndex(o.ActivityRef, o.Index, len(events))
		if err != nil || i >= len(events) || events[i] == nil {
			return false
		}
		st.now.remove([]string{events[i].Name})
		removeFlow(events[i].Flow)
	default:
		return false
	}
	st.edited = true
	return true
}

// workflowOutcomeFlow returns the flow of the one outcome of act that value
// addresses, as the mutator matches it: a user task's or an enumeration's by its
// value, a Boolean's by true or false, the default one by `default`.
func workflowOutcomeFlow(act workflows.WorkflowActivity, value string) (*workflows.Flow, bool) {
	var flow *workflows.Flow
	n := 0
	match := func(f *workflows.Flow, ok bool) {
		if ok {
			flow, n = f, n+1
		}
	}
	var conditions []workflows.ConditionOutcome
	switch a := act.(type) {
	case *workflows.UserTask:
		for _, o := range a.Outcomes {
			if o != nil {
				match(o.Flow, o.Value == value)
			}
		}
	case *workflows.ExclusiveSplitActivity:
		conditions = a.Outcomes
	case *workflows.CallMicroflowTask:
		conditions = a.Outcomes
	case *workflows.SystemTask:
		conditions = a.Outcomes
	}
	for _, c := range conditions {
		switch o := c.(type) {
		case *workflows.BooleanConditionOutcome:
			match(o.Flow, strings.EqualFold(value, fmt.Sprint(o.Value)))
		case *workflows.EnumerationValueConditionOutcome:
			match(o.Flow, o.Value == value)
		case *workflows.VoidConditionOutcome:
			match(o.Flow, strings.EqualFold(value, "default"))
		}
	}
	return flow, n == 1
}

// checkLostWorkflowTargets reports the lost targets a microflow the script does
// not touch still names.
func checkLostWorkflowTargets(ctx *ExecContext, lost []lostWorkflowTarget, rewritten map[string]bool) []linter.Violation {
	var out []linter.Violation
	for _, l := range lost {
		target := l.workflow.String() + "." + l.name
		users := referencingDocuments(ctx, target, false, l.refKind, measuredReferenceSources, rewritten)
		if len(users) == 0 {
			continue
		}
		uses := "notified by "
		if l.refKind == catalog.RefKindActivate {
			uses = "activated by "
		}
		did, ce := "removes `%s`", `CE1613 "The selected … no longer exists"`
		switch {
		case !l.after.names[l.name]:
		case l.refKind == catalog.RefKindNotify:
			did = "turns `%s` into another kind of element"
		case l.after.adHoc[l.name]:
			did, ce = "puts another activity before `%s` in its ad-hoc path", `CE3742 "The target must be the first activity of an ad-hoc sub-process."`
		default:
			did, ce = "takes `%s` out of its ad-hoc sub-process", `CE9109 "The target must be inside an ad-hoc sub-process."`
		}
		out = append(out, linter.Violation{
			RuleID:   droppedMemberRefRule,
			Severity: linter.SeverityError,
			Message: fmt.Sprintf("`%s` %s, but it is still %s%s — mxbuild reports %s there",
				l.what, fmt.Sprintf(did, target), uses, describeUsers(users), ce),
			Location: workflowLocation(l.workflow),
			Suggestion: "Keep the activity as it was, or change those microflows in this script too, after the workflow. " +
				"`show references to " + target + "` lists them.",
		})
	}
	return out
}
