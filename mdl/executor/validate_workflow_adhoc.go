// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// adHocSubProcessGate is the gate of `adhoc subprocess`: Workflows$
// AdHocSubProcessActivity is a Mendix 11.18 type (ako/mxcli#3229), and an older
// project does not load a workflow holding one.
var adHocSubProcessGate = versionGate{"workflows", "adhoc_subprocess", "adhoc subprocess",
	"ad-hoc sub-processes need Mendix 11.18 or later (a beta feature there): use a parallel split, or upgrade the project"}

// workflowUsesAdHocSubProcess reports whether activities hold an ad-hoc
// sub-process, at any depth.
func workflowUsesAdHocSubProcess(activities []ast.WorkflowActivityNode) bool {
	found := false
	walkWorkflowActivities(activities, func(a ast.WorkflowActivityNode) {
		if _, ok := a.(*ast.WorkflowAdHocSubProcessNode); ok {
			found = true
		}
	})
	return found
}

// validateAdHocSubProcesses applies the rules of an ad-hoc sub-process
// (ako/mxcli#3229) to every one in activities. Each was measured with mx check
// 11.18.0 on a workflow mxcli wrote:
//
//   - MDL-WF26: no completion condition — CE0126 ("Missing value for parameter
//     'Completion condition'").
//   - MDL-WF27: an `end workflow`, an ad-hoc sub-process or a boundary event in
//     one of its flows — CE1844 ("A '…' cannot be used for a 'Ad-hoc
//     sub-process'"). An event sub-process cannot be written there at all.
//   - MDL-WF28: a flow that is empty (CE4318), starts with a jump (CE4322), ends
//     with a jump or an `end workflow` (CE4330), or ends with an activity that
//     has several outcomes or paths (CE4325: "Add an activity after it to merge
//     them").
//
// A flow with one path builds. Jumps are checked with the other jump scopes,
// in ValidateWorkflowJumpTargets (CE4324 between two flows, CE6682 into or out
// of one).
//
// MDL-WF28's several-outcomes half sees only the outcomes the statement
// writes: a call to a microflow returning a Boolean or an enumeration gets its
// outcomes when exec binds it, and exec refuses that case itself
// (adHocFlowEndsBranchingError).
func validateAdHocSubProcesses(activities []ast.WorkflowActivityNode, loc linter.Location) []linter.Violation {
	var out []linter.Violation
	add := func(rule, msg, suggestion string) {
		out = append(out, linter.Violation{RuleID: rule, Severity: linter.SeverityError, Location: loc, Message: msg, Suggestion: suggestion})
	}
	walkWorkflowActivities(activities, func(a ast.WorkflowActivityNode) {
		ah, ok := a.(*ast.WorkflowAdHocSubProcessNode)
		if !ok {
			return
		}
		label := adHocLabel(ah)
		if strings.TrimSpace(ah.CompletionCondition) == "" {
			add("MDL-WF26",
				fmt.Sprintf("ad-hoc sub-process %s has no completion condition — Mendix requires one, and the build fails CE0126", label),
				"Add `completes when <Boolean expression>` after the caption, e.g. `completes when $WorkflowContext/IsResolved`.")
		}
		for i, p := range ah.Paths {
			where := fmt.Sprintf("path %d of ad-hoc sub-process %s", i+1, label)
			walkWorkflowActivities(p.Activities, func(in ast.WorkflowActivityNode) {
				switch n := in.(type) {
				case *ast.WorkflowEndNode:
					add("MDL-WF27", fmt.Sprintf("%s holds `end workflow` — a flow of an ad-hoc sub-process cannot end the workflow; the build fails CE1844", where),
						"Remove it: the sub-process ends when its completion condition is true, and the workflow continues after it.")
				case *ast.WorkflowAdHocSubProcessNode:
					add("MDL-WF27", fmt.Sprintf("%s holds ad-hoc sub-process %s — they cannot be nested; the build fails CE1844", where, adHocLabel(n)),
						"Write its paths as paths of the outer ad-hoc sub-process.")
				}
				if len(workflowActivityBoundaryEvents(in)) > 0 {
					add("MDL-WF27", fmt.Sprintf("%s has an activity with a boundary event — no activity inside an ad-hoc sub-process can have one; the build fails CE1844", where),
						"Remove the `boundary event` clause.")
				}
			})
			acts := withoutWorkflowNotes(p.Activities)
			if len(acts) == 0 {
				add("MDL-WF28", fmt.Sprintf("%s is empty — every flow of an ad-hoc sub-process needs an activity; the build fails CE4318", where),
					"Add an activity to the path, or remove the path.")
				continue
			}
			if _, ok := acts[0].(*ast.WorkflowJumpToNode); ok {
				add("MDL-WF28", fmt.Sprintf("%s starts with `jump to` — a flow of an ad-hoc sub-process starts with the activity `activate adhoc activity` starts; the build fails CE4322", where),
					"Start the path with a real activity.")
			}
			switch last := acts[len(acts)-1].(type) {
			case *ast.WorkflowJumpToNode, *ast.WorkflowEndNode:
				if _, ok := last.(*ast.WorkflowJumpToNode); ok {
					add("MDL-WF28", fmt.Sprintf("%s ends with `jump to` — a flow of an ad-hoc sub-process cannot end with a jump; the build fails CE4330", where),
						"Put the jump inside an outcome of an activity, so that another path reaches the end of the flow.")
				}
			default:
				if n := astOutcomeCount(last); n > 1 {
					add("MDL-WF28", fmt.Sprintf("%s ends with an activity that has %d outcomes or paths — a flow of an ad-hoc sub-process cannot end with one; the build fails CE4325", where, n),
						"Add an activity after it, where its outcomes merge.")
				}
			}
		}
	})
	return out
}

// adHocLabel names an ad-hoc sub-process in a message.
func adHocLabel(n *ast.WorkflowAdHocSubProcessNode) string {
	if n.Name != "" {
		return "'" + n.Name + "'"
	}
	if n.Caption != "" {
		return "'" + n.Caption + "'"
	}
	return "(unnamed)"
}

// withoutWorkflowNotes drops the standalone annotations of a block, which are
// not activities of the flow.
func withoutWorkflowNotes(acts []ast.WorkflowActivityNode) []ast.WorkflowActivityNode {
	var out []ast.WorkflowActivityNode
	for _, a := range acts {
		if _, ok := a.(*ast.WorkflowAnnotationActivityNode); !ok && a != nil {
			out = append(out, a)
		}
	}
	return out
}

// astOutcomeCount is how many outcomes or paths an authored activity branches
// into, as written.
func astOutcomeCount(a ast.WorkflowActivityNode) int {
	switch n := a.(type) {
	case *ast.WorkflowUserTaskNode:
		return len(n.Outcomes)
	case *ast.WorkflowDecisionNode:
		return len(n.Outcomes)
	case *ast.WorkflowCallMicroflowNode:
		return len(n.Outcomes)
	case *ast.WorkflowParallelSplitNode:
		return len(n.Paths)
	}
	return 0
}

// adHocFlowEndsBranchingError refuses a built workflow whose ad-hoc flow ends
// with an activity of several outcomes — CE4325 on 11.18.0. It runs after the
// calls are bound, so it sees the true/false outcomes a call to a Boolean
// microflow gets, which the statement does not write (ako/mxcli#3229).
func adHocFlowEndsBranchingError(activities []workflows.WorkflowActivity) error {
	var err error
	var walk func(acts []workflows.WorkflowActivity)
	walk = func(acts []workflows.WorkflowActivity) {
		for _, act := range acts {
			if ah, ok := act.(*workflows.AdHocSubProcessActivity); ok && err == nil {
				for i, f := range ah.Flows {
					if f == nil || len(f.Activities) == 0 {
						continue
					}
					last := f.Activities[len(f.Activities)-1]
					if n := sdkOutcomeCount(last); n > 1 {
						err = fmt.Errorf("path %d of ad-hoc sub-process '%s' ends with '%s', which has %d outcomes — a flow of an ad-hoc sub-process cannot end with one (CE4325). "+
							"Add an activity after it, where the outcomes merge [MDL-WF28]", i+1, ah.Name, last.GetName(), n)
						return
					}
				}
			}
			for _, f := range nestedFlows(act) {
				walk(f.Activities)
			}
		}
	}
	walk(activities)
	return err
}

// sdkOutcomeCount is how many outcomes or paths a built activity branches into.
func sdkOutcomeCount(a workflows.WorkflowActivity) int {
	switch n := a.(type) {
	case *workflows.UserTask:
		return len(n.Outcomes)
	case *workflows.ExclusiveSplitActivity:
		return len(n.Outcomes)
	case *workflows.CallMicroflowTask:
		return len(n.Outcomes)
	case *workflows.ParallelSplitActivity:
		return len(n.Outcomes)
	}
	return 0
}
