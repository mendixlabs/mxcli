// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// An activity kind mxcli does not model is printed by describe as a comment, so
// `create or modify` from that output deleted it with everything in it, while
// check passed and exec reported "Modified workflow". Measured on a workflow
// Studio Pro 11.18.0 wrote with an ad-hoc sub-process, which MDL states since
// ako/mxcli#3229; a kind a later Mendix adds stands in for it here.

// futureActivity is an activity kind mxcli does not model, holding a flow.
func futureActivity() map[string]any {
	return map[string]any{
		"$Type": "Workflows$SomeFutureActivity", "Name": "future1", "Caption": "Future",
		"FlowContainers": []any{2, map[string]any{
			"$Type": "Workflows$FlowContainer",
			"Flow":  storedFlowOf(map[string]any{"$Type": "Workflows$CallMicroflowActivity", "Name": "callMicroflow1"}),
		}},
	}
}

// adHocSubProcess is the stored shape Studio Pro 11.18.0 writes, reduced to the
// keys the guard reads.
func adHocSubProcess() map[string]any {
	return map[string]any{
		"$Type": "Workflows$AdHocSubProcessActivity", "Name": "adHocSubProcess1", "Caption": "Ad-hoc sub-process",
		"CompletionCondition": "$WorkflowContext/IsResolved",
		"FlowContainers": []any{2, map[string]any{
			"$Type": "Workflows$FlowContainer",
			"Flow":  storedFlowOf(map[string]any{"$Type": "Workflows$CallMicroflowActivity", "Name": "callMicroflow1"}),
		}},
	}
}

func storedFlowOf(activities ...any) map[string]any {
	return map[string]any{"$Type": "Workflows$Flow", "Activities": append([]any{3}, activities...)}
}

func storedWorkflowOf(activities ...any) map[string]any {
	return map[string]any{"$Type": "Workflows$Workflow", "Flow": storedFlowOf(activities...)}
}

func TestWorkflowRewrite_RefusesDroppingAnUnknownActivity(t *testing.T) {
	split := map[string]any{"$Type": "Workflows$ParallelSplitActivity", "Name": "split1", "Outcomes": []any{3,
		map[string]any{"$Type": "Workflows$ParallelSplitOutcome", "Flow": storedFlowOf(futureActivity())},
	}}
	cases := []struct {
		name string
		raw  map[string]any
		want string
	}{
		{"a kind a later Mendix adds", storedWorkflowOf(futureActivity()), "'future1' (Workflows$SomeFutureActivity)"},
		{"inside a parallel split path", storedWorkflowOf(split), "'future1' (Workflows$SomeFutureActivity)"},
		{"inside an ad-hoc sub-process", storedWorkflowOf(adHocWith(futureActivity())), "'future1' (Workflows$SomeFutureActivity)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkNoDroppedWorkflowConstructs(rawWorkflowCtx(t, c.raw), "wf1", "M.W", parseWorkflowStmt(t, wfNoBoundary))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("rewrite must be refused naming %s, got %v", c.want, err)
			}
		})
	}
}

// CONTROL: every activity kind the reader models still passes, so the guard
// does not block a workflow mxcli can rewrite.
func TestWorkflowRewrite_AllowsEveryKnownActivityKind(t *testing.T) {
	for _, ty := range []string{
		"Workflows$StartWorkflowActivity",
		"Workflows$EndOfParallelSplitPathActivity",
		"Workflows$EndOfBoundaryEventPathActivity",
		"Workflows$UserTask",
		"Workflows$SingleUserTaskActivity",
		"Workflows$MultiUserTaskActivity",
		"Workflows$CallMicroflowTask",
		"Workflows$CallMicroflowActivity",
		"Workflows$CallWorkflowActivity",
		"Workflows$ExclusiveSplitActivity",
		"Workflows$ParallelSplitActivity",
		"Workflows$JumpToActivity",
		"Workflows$WaitForTimerActivity",
		"Workflows$WaitForNotificationActivity",
		"Workflows$AdHocSubProcessActivity", // stated since ako/mxcli#3229
	} {
		raw := storedWorkflowOf(map[string]any{"$Type": ty, "Name": "a1"}, map[string]any{"$Type": "Workflows$EndWorkflowActivity", "Name": "end1"})
		if err := checkNoDroppedWorkflowConstructs(rawWorkflowCtx(t, raw), "wf1", "M.W", parseWorkflowStmt(t, wfNoBoundary)); err != nil {
			t.Errorf("%s: must be allowed, got %v", ty, err)
		}
	}
}

// REPLACE ACTIVITY rebuilds the activity from the statement, so an unknown
// activity inside one of its paths is deleted the same way.
func TestAlterWorkflow_ReplaceRefusesToDropANestedUnknownActivity(t *testing.T) {
	replace := func() *ast.AlterWorkflowStmt {
		prog, errs := visitor.Build(`alter workflow M.W replace activity userTask1 with user task userTask1 'Review' page M.P outcomes 'Done' { };`)
		if len(errs) > 0 {
			t.Fatalf("parse errors: %v", errs)
		}
		return prog.Statements[0].(*ast.AlterWorkflowStmt)
	}
	wf, task, _, _ := unstatableWorkflow()
	task["Name"] = "userTask1"
	task["BoundaryEvents"] = []any{2}
	if got := validateAlterReplaceKeepsStudioProState(storedReplaceCtx(t, wf), replace()); len(got) != 0 {
		t.Fatalf("control: nothing to lose, got %v", got)
	}
	task["Outcomes"] = []any{3, map[string]any{"$Type": "Workflows$UserTaskOutcome", "Value": "Done", "Flow": storedFlowOf(futureActivity())}}
	got := validateAlterReplaceKeepsStudioProState(storedReplaceCtx(t, wf), replace())
	if len(got) != 1 || !strings.Contains(got[0], "'future1'") {
		t.Errorf("must be refused naming the nested activity, got %v", got)
	}
}

// adHocWith is a Studio Pro ad-hoc sub-process whose one flow holds act.
func adHocWith(act map[string]any) map[string]any {
	a := adHocSubProcess()
	a["FlowContainers"] = []any{2, map[string]any{"$Type": "Workflows$FlowContainer", "Flow": storedFlowOf(act)}}
	return a
}

// CONTROL for ako/mxcli#3229: MDL states an ad-hoc sub-process, so a rewrite of
// a workflow holding one, with the call in its flow, is not refused.
func TestWorkflowRewrite_AllowsAnAdHocSubProcess(t *testing.T) {
	raw := storedWorkflowOf(adHocSubProcess(), map[string]any{"$Type": "Workflows$EndWorkflowActivity", "Name": "end1"})
	if err := checkNoDroppedWorkflowConstructs(rawWorkflowCtx(t, raw), "wf1", "M.W", parseWorkflowStmt(t, wfNoBoundary)); err != nil {
		t.Errorf("must be allowed, got %v", err)
	}
}
