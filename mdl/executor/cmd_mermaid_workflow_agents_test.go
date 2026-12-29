// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"errors"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/sdk/agenteditor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

func wfDoc(qn string) *agenteditor.DocRef { return &agenteditor.DocRef{QualifiedName: qn} }

func wfAgent(name string) *agenteditor.Agent { return &agenteditor.Agent{Name: name} }

func wfToolOf(name, toolType, doc string) agenteditor.AgentTool {
	return agenteditor.AgentTool{Name: name, Enabled: true, ToolType: toolType, Document: wfDoc(doc)}
}

// wfMf is a microflow of module M running the given actions one after another.
func wfMf(name string, actions ...microflows.MicroflowAction) *microflows.Microflow {
	oc := &microflows.MicroflowObjectCollection{}
	for _, a := range actions {
		oc.Objects = append(oc.Objects, &microflows.ActionActivity{Action: a})
	}
	return &microflows.Microflow{Name: name, ObjectCollection: oc}
}

func wfLoop(mf *microflows.Microflow) *microflows.Microflow {
	mf.ObjectCollection = &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{
		&microflows.LoopedActivity{ObjectCollection: mf.ObjectCollection},
	}}
	return mf
}

func wfJavaCall(values ...microflows.CodeActionParameterValue) microflows.MicroflowAction {
	a := &microflows.JavaActionCallAction{JavaAction: "AgentCommons.Call"}
	for _, v := range values {
		a.ParameterMappings = append(a.ParameterMappings, &microflows.JavaActionParameterMapping{Value: v})
	}
	return a
}

func wfBlob(qn string) microflows.CodeActionParameterValue {
	return &microflows.CustomBlobDocumentCodeActionParameterValue{CustomDocument: qn}
}

// wfRuns is the Java action call that runs the given agent.
func wfRuns(agent string) microflows.MicroflowAction { return wfJavaCall(wfBlob(agent)) }

func wfSubCall(qn string) microflows.MicroflowAction {
	return &microflows.MicroflowCallAction{MicroflowCall: &microflows.MicroflowCall{Microflow: qn}}
}

func wfAgentBackend(wf *workflows.Workflow, agents []*agenteditor.Agent, mfs ...*microflows.Microflow) (*ContainerHierarchy, *mock.MockBackend) {
	wf.Name = "WF"
	h, mb := wfMermaidBackend(wf)
	for _, a := range agents {
		a.ContainerID = wf.ContainerID
	}
	for _, mf := range mfs {
		mf.ContainerID = wf.ContainerID
	}
	mb.ListAgentEditorAgentsFunc = func() ([]*agenteditor.Agent, error) { return agents, nil }
	mb.ListMicroflowsFunc = func() ([]*microflows.Microflow, error) { return mfs, nil }
	return h, mb
}

func renderWfAgents(t *testing.T, h *ContainerHierarchy, mb *mock.MockBackend) string {
	t.Helper()
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))
	assertNoError(t, describeMermaid(ctx, "workflow", "M.WF"))
	return buf.String()
}

func assertWfOutput(t *testing.T, got string, want ...string) {
	t.Helper()
	if expected := strings.Join(want, "\n") + "\n"; got != expected {
		t.Errorf("output mismatch\n--- got ---\n%s\n--- want ---\n%s", got, expected)
	}
}

const (
	wfStartStyle    = "    style n1 fill:#4CAF50,color:#fff"
	wfTaskClassDef  = "    classDef agent fill:#7E57C2,color:#fff"
	wfAgentClassDef = "    classDef agentDoc fill:#D1C4E9,stroke:#7E57C2,color:#222"
	wfResClassDef   = "    classDef resource fill:#F5F5F5,stroke:#7E57C2,color:#222"
)

func wfAgentTask(name string) *workflows.CallMicroflowTask {
	task := wfCall(name, name)
	task.IsAgent = true
	return task
}

// (a) an agent with its model, a knowledge base, an MCP service and a tool.
func TestWorkflowMermaidAgents_Resources(t *testing.T) {
	agent := wfAgent("Classifier")
	agent.UsageType = "Task"
	agent.Entity = wfDoc("M.Order")
	agent.ToolChoice = "auto"
	agent.Description = "Sorts orders"
	agent.SystemPrompt = "SECRET system"
	agent.UserPrompt = "SECRET user"
	agent.Model = wfDoc("M.Gpt")
	agent.SelectedModel = &agenteditor.SelectedModel{ID: "gpt-x", Name: "GPT X"}
	tool := wfToolOf("lookupOrder", "Microflow", "M.Tool_Lookup")
	tool.Description = "Finds an order"
	tool.UserAccessApproval = "UserConfirmationRequired"
	mcp := wfToolOf("search", "MCP", "M.Search")
	mcp.UserAccessApproval = "VisibleForUser"
	mcp.Description = "Searches"
	agent.Tools = []agenteditor.AgentTool{tool, mcp}
	agent.KBTools = []agenteditor.AgentKBTool{{Name: "kb", Enabled: true, Document: wfDoc("M.Policies"),
		CollectionIdentifier: "policies", Description: "Company policies"}}

	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfStart(), wfAgentTask("Classify"), wfEnd())},
		[]*agenteditor.Agent{agent}, wfMf("ACT_Classify", wfRuns("M.Classifier")), wfMf("Tool_Lookup"))
	got := renderWfAgents(t, h, mb)
	assertWfOutput(t, got,
		"flowchart TD",
		`    n1([Start])`,
		`    n2["AI agent task: Classify"]`,
		`    n3([End])`,
		`    a1("Agent: Classifier")`,
		`    r1[/"Model: Gpt (GPT X)"/]`,
		`    r2[("Knowledge base: Policies")]`,
		`    r3{{"MCP service: Search"}}`,
		`    r4["Tool: lookupOrder"]`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    n2 --- a1",
		"    a1 --- r1",
		"    a1 --- r2",
		"    a1 --- r3",
		"    a1 --- r4",
		wfStartStyle,
		wfTaskClassDef,
		"    class n2 agent",
		wfAgentClassDef,
		"    class a1 agentDoc",
		wfResClassDef,
		"    class r1,r2,r3,r4 resource",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"a1":["Agent: M.Classifier","Usage type: Task","Context entity: M.Order","Tool choice: auto","Description: Sorts orders"],`+
			`"n2":["Microflow: M.ACT_Classify"],`+
			`"r1":["Model: M.Gpt","Selected model: GPT X"],`+
			`"r2":["Knowledge base: M.Policies","Collection: policies","Description: Company policies"],`+
			`"r3":["MCP service: M.Search","Description: Searches"],`+
			`"r4":["Microflow: M.Tool_Lookup","Approval: the user confirms each call","Description: Finds an order"]}`,
	)
}

// (b) the call is in a loop of a sub-microflow, itself called from a loop; a
// microflow passed to a Java action is followed too, and cycles end.
func TestWorkflowMermaidAgents_SubMicroflowsAndLoops(t *testing.T) {
	first, second := wfAgent("First"), wfAgent("Second")
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfStart(), wfCall("Run", ""), wfEnd())},
		[]*agenteditor.Agent{first, second},
		wfLoop(wfMf("ACT_Run", wfSubCall("M.SUB"), wfSubCall("M.Missing"),
			wfJavaCall(&microflows.MicroflowParameterValue{Microflow: "M.Callback"}))),
		wfLoop(wfMf("SUB", wfSubCall("M.ACT_Run"), wfRuns("M.First"))),
		wfMf("Callback", wfRuns("M.Second"), wfRuns("M.First")))
	assertWfOutput(t, renderWfAgents(t, h, mb),
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: Run"]`,
		`    n3([End])`,
		`    a1("Agent: First")`,
		`    a2("Agent: Second")`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    n2 --- a1",
		"    n2 --- a2",
		wfStartStyle,
		wfAgentClassDef,
		"    class a1,a2 agentDoc",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"a1":["Agent: M.First","Model: not set"],"a2":["Agent: M.Second","Model: not set"],"n2":["Microflow: M.ACT_Run"]}`,
	)
}

// (c) two steps share an agent, two agents share a model.
func TestWorkflowMermaidAgents_SharedNodes(t *testing.T) {
	one, two := wfAgent("One"), wfAgent("Two")
	for _, a := range []*agenteditor.Agent{one, two} {
		a.Model = wfDoc("M.Gpt")
		a.SelectedModel = &agenteditor.SelectedModel{ID: "gpt-x"}
	}
	again := wfCall("Again", "Again")
	again.Microflow = "M.ACT_Run"
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfStart(), wfCall("Run", ""), again, wfEnd())},
		[]*agenteditor.Agent{one, two}, wfMf("ACT_Run", wfRuns("M.One"), wfRuns("M.Two")))
	assertWfOutput(t, renderWfAgents(t, h, mb),
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: Run"]`,
		`    n3["Call microflow: Again"]`,
		`    n4([End])`,
		`    a1("Agent: One")`,
		`    r1[/"Model: Gpt (gpt-x)"/]`,
		`    a2("Agent: Two")`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    n3 --> n4",
		"    n2 --- a1",
		"    a1 --- r1",
		"    n2 --- a2",
		"    a2 --- r1",
		"    n3 --- a1",
		"    n3 --- a2",
		wfStartStyle,
		wfAgentClassDef,
		"    class a1,a2 agentDoc",
		wfResClassDef,
		"    class r1 resource",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"a1":["Agent: M.One"],"a2":["Agent: M.Two"],"n2":["Microflow: M.ACT_Run"],"n3":["Microflow: M.ACT_Run"],"r1":["Model: M.Gpt","Selected model: gpt-x"]}`,
	)
}

// (d) an agent as a tool, and a tool microflow that runs agents, back to the
// first included.
func TestWorkflowMermaidAgents_AgentsAsToolsAndCycle(t *testing.T) {
	front, back, third := wfAgent("Front"), wfAgent("Back"), wfAgent("Third")
	front.Tools = []agenteditor.AgentTool{wfToolOf("delegate", "", "M.Back")}
	back.Tools = []agenteditor.AgentTool{wfToolOf("escalate", "Microflow", "M.Tool_Escalate")}
	third.Tools = []agenteditor.AgentTool{wfToolOf("return", "", "M.Front")}
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfStart(), wfAgentTask("Run"), wfEnd())},
		[]*agenteditor.Agent{front, back, third},
		wfMf("ACT_Run", wfRuns("M.Front")),
		wfMf("Tool_Escalate", wfRuns("M.Third"), wfRuns("M.Front")))
	assertWfOutput(t, renderWfAgents(t, h, mb),
		"flowchart TD",
		`    n1([Start])`,
		`    n2["AI agent task: Run"]`,
		`    n3([End])`,
		`    a1("Agent: Front")`,
		`    a2("Agent: Back")`,
		`    r1["Tool: escalate"]`,
		`    a3("Agent: Third")`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    n2 --- a1",
		"    a1 --- a2",
		"    a2 --- r1",
		"    r1 --- a3",
		"    a3 --- a1",
		"    r1 --- a1",
		wfStartStyle,
		wfTaskClassDef,
		"    class n2 agent",
		wfAgentClassDef,
		"    class a1,a2,a3 agentDoc",
		wfResClassDef,
		"    class r1 resource",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"a1":["Agent: M.Front","Model: not set"],"a2":["Agent: M.Back","Model: not set"],"a3":["Agent: M.Third","Model: not set"],"n2":["Microflow: M.ACT_Run"],"r1":["Microflow: M.Tool_Escalate"]}`,
	)
}

// Lines without arrows have no direction, so two agents using each other are
// linked once, and an enabled use wins over a disabled one.
func TestWorkflowMermaidAgents_MutualAgentsLinkOnce(t *testing.T) {
	one, two := wfAgent("One"), wfAgent("Two")
	off := wfToolOf("two", "", "M.Two")
	off.Enabled = false
	one.Tools = []agenteditor.AgentTool{off}
	two.Tools = []agenteditor.AgentTool{wfToolOf("one", "", "M.One")}
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfCall("Run", ""))},
		[]*agenteditor.Agent{one, two}, wfMf("ACT_Run", wfRuns("M.One")))
	got := renderWfAgents(t, h, mb)
	assertContainsStr(t, got, "    a1 --- a2\n")
	if strings.Contains(got, "a2 --- a1") || strings.Contains(got, "disabled") {
		t.Errorf("want one enabled link between the agents:\n%s", got)
	}
}

// (e) disabled tools keep the marker when the name is cut.
func TestWorkflowMermaidAgents_DisabledAndUnnamed(t *testing.T) {
	long := strings.Repeat("x", 80)
	one, two := wfAgent("One"), wfAgent("Two")
	tool := wfToolOf(long, "Microflow", "M.Tool_Long")
	tool.Enabled = false
	tool.UserAccessApproval = "UserConfirmationRequired"
	sub := wfToolOf("two", "", "M.Two")
	sub.Enabled = false
	mcp := wfToolOf("", "MCP", "M.Search")
	mcp.Enabled = false
	one.Tools = []agenteditor.AgentTool{
		tool, sub, mcp,
		wfToolOf("", "Nanoflow", "M.Tool_Nano"),
		{Name: "bare", Enabled: true},
		{Enabled: true},
		{Enabled: true, Document: wfDoc("")},
	}
	one.KBTools = []agenteditor.AgentKBTool{
		{Name: "kb", Document: wfDoc("M." + long)},
		{Name: "loose", Enabled: true},
		{Enabled: true},
	}
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfStart(), wfCall("Run", ""), wfEnd())},
		[]*agenteditor.Agent{one, two}, wfMf("ACT_Run", wfRuns("M.One")))
	assertWfOutput(t, renderWfAgents(t, h, mb),
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: Run"]`,
		`    n3([End])`,
		`    a1("Agent: One")`,
		`    r1[("Knowledge base: `+strings.Repeat("x", 30)+`... (disabled)")]`,
		`    r2[("Knowledge base: loose")]`,
		`    r3{{"MCP service: Search (disabled)"}}`,
		`    a2("Agent: Two")`,
		`    r4["Tool: `+strings.Repeat("x", 40)+`... (disabled)"]`,
		`    r5["Tool: Tool_Nano"]`,
		`    r6["Tool: bare"]`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    n2 --- a1",
		"    a1 --- r1",
		"    a1 --- r2",
		"    a1 --- r3",
		`    a1 ---|"disabled"| a2`,
		"    a1 --- r4",
		"    a1 --- r5",
		"    a1 --- r6",
		wfStartStyle,
		wfAgentClassDef,
		"    class a1,a2 agentDoc",
		wfResClassDef,
		"    class r1,r2,r3,r4,r5,r6 resource",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"a1":["Agent: M.One","Model: not set"],"a2":["Agent: M.Two","Model: not set"],"n2":["Microflow: M.ACT_Run"],`+
			`"r1":["Knowledge base: M.`+long+`"],`+
			`"r3":["MCP service: M.Search"],`+
			`"r4":["Microflow: M.Tool_Long","Approval: the user confirms each call"],`+
			`"r5":["Nanoflow: M.Tool_Nano"]}`,
	)
}

// (f) a call microflow step that is no agent task, and a system task.
func TestWorkflowMermaidAgents_PlainSteps(t *testing.T) {
	system := &workflows.SystemTask{BaseWorkflowActivity: wfBase("sys", "Sync"), Microflow: "M.ACT_Sync"}
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfStart(), wfCall("Run", ""), system, wfEnd())},
		[]*agenteditor.Agent{wfAgent("One")},
		wfMf("ACT_Run", wfRuns("M.One")), wfMf("ACT_Sync", wfRuns("M.One")))
	assertWfOutput(t, renderWfAgents(t, h, mb),
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: Run"]`,
		`    n3["Call microflow: Sync"]`,
		`    n4([End])`,
		`    a1("Agent: One")`,
		"    n1 --> n2",
		"    n2 --> n3",
		"    n3 --> n4",
		"    n2 --- a1",
		"    n3 --- a1",
		wfStartStyle,
		wfAgentClassDef,
		"    class a1 agentDoc",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"a1":["Agent: M.One","Model: not set"],"n2":["Microflow: M.ACT_Run"],"n3":["Microflow: M.ACT_Sync"]}`,
	)
}

// (g) without agents the microflows are not read, and without a step that calls
// a microflow neither are the agents.
func TestWorkflowMermaidAgents_NoneToShow(t *testing.T) {
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfStart(), wfCall("Run", ""), wfEnd())}, nil)
	mb.ListMicroflowsFunc = func() ([]*microflows.Microflow, error) {
		t.Error("ListMicroflows called in a project without agents")
		return nil, nil
	}
	assertWfOutput(t, renderWfAgents(t, h, mb),
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: Run"]`,
		`    n3([End])`,
		"    n1 --> n2",
		"    n2 --> n3",
		wfStartStyle,
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"n2":["Microflow: M.ACT_Run"]}`,
	)

	h, mb = wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfStart(), wfEnd())}, nil)
	mb.ListAgentEditorAgentsFunc = func() ([]*agenteditor.Agent, error) {
		t.Error("ListAgentEditorAgents called for a workflow that calls no microflow")
		return nil, nil
	}
	renderWfAgents(t, h, mb)
}

// (h) when the agents cannot be read the workflow is still drawn.
func TestWorkflowMermaidAgents_ReadFailure(t *testing.T) {
	want := []string{
		"flowchart TD",
		`    n1([Start])`,
		`    n2["Call microflow: Run"]`,
		`    n3([End])`,
		"    n1 --> n2",
		"    n2 --> n3",
		wfStartStyle,
		"",
		"%% @type flowchart",
		"%% @direction TD",
		"%% Agents are not shown: not supported here",
		`%% @nodeinfo {"n2":["Microflow: M.ACT_Run"]}`,
	}
	wf := func() *workflows.Workflow {
		return &workflows.Workflow{Flow: wfFlow(wfStart(), wfCall("Run", ""), wfEnd())}
	}
	h, mb := wfAgentBackend(wf(), nil)
	mb.ListAgentEditorAgentsFunc = func() ([]*agenteditor.Agent, error) {
		return nil, errors.New("not supported\n\there")
	}
	assertWfOutput(t, renderWfAgents(t, h, mb), want...)

	h, mb = wfAgentBackend(wf(), []*agenteditor.Agent{wfAgent("One")})
	mb.ListMicroflowsFunc = func() ([]*microflows.Microflow, error) { return nil, errors.New("not supported here") }
	assertWfOutput(t, renderWfAgents(t, h, mb), want...)
}

// (i) agent tasks inside an ad-hoc sub-process and on a boundary event path.
func TestWorkflowMermaidAgents_NestedSteps(t *testing.T) {
	adhoc := &workflows.AdHocSubProcessActivity{
		BaseWorkflowActivity: wfBase("adHoc", "Collect"),
		Flows:                []*workflows.Flow{wfFlow(wfAgentTask("Inside"))},
	}
	review := &workflows.UserTask{BaseWorkflowActivity: wfBase("review", "Review"), BoundaryEvents: []*workflows.BoundaryEvent{
		{EventType: "InterruptingTimer", Caption: "Late", Flow: wfFlow(wfAgentTask("Late"))},
	}}
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfStart(), adhoc, review, wfEnd())},
		[]*agenteditor.Agent{wfAgent("One"), wfAgent("Two")},
		wfMf("ACT_Inside", wfRuns("M.One")), wfMf("ACT_Late", wfRuns("M.Two")))
	assertWfOutput(t, renderWfAgents(t, h, mb),
		"flowchart TD",
		`    n1([Start])`,
		`    subgraph s1["Ad-hoc sub-process: Collect"]`,
		`        direction TB`,
		`        n2["AI agent task: Inside"]`,
		`    end`,
		`    n3["User task: Review"]`,
		`    n4(["Timer: Late"])`,
		`    n5["AI agent task: Late"]`,
		`    n6([End])`,
		`    a1("Agent: One")`,
		`    a2("Agent: Two")`,
		"    n1 --> s1",
		"    s1 --> n3",
		"    n3 -.-> n4",
		"    n4 --> n5",
		"    n3 --> n6",
		"    n2 --- a1",
		"    n5 --- a2",
		wfStartStyle,
		wfTaskClassDef,
		"    class n2,n5 agent",
		wfAgentClassDef,
		"    class a1,a2 agentDoc",
		"",
		"%% @type flowchart",
		"%% @direction TD",
		`%% @nodeinfo {"a1":["Agent: M.One","Model: not set"],"a2":["Agent: M.Two","Model: not set"],"n2":["Microflow: M.ACT_Inside"],"n5":["Microflow: M.ACT_Late"]}`,
	)
}

// (j) the parameter type is shared with models and knowledge bases, and prompts
// are not printed.
func TestWorkflowMermaidAgents_OtherBlobDocumentsAndPrompts(t *testing.T) {
	agent := wfAgent("One")
	agent.SystemPrompt, agent.UserPrompt = "SECRET system", "SECRET user"
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfCall("Run", ""))},
		[]*agenteditor.Agent{agent},
		wfMf("ACT_Run", wfJavaCall(wfBlob("M.Gpt"), wfBlob("M.One"), wfBlob(""))))
	got := renderWfAgents(t, h, mb)
	assertContainsStr(t, got, "    n2 --- a1\n")
	assertContainsStr(t, got, "    class a1 agentDoc\n")
	for _, unwanted := range []string{"SECRET", "Gpt", "a2"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("output must not contain %q:\n%s", unwanted, got)
		}
	}
}

// (k) an excluded document loses to the live one of the same name.
func TestWorkflowMermaidAgents_PrefersLiveDocuments(t *testing.T) {
	for _, excludedFirst := range []bool{true, false} {
		old, live := wfAgent("One"), wfAgent("One")
		old.Excluded, old.Description = true, "Old"
		live.Description = "Live"
		agents := []*agenteditor.Agent{old, live}
		oldMf, liveMf := wfMf("ACT_Run"), wfMf("ACT_Run", wfRuns("M.One"))
		oldMf.Excluded = true
		mfs := []*microflows.Microflow{oldMf, liveMf}
		if !excludedFirst {
			agents = []*agenteditor.Agent{live, old}
			mfs = []*microflows.Microflow{liveMf, oldMf}
		}
		h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfCall("Run", ""))}, agents, mfs...)
		got := renderWfAgents(t, h, mb)
		assertContainsStr(t, got, `"Description: Live"`)
		if strings.Contains(got, "Old") {
			t.Errorf("excluded first %v: excluded agent used:\n%s", excludedFirst, got)
		}
	}
}

// (l) the output does not depend on map order.
func TestWorkflowMermaidAgents_Deterministic(t *testing.T) {
	one, two := wfAgent("One"), wfAgent("Two")
	one.Model, two.Model = wfDoc("M.Gpt"), wfDoc("M.Other")
	one.Tools = []agenteditor.AgentTool{wfToolOf("a", "", "M.Two"), wfToolOf("b", "MCP", "M.S"), wfToolOf("c", "Microflow", "M.T")}
	two.KBTools = []agenteditor.AgentKBTool{{Name: "kb", Enabled: true, Document: wfDoc("M.KB")}}
	h, mb := wfAgentBackend(&workflows.Workflow{Flow: wfFlow(wfAgentTask("Run"), wfCall("Also", ""))},
		[]*agenteditor.Agent{one, two},
		wfMf("ACT_Run", wfRuns("M.One")), wfMf("ACT_Also", wfRuns("M.Two")), wfMf("T", wfRuns("M.Two")))
	first := renderWfAgents(t, h, mb)
	for range 20 {
		if got := renderWfAgents(t, h, mb); got != first {
			t.Fatalf("output differs between runs:\n%s\n---\n%s", first, got)
		}
	}
}
