// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"errors"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/agenteditor"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

func wfBase(name, caption string) workflows.BaseWorkflowActivity {
	return workflows.BaseWorkflowActivity{Name: name, Caption: caption}
}

func wfFlow(acts ...workflows.WorkflowActivity) *workflows.Flow {
	return &workflows.Flow{Activities: acts}
}

func wfStart() *workflows.StartWorkflowActivity {
	return &workflows.StartWorkflowActivity{BaseWorkflowActivity: wfBase("Start", "Start")}
}

func wfEnd() *workflows.EndWorkflowActivity {
	return &workflows.EndWorkflowActivity{BaseWorkflowActivity: wfBase("End", "End")}
}

func wfCall(name, caption string) *workflows.CallMicroflowTask {
	return &workflows.CallMicroflowTask{BaseWorkflowActivity: wfBase(name, caption), Microflow: "M.ACT_" + name}
}

func wfMermaidBackend(wfs ...*workflows.Workflow) (*ContainerHierarchy, *mock.MockBackend) {
	mod := mkModule("M")
	for _, wf := range wfs {
		wf.ContainerID = mod.ID
	}
	return mkHierarchy(mod), &mock.MockBackend{
		IsConnectedFunc:   func() bool { return true },
		ListModulesFunc:   func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListWorkflowsFunc: func() ([]*workflows.Workflow, error) { return wfs, nil },
		// No agents, so a diagram is the workflow alone.
		ListAgentEditorAgentsFunc: func() ([]*agenteditor.Agent, error) { return nil, nil },
	}
}

func assertWorkflowMermaid(t *testing.T, wf *workflows.Workflow, want ...string) {
	t.Helper()
	wf.Name = "WF"
	h, mb := wfMermaidBackend(wf)
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))
	assertNoError(t, describeMermaid(ctx, "workflow", "M.WF"))
	expected := strings.Join(want, "\n") + "\n"
	if got := buf.String(); got != expected {
		t.Errorf("output mismatch\n--- got ---\n%s\n--- want ---\n%s", got, expected)
	}
}

func TestWorkflowMermaid_Linear(t *testing.T) {
	call := wfCall("Check", "Check order")
	call.Annotation = "first step"
	call.Outcomes = []workflows.ConditionOutcome{&workflows.VoidConditionOutcome{}}
	sub := &workflows.CallWorkflowActivity{BaseWorkflowActivity: wfBase("", ""), Workflow: "M.WF_Child"}
	assertWorkflowMermaid(t, &workflows.Workflow{Flow: wfFlow(wfStart(), call, sub,
		&workflows.WaitForTimerActivity{BaseWorkflowActivity: wfBase("wait", "A day"), DelayExpression: "addDays([%CurrentDateTime%], 1)"},
		&workflows.WaitForNotificationActivity{BaseWorkflowActivity: wfBase("waitN", "")},
		&workflows.NotificationActivity{BaseWorkflowActivity: wfBase("", "")},
		&workflows.GenericWorkflowActivity{TypeString: "Workflows$NewThingActivity"},
		wfEnd())},
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: Check order"]`,
		`    n3[["Call workflow: WF_Child"]]`,
		`    n4(["Wait for timer: A day"])`,
		`    n5(["Wait for notification: waitN"])`,
		`    n6(["Notification"])`,
		`    n7["NewThingActivity"]`,
		`    n8([End])`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    n3 --> n4",
		"    n4 --> n5",
		"    n5 --> n6",
		"    n6 --> n7",
		"    n7 --> n8",
		"    style n1 fill:#4CAF50,color:#fff",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"n2":["Microflow: M.ACT_Check","Note: first step"],"n3":["Workflow: M.WF_Child"],"n4":["Delay: addDays([%CurrentDateTime%], 1)"]}`,
	)
}

func TestWorkflowMermaid_UserTaskOutcomes(t *testing.T) {
	task := &workflows.UserTask{
		BaseWorkflowActivity: wfBase("review", "Review"),
		Page:                 "M.ReviewPage",
		DueDate:              "addDays([%CurrentDateTime%], 3)",
		Outcomes: []*workflows.UserTaskOutcome{
			{Value: "Reject", Flow: wfFlow(wfEnd())},
			{Caption: "Approve"},
		},
	}
	multi := &workflows.UserTask{BaseWorkflowActivity: wfBase("vote", ""), IsMulti: true,
		Outcomes: []*workflows.UserTaskOutcome{{Name: "Done", Flow: wfFlow(wfCall("Log", ""))}}}
	assertWorkflowMermaid(t, &workflows.Workflow{Flow: wfFlow(wfStart(), task, multi, wfEnd())},
		"flowchart TD",
		`    n1([Start])`,
		`    n2["User task: Review"]`,
		`    n3([End])`,
		`    n4["Multi-user task: vote"]`,
		`    n5["Call microflow: Log"]`,
		`    n6([End])`,
		"    n1 --> n2",
		`    n2 -->|"Reject"| n3`,
		`    n2 -->|"Approve"| n4`,
		`    n4 -->|"Done"| n5`,
		"    n5 --> n6",
		"    style n1 fill:#4CAF50,color:#fff",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"n2":["Page: M.ReviewPage","Due: addDays([%CurrentDateTime%], 3)"],"n5":["Microflow: M.ACT_Log"]}`,
	)
}

func TestWorkflowMermaid_DecisionAndJump(t *testing.T) {
	split := &workflows.ExclusiveSplitActivity{
		BaseWorkflowActivity: wfBase("decide", ""),
		Expression:           "$WorkflowContext/Status",
		Outcomes: []workflows.ConditionOutcome{
			&workflows.EnumerationValueConditionOutcome{Value: "M.Status.Open", Flow: wfFlow(
				&workflows.JumpToActivity{BaseWorkflowActivity: wfBase("jump", "jump"), TargetActivity: "prepare"})},
			&workflows.EnumerationValueConditionOutcome{Value: "M.Status.Closed"},
			&workflows.EnumerationValueConditionOutcome{Value: ""},
		},
	}
	flag := &workflows.ExclusiveSplitActivity{
		BaseWorkflowActivity: wfBase("flag", "Urgent?"),
		Outcomes: []workflows.ConditionOutcome{
			&workflows.BooleanConditionOutcome{Value: true, Flow: wfFlow(
				&workflows.JumpToActivity{BaseWorkflowActivity: wfBase("jump2", ""), TargetActivity: "missing"})},
			&workflows.BooleanConditionOutcome{Value: false},
		},
	}
	system := &workflows.SystemTask{BaseWorkflowActivity: wfBase("sys", "Sync"), Outcomes: []workflows.ConditionOutcome{
		&workflows.BooleanConditionOutcome{Value: true},
		&workflows.VoidConditionOutcome{},
	}}
	assertWorkflowMermaid(t, &workflows.Workflow{Flow: wfFlow(wfStart(), wfCall("prepare", "Prepare"), split, flag, system, wfEnd())},
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: Prepare"]`,
		`    n3{"$WorkflowContext/Status"}`,
		`    n4["Jump to: Prepare"]`,
		`    n5{"Urgent?"}`,
		`    n6["Jump to: missing"]`,
		`    n7["Call microflow: Sync"]`,
		`    n8([End])`,
		"    n1 --> n2",
		"    n2 --> n3",
		`    n3 -->|"Open"| n4`,
		`    n3 -->|"Closed"| n5`,
		`    n3 -->|"empty"| n5`,
		`    n5 -->|"true"| n6`,
		`    n5 -->|"false"| n7`,
		`    n7 -->|"true"| n8`,
		`    n7 -->|"default"| n8`,
		"    n4 -.-> n2",
		"    style n1 fill:#4CAF50,color:#fff",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"n2":["Microflow: M.ACT_prepare"],"n3":["Expression: $WorkflowContext/Status"]}`,
	)
}

func TestWorkflowMermaid_ParallelSplit(t *testing.T) {
	marker := &workflows.EndOfParallelSplitPathActivity{BaseWorkflowActivity: wfBase("m", "End of parallel split path")}
	split := &workflows.ParallelSplitActivity{BaseWorkflowActivity: wfBase("par", "Both"), Outcomes: []*workflows.ParallelSplitOutcome{
		{Flow: wfFlow(wfCall("A", ""), marker)},
		{Flow: wfFlow(wfCall("B", ""),
			&workflows.WorkflowAnnotationActivity{Description: "note"}, marker)},
	}}
	assertWorkflowMermaid(t, &workflows.Workflow{Flow: wfFlow(wfStart(), split, wfEnd())},
		"flowchart TD",
		`    n1([Start])`,
		`    n2{{"Parallel split"}}`,
		`    n3["Call microflow: A"]`,
		`    n4["Call microflow: B"]`,
		`    n5{{"Join"}}`,
		`    n6([End])`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    n2 --> n4",
		"    n3 --> n5",
		"    n4 --> n5",
		"    n5 --> n6",
		"    style n1 fill:#4CAF50,color:#fff",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"n3":["Microflow: M.ACT_A"],"n4":["Microflow: M.ACT_B"]}`,
	)
}

func TestWorkflowMermaid_BoundaryEvents(t *testing.T) {
	task := &workflows.UserTask{BaseWorkflowActivity: wfBase("review", "Review"), BoundaryEvents: []*workflows.BoundaryEvent{
		{EventType: "InterruptingTimer", TimerDelay: "addDays([%CurrentDateTime%], 7)", Flow: wfFlow(wfEnd())},
		{EventType: "NonInterruptingTimer", Caption: "Remind", TimerDelay: "addDays([%CurrentDateTime%], 1)", Flow: wfFlow(
			wfCall("Mail", ""), &workflows.EndOfBoundaryEventPathActivity{BaseWorkflowActivity: wfBase("m", "")})},
		{EventType: "NonInterruptingNotification", Name: "nudge"},
	}}
	assertWorkflowMermaid(t, &workflows.Workflow{Flow: wfFlow(wfStart(), task, wfEnd())},
		"flowchart TD",
		`    n1([Start])`,
		`    n2["User task: Review"]`,
		`    n3(["Timer: addDays([%CurrentDateTime%], 7)"])`,
		`    n4([End])`,
		`    n5(["Non-interrupting timer: Remind"])`,
		`    n6["Call microflow: Mail"]`,
		`    n7(["Non-interrupting notification: nudge"])`,
		`    n8([End])`,
		"    n1 --> n2",
		"    n2 -.-> n3",
		"    n3 --> n4",
		"    n2 -.-> n5",
		"    n5 --> n6",
		"    n2 -.-> n7",
		"    n2 --> n8",
		"    style n1 fill:#4CAF50,color:#fff",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"n3":["Delay: addDays([%CurrentDateTime%], 7)"],"n5":["Delay: addDays([%CurrentDateTime%], 1)"],"n6":["Microflow: M.ACT_Mail"]}`,
	)
}

func TestWorkflowMermaid_AdHocSubProcess(t *testing.T) {
	adhoc := &workflows.AdHocSubProcessActivity{
		BaseWorkflowActivity: wfBase("adHoc", "Collect documents"),
		CompletionCondition:  "$WorkflowContext/Complete",
		Flows: []*workflows.Flow{
			wfFlow(&workflows.UserTask{BaseWorkflowActivity: wfBase("upload", "Upload")}),
			wfFlow(wfCall("Verify", ""), wfCall("Store", "")),
		},
	}
	assertWorkflowMermaid(t, &workflows.Workflow{Flow: wfFlow(wfStart(), wfCall("Open", ""), adhoc, wfCall("Close", ""), wfEnd())},
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: Open"]`,
		`    subgraph s1["Ad-hoc sub-process: Collect documents"]`,
		`        direction TB`,
		`        n3["User task: Upload"]`,
		`        n4["Call microflow: Verify"]`,
		`        n5["Call microflow: Store"]`,
		`    end`,
		`    n6["Call microflow: Close"]`,
		`    n7([End])`,
		"    n1 --> n2",
		"    n2 --> s1",
		"    n4 --> n5",
		"    s1 --> n6",
		"    n6 --> n7",
		"    style n1 fill:#4CAF50,color:#fff",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"n2":["Microflow: M.ACT_Open"],"n4":["Microflow: M.ACT_Verify"],"n5":["Microflow: M.ACT_Store"],"n6":["Microflow: M.ACT_Close"],"s1":["Completes when: $WorkflowContext/Complete"]}`,
	)
}

func TestWorkflowMermaid_AgentTask(t *testing.T) {
	agent := wfCall("Classify", "Classify")
	agent.IsAgent = true
	agent2 := wfCall("Summarise", "Summarise")
	agent2.IsAgent = true
	assertWorkflowMermaid(t, &workflows.Workflow{Flow: wfFlow(wfStart(), agent, agent2, wfEnd())},
		"flowchart TD",
		`    n1([Start])`,
		`    n2["AI agent task: Classify"]`,
		`    n3["AI agent task: Summarise"]`,
		`    n4([End])`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    n3 --> n4",
		"    style n1 fill:#4CAF50,color:#fff",
		"    classDef agent fill:#7E57C2,color:#fff",
		"    class n2,n3 agent",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"n2":["Microflow: M.ACT_Classify"],"n3":["Microflow: M.ACT_Summarise"]}`,
	)
}

func TestWorkflowMermaid_EventSubProcess(t *testing.T) {
	assertWorkflowMermaid(t, &workflows.Workflow{
		Flow: wfFlow(wfStart(), wfEnd()),
		EventSubProcesses: []*workflows.EventSubProcess{
			{Name: "ESP_Cancel", Caption: "Cancel", Flow: wfFlow(
				&workflows.EventSubProcessStartActivity{BaseWorkflowActivity: wfBase("cancelStart", "Cancel received"), Interrupting: true},
				wfCall("Cancel", ""), wfEnd())},
			{Name: "ESP_Remind", Flow: wfFlow(
				&workflows.EventSubProcessStartActivity{BaseWorkflowActivity: wfBase("remindStart", ""), Timer: true},
				&workflows.JumpToActivity{TargetActivity: "remindStart"})},
		},
	},
		"flowchart TD",
		`    n1([Start])`,
		`    n2([End])`,
		`    subgraph s1["Event sub-process: Cancel"]`,
		`        n3(["Interrupting notification: Cancel received"])`,
		`        n4["Call microflow: Cancel"]`,
		`        n5([End])`,
		`    end`,
		`    subgraph s2["Event sub-process: ESP_Remind"]`,
		`        n6(["Non-interrupting timer"])`,
		`        n7["Jump to: remindStart"]`,
		`    end`,
		"    n1 --> n2",
		"    n3 --> n4",
		"    n4 --> n5",
		"    n6 --> n7",
		"    n7 -.-> n6",
		"    style n1 fill:#4CAF50,color:#fff",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"n4":["Microflow: M.ACT_Cancel"]}`,
	)
}

func TestWorkflowMermaid_NoStoredStartOrEnd(t *testing.T) {
	assertWorkflowMermaid(t, &workflows.Workflow{Flow: wfFlow(&workflows.UserTask{BaseWorkflowActivity: wfBase("", "")})},
		"flowchart TD",
		`    n1([Start])`,
		`    n2["User task"]`,
		`    n3([End])`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    style n1 fill:#4CAF50,color:#fff",
		"",
		"%% @type flowchart",
		"%% @direction TD",
	)
}

func TestWorkflowMermaid_LabelEscaping(t *testing.T) {
	// The whole label is cut to 60 runes, the ellipsis included, before escaping.
	caption := "say \"hi\"\n\t<b> " + strings.Repeat("é", 60)
	call := wfCall("x", caption)
	call.Microflow = ""
	task := &workflows.UserTask{BaseWorkflowActivity: wfBase("t", "T"), Outcomes: []*workflows.UserTaskOutcome{{Value: "a<b\n\"c\""}}}
	assertWorkflowMermaid(t, &workflows.Workflow{Flow: wfFlow(wfStart(), call, task, wfEnd())},
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: say #quot;hi#quot; #lt;b#gt; `+strings.Repeat("é", 28)+`..."]`,
		`    n3["User task: T"]`,
		`    n4([End])`,
		"    n1 --> n2",
		"    n2 --> n3",
		`    n3 -->|"a#lt;b #quot;c#quot;"| n4`,
		"    style n1 fill:#4CAF50,color:#fff",
		"",
		"%% @type flowchart",
		"%% @direction TD",
	)
}

func TestWorkflowMermaid_PrefersLiveDocument(t *testing.T) {
	excluded := &workflows.Workflow{Name: "WF", Excluded: true, Flow: wfFlow(wfCall("Old", ""))}
	live := &workflows.Workflow{Name: "WF", Flow: wfFlow(wfCall("New", ""))}
	h, mb := wfMermaidBackend(excluded, live)
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))
	assertNoError(t, describeMermaid(ctx, "workflow", "M.WF"))
	assertContainsStr(t, buf.String(), "Call microflow: New")
}

func TestWorkflowMermaid_NotFound(t *testing.T) {
	h, mb := wfMermaidBackend()
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
	err := describeMermaid(ctx, "workflow", "M.NoSuch")
	assertError(t, err)
	var notFound *mdlerrors.NotFoundError
	if !errors.As(err, &notFound) {
		t.Errorf("want a NotFoundError, got %v", err)
	}
}

func TestDescribeWorkflow_AdHocSubProcess(t *testing.T) {
	wf := &workflows.Workflow{Name: "WF", Flow: wfFlow(wfStart(),
		&workflows.AdHocSubProcessActivity{BaseWorkflowActivity: wfBase("adHoc", "Collect")},
		&workflows.AdHocSubProcessActivity{BaseWorkflowActivity: wfBase("adHoc2", "")},
		wfEnd())}
	h, mb := wfMermaidBackend(wf)
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
	out, _, err := describeWorkflowToString(ctx, ast.QualifiedName{Module: "M", Name: "WF"})
	assertNoError(t, err)
	// Stated since ako/mxcli#3229, no longer a comment.
	// `adHoc` is quoted: it spells the keyword ADHOC.
	assertContainsStr(t, out, "  adhoc subprocess \"adHoc\" caption 'Collect';\n")
	assertContainsStr(t, out, "  adhoc subprocess adHoc2; -- adHoc2\n")
}

// Studio Pro's default caption for an activity is its kind, which would
// otherwise be printed twice.
func TestWorkflowMermaidKind_DefaultCaptionIsNotRepeated(t *testing.T) {
	for _, tc := range []struct{ kind, caption, want string }{
		{"Ad-hoc sub-process", "Ad-hoc sub-process", "Ad-hoc sub-process"},
		{"User task", "User Task", "User task"},
		{"User task", "Review", "User task: Review"},
		{"User task", " ", "User task"},
	} {
		if got := workflowMermaidKind(tc.kind, tc.caption); got != tc.want {
			t.Errorf("workflowMermaidKind(%q, %q) = %q, want %q", tc.kind, tc.caption, got, tc.want)
		}
	}
}
