// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func (f *fixture) agent(qn string) {
	f.exec(`INSERT INTO agents_data (Id, Name, QualifiedName, ModuleName) VALUES (?, ?, ?, ?)`,
		f.id(), shortName(qn), qn, moduleOf(qn))
}

// agentTool writes the tools row and the edge the catalog builder writes with
// it: disabled tools get their edge too.
func (f *fixture) agentTool(agent, name, toolType, doc string, enabled bool, approval string) {
	f.exec(`INSERT INTO agent_tools_data (Id, Agent, ModuleName, Name, ToolType, Document, Enabled, UserAccessApproval)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, f.id(), agent, moduleOf(agent), name, toolType, doc, enabled, approval)
	switch toolType {
	case "MCP":
		f.ref(agent, "AGENT", doc, "CONSUMED_MCP_SERVICE", "tool")
	case "Agent":
		f.ref(agent, "AGENT", doc, "AGENT", "call")
	default:
		f.ref(agent, "AGENT", doc, "MICROFLOW", "call")
	}
}

func (f *fixture) agentKB(agent, name, kb string, enabled bool) {
	f.exec(`INSERT INTO agent_knowledge_bases_data (Id, Agent, ModuleName, Name, KnowledgeBase, Enabled)
		VALUES (?, ?, ?, ?, ?, ?)`, f.id(), agent, moduleOf(agent), name, kb, enabled)
	f.ref(agent, "AGENT", kb, "KNOWLEDGE_BASE", "tool")
}

func (f *fixture) mcpServer(qn string, authEnabled bool, authMf string, tools ...string) {
	f.exec(`INSERT INTO published_mcp_services_data (Id, Name, QualifiedName, ModuleName, AuthenticationEnabled, AuthenticationMicroflow, ToolCount)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, f.id(), shortName(qn), qn, moduleOf(qn), authEnabled, authMf, len(tools))
	for _, t := range tools {
		f.ref(qn, "PUBLISHED_MCP_SERVICE", t, "MICROFLOW", "publish")
	}
	if authMf != "" {
		f.ref(qn, "PUBLISHED_MCP_SERVICE", authMf, "MICROFLOW", "publish")
	}
}

func (f *fixture) agentActivity(mf, actionType, serviceRef, actionRef, entityRef string) {
	f.exec(`INSERT INTO activities_data (Id, MicroflowQualifiedName, ModuleName, ActivityType, ActionType, ServiceRef, ActionRef, EntityRef)
		VALUES (?, ?, ?, 'ActionActivity', ?, ?, ?, ?)`, f.id(), mf, moduleOf(mf), actionType, serviceRef, actionRef, entityRef)
}

func (f *fixture) does(mf, kind, entity string) { f.ref(mf, "MICROFLOW", entity, "ENTITY", kind) }

func shopFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.module("Shop", "")
	f.module("GenAICommons", "Marketplace")
	f.entity("Shop.Order", "PERSISTENT", "")
	f.entity("Shop.Draft", "NON_PERSISTENT", "")
	f.entity("Shop.Log", "PERSISTENT", "")
	f.agent("Shop.Helper")
	return f
}

func collectShop(t *testing.T, f *fixture, code ...CodeTool) *AgentsData {
	t.Helper()
	d, err := CollectAgents(f.cat, AgentsInput{CodeTools: code})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func entryOf(t *testing.T, d *AgentsData, name string) AgentEntry {
	t.Helper()
	for _, e := range d.Agents {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no entry %s in %+v", name, d.Agents)
	return AgentEntry{}
}

func toolOf(t *testing.T, e AgentEntry, name string) AgentTool {
	t.Helper()
	for _, x := range e.Tools {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("no tool %s in %+v", name, e.Tools)
	return AgentTool{}
}

// effectsOf lists a tool's effects as "kind target", with marks.
func effectsOf(x AgentTool) string {
	var out []string
	for _, e := range x.Effects {
		s := e.Kind + " " + e.Target
		if e.MayRun {
			s += " [may " + e.HandlerOn + "]"
		}
		if e.InModule != "" {
			s += " [in " + e.InModule + "]"
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

func pathOf(t *testing.T, x AgentTool, kind, target string) string {
	t.Helper()
	for _, e := range x.Effects {
		if e.Kind == kind && e.Target == target {
			return strings.Join(e.Path, " > ")
		}
	}
	t.Fatalf("no %s %s in %s", kind, target, effectsOf(x))
	return ""
}

func TestAgentsChainReachesSecondAgent(t *testing.T) {
	f := shopFixture(t)
	f.agent("Shop.Checker")
	f.microflow("Shop.Tool_Check", true, "")
	f.agentTool("Shop.Helper", "Check", "Microflow", "Shop.Tool_Check", true, "UserConfirmationRequired")
	f.ref("Shop.Tool_Check", "MICROFLOW", "Shop.Checker", "AGENT", "call")
	f.ref("Shop.Tool_Check", "MICROFLOW", "AgentEditorCommons.Agent_CallDocument", "JAVA_ACTION", "call")
	f.agentTool("Shop.Checker", "Weather", "MCP", "Shop.Weather", true, "")
	f.ref("Shop.Helper", "AGENT", "Shop.Model", "AI_MODEL", "model")
	f.ref("Shop.SUB_Run", "MICROFLOW", "Shop.Helper", "AGENT", "call")
	d := collectShop(t, f)

	e := entryOf(t, d, "Shop.Helper")
	if e.Kind != KindAgent || e.Model != "Shop.Model" || strings.Join(e.RunBy, ",") != "Shop.SUB_Run" {
		t.Errorf("entry: %+v", e)
	}
	x := toolOf(t, e, "Check")
	if got := pathOf(t, x, EffectSends, "Shop.Weather"); got != "Shop.Tool_Check > Shop.Checker > Shop.Weather" {
		t.Errorf("path: %s", got)
	}
	if strings.Contains(effectsOf(x), EffectOpaque) {
		t.Errorf("the Java action running a followed agent is not opaque: %s", effectsOf(x))
	}
	if x.Approval != "UserConfirmationRequired" || !x.ApprovalApplies || x.EntityAccess == nil || !*x.EntityAccess {
		t.Errorf("facts: %+v", x)
	}
}

func TestAgentsCallDocumentWithoutAgentIsOpaque(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Tool", false, "")
	f.agentTool("Shop.Helper", "T", "Microflow", "Shop.Tool", true, "")
	f.ref("Shop.Tool", "MICROFLOW", "AgentEditorCommons.Agent_CallDocument", "JAVA_ACTION", "call")
	f.ref("Shop.Tool", "MICROFLOW", "Shop.Mail", "JAVASCRIPT_ACTION", "call")
	x := toolOf(t, entryOf(t, collectShop(t, f), "Shop.Helper"), "T")
	got := effectsOf(x)
	mustContain(t, got, "opaque AgentEditorCommons.Agent_CallDocument", "opaque Shop.Mail")
}

func TestAgentsDisabledToolsAreNotTraced(t *testing.T) {
	f := shopFixture(t)
	f.agent("Shop.Inner")
	f.agentTool("Shop.Helper", "Off", "Microflow", "Shop.Off", false, "")
	f.agentTool("Shop.Helper", "Nested", "Agent", "Shop.Inner", true, "")
	f.agentKB("Shop.Helper", "Docs", "Shop.Docs", false)
	f.agentTool("Shop.Inner", "Gone", "Microflow", "Shop.Gone", false, "")
	f.agentTool("Shop.Inner", "Kept", "Microflow", "Shop.Kept", true, "")
	for _, mf := range []string{"Shop.Off", "Shop.Gone", "Shop.Kept"} {
		f.does(mf, "retrieve", "Shop.Order")
		f.does(mf, "commit", mf+"Entity")
	}
	e := entryOf(t, collectShop(t, f), "Shop.Helper")
	off := toolOf(t, e, "Off")
	if !off.Disabled || len(off.Effects) != 0 {
		t.Errorf("disabled tool: %+v", off)
	}
	if docs := toolOf(t, e, "Docs"); !docs.Disabled || len(docs.Effects) != 0 {
		t.Errorf("disabled knowledge base: %+v", docs)
	}
	got := effectsOf(toolOf(t, e, "Nested"))
	mustContain(t, got, "saves Shop.KeptEntity")
	if strings.Contains(got, "GoneEntity") {
		t.Errorf("a nested agent's disabled tool was traced: %s", got)
	}
}

func TestAgentsCycleEnds(t *testing.T) {
	f := shopFixture(t)
	f.agent("Shop.Other")
	f.agentTool("Shop.Helper", "Other", "Agent", "Shop.Other", true, "")
	f.agentTool("Shop.Other", "Back", "Agent", "Shop.Helper", true, "")
	f.agentKB("Shop.Other", "Docs", "Shop.Docs", true)
	e := entryOf(t, collectShop(t, f), "Shop.Helper")
	x := toolOf(t, e, "Other")
	if got := pathOf(t, x, EffectReads, "Shop.Docs"); got != "Shop.Other > Shop.Docs" {
		t.Errorf("path: %s", got)
	}
}

func TestAgentsDataEffects(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Tool", false, "")
	f.agentTool("Shop.Helper", "T", "Microflow", "Shop.Tool", true, "")
	f.does("Shop.Tool", "change", "Shop.Order") // change only
	f.does("Shop.Tool", "create", "Shop.Log")
	f.does("Shop.Tool", "commit", "Shop.Log")
	f.does("Shop.Tool", "create", "Shop.Draft")
	f.does("Shop.Tool", "commit", "Shop.Draft") // never saved
	f.does("Shop.Tool", "delete", "Shop.Order")
	f.ref("Shop.Tool", "MICROFLOW", "Shop.Order_Customer", "ASSOCIATION", "retrieve")
	f.ref("Shop.Tool", "MICROFLOW", "Shop.WF", "WORKFLOW", "call")
	f.ref("Shop.Tool", "MICROFLOW", "Shop.Api.Get", "REST_OPERATION", "call")
	f.agentActivity("Shop.Tool", "RestOperationCallAction", "", "", "")
	f.agentActivity("Shop.Tool", "RestCallAction", "", "Shop.ImportThing", "")
	f.agentActivity("Shop.Tool", "CallExternalAction", "Shop.Erp", "Post", "")
	f.agentActivity("Shop.Tool", "ExecuteDatabaseQueryAction", "", "", "")
	f.agentActivity("Shop.Tool", "CommitObjectsAction", "", "", "")
	x := toolOf(t, entryOf(t, collectShop(t, f), "Shop.Helper"), "T")
	got := effectsOf(x)
	mustContain(t, got, "edits Shop.Order", "edits Shop.Draft", "saves Shop.Log", "deletes Shop.Order",
		"reads Shop.Order_Customer", "starts Shop.WF", "sends Shop.Api.Get", "sends REST call",
		"sends Shop.Erp.Post", "sends database query", "saves an object whose type is not known here")
	for _, no := range []string{"saves Shop.Draft", "edits Shop.Log", "saves Shop.Order", "Shop.ImportThing", "sends REST operation"} {
		if strings.Contains(got, no) {
			t.Errorf("unexpected %q in %s", no, got)
		}
	}
}

func TestAgentsEventHandlersMayRun(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Tool", false, "")
	f.agentTool("Shop.Helper", "T", "Microflow", "Shop.Tool", true, "")
	f.does("Shop.Tool", "commit", "Shop.Order")
	f.ref("Shop.Order", "ENTITY", "Shop.BCo", "MICROFLOW", "event")
	f.does("Shop.BCo", "commit", "Shop.Log")
	// The handler path to Shop.Audit is shorter than the definite one; the
	// definite one wins.
	f.call("Shop.BCo", "Shop.Audit")
	f.call("Shop.Tool", "Shop.A")
	f.call("Shop.A", "Shop.B")
	f.call("Shop.B", "Shop.C")
	f.call("Shop.C", "Shop.Audit")
	f.does("Shop.Audit", "retrieve", "Shop.Log")
	x := toolOf(t, entryOf(t, collectShop(t, f), "Shop.Helper"), "T")
	got := effectsOf(x)
	mustContain(t, got, "saves Shop.Log [may Shop.Order]", "reads Shop.Log")
	if strings.Contains(got, "reads Shop.Log [may") {
		t.Errorf("a definite path was marked may run: %s", got)
	}
	if p := pathOf(t, x, EffectSaves, "Shop.Log"); p != "Shop.Tool > Shop.BCo > Shop.Log" {
		t.Errorf("path: %s", p)
	}
}

func TestAgentsModuleEffectsUserCheckAndRowRules(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Tool", false, "")
	f.agentTool("Shop.Helper", "T", "Microflow", "Shop.Tool", true, "")
	f.microflow("Shop.SUB", false, "")
	f.call("Shop.Tool", "Shop.SUB")
	f.call("Shop.Tool", "GenAICommons.Do")
	f.does("Shop.SUB", "retrieve", "Shop.Order")
	f.does("Shop.Tool", "retrieve", "Shop.Log")
	f.does("GenAICommons.Do", "retrieve", "GenAICommons.Response")
	f.source("Shop.SUB", "retrieve $O from Shop.Order where [Shop.Owner = $currentUser];")
	f.source("GenAICommons.Do", "$currentUser")
	f.permission("Shop.User", "ENTITY", "Shop.Order", "READ", "[System.owner = '[%CurrentUser%]']")
	f.permission("Shop.User", "ENTITY", "Shop.Log", "READ", "")
	x := toolOf(t, entryOf(t, collectShop(t, f), "Shop.Helper"), "T")
	mustContain(t, effectsOf(x), "reads GenAICommons.Response [in GenAICommons]", "reads Shop.Order")
	if got := strings.Join(x.UserCheck, ","); got != "Shop.SUB" {
		t.Errorf("user check: %s", got)
	}
	if got := rowRulesOf(x); got != "Shop.Order off=Shop.SUB on=" {
		t.Errorf("row rules: %s", got)
	}
}

func TestAgentsCodeToolsAndPublishedServer(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Build", false, "")
	f.microflow("Shop.Find", false, "")
	f.call("Shop.Build", "Shop.Find")
	f.call("Shop.Build", "Shop.Helpful")
	f.ref("Shop.Build", "MICROFLOW", "GenAICommons.Request_AddFunction", "JAVA_ACTION", "call")
	f.mcpServer("Shop.Server", true, "Shop.Auth", "Shop.Find")
	f.mcpServer("Shop.Open", false, "", "Shop.Find")
	d := collectShop(t, f,
		CodeTool{RegisteredBy: "Shop.Build", Action: actionAddFunction, Name: "find", Microflow: "Shop.Find"},
		CodeTool{RegisteredBy: "Shop.Build", Action: actionAddFunction},
		CodeTool{RegisteredBy: "Shop.Serve", Action: actionAddTool, Name: "mcpfind", Microflow: "Shop.Find"},
		CodeTool{RegisteredBy: "GenAICommons.Example", Action: actionAddFunction, Name: "x", Microflow: "Shop.Find"},
	)
	e := entryOf(t, d, "Shop.Build")
	if e.Kind != KindCodeAgent || len(e.Tools) != 2 {
		t.Fatalf("code agent: %+v", e)
	}
	if x := toolOf(t, e, "find"); !x.ApprovalApplies || x.Target != "Shop.Find" {
		t.Errorf("code tool: %+v", x)
	}
	srv := entryOf(t, d, "Shop.Server")
	if srv.Kind != KindMCPServer || srv.Authentication != "Shop.Auth" || len(srv.Tools) != 1 || srv.Tools[0].ApprovalApplies {
		t.Errorf("published server: %+v", srv)
	}
	if open := entryOf(t, d, "Shop.Open"); open.Authentication != "off" {
		t.Errorf("open server: %+v", open)
	}
	if code := entryOf(t, d, "Shop.Serve"); code.Kind != KindMCPServer || code.Authentication != "" || code.Tools[0].ApprovalApplies {
		t.Errorf("code server: %+v", code)
	}
	for _, x := range d.Agents {
		if x.Name == "GenAICommons.Example" {
			t.Error("a Marketplace module's registration is not the app's")
		}
	}
}

func renderAgentsBoth(t *testing.T, d *AgentsData) (string, string) {
	t.Helper()
	env, err := NewEnvelope("agents", "Shop", "2027-01-01 10:00", "test", d, AgentsMethod, AgentsLimits, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	var back Envelope
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	doc, err := RenderAgents(&back, &Annotations{})
	if err != nil {
		t.Fatal(err)
	}
	var md bytes.Buffer
	if err := Render(&md, "markdown", doc); err != nil {
		t.Fatal(err)
	}
	return md.String(), htmlOf(t, doc)
}

func TestAgentsRender(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Tool", false, "")
	f.agentTool("Shop.Helper", "Run", "Microflow", "Shop.Tool", true, "")
	f.agentTool("Shop.Helper", "Off", "Microflow", "Shop.Off", false, "")
	f.agentKB("Shop.Helper", "Docs", "Shop.Docs", true)
	f.call("Shop.Tool", "Shop.SUB")
	f.call("Shop.Tool", "GenAICommons.Do")
	for _, e := range []string{"A", "B", "C", "D", "E", "F", "G"} {
		f.does("Shop.Tool", "retrieve", "Shop."+e)
	}
	f.does("Shop.SUB", "commit", "Shop.Order")
	f.ref("Shop.SUB", "MICROFLOW", "Shop.Native", "JAVA_ACTION", "call")
	f.does("GenAICommons.Do", "retrieve", "GenAICommons.Response")
	f.agentActivity("GenAICommons.Do", "RestCallAction", "", "", "")
	md, h := renderAgentsBoth(t, collectShop(t, f))
	mustContain(t, md,
		"# AI agents", "approval not set: this tool starts without asking", "entity access off", "disabled, not traced", "+2 more",
		"Shop.Tool → Shop.SUB → Shop.Order", "`Shop.Native`", "through GenAICommons: reads 1 entity, sends out (REST)",
		"tools that save or delete data", "tools that send data out")
	if got := strings.Count(md, "approval not set: this tool starts without asking"); got != 1 {
		t.Errorf("approval is said for the one enabled tool that has the setting, got %d", got)
	}
	mustContain(t, h, "AI agents", "Shop.Helper")
}

// A delete of a variable with no known entity may be in memory only, so it is
// not counted as deleting data.
func TestAgentsUnknownTypeIsCountedApart(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Tool", false, "")
	f.agentTool("Shop.Helper", "T", "Microflow", "Shop.Tool", true, "")
	f.agentActivity("Shop.Tool", "DeleteObjectAction", "", "", "")
	md, _ := renderAgentsBoth(t, collectShop(t, f))
	mustContain(t, md, "deletes an object whose type is not known here",
		"| tools that save or delete data | 0 — ", "1 more only commit or delete objects of unknown type",
		"| `Shop.Helper` | agent | 1 | 0 | 0 | 0 | 0 |")
}

func TestAgentsToolTypeFromTheEdge(t *testing.T) {
	f := shopFixture(t)
	f.agent("Shop.Inner")
	f.agentKB("Shop.Inner", "Docs", "Shop.Docs", true)
	f.exec(`INSERT INTO agent_tools_data (Id, Agent, ModuleName, Name, ToolType, Document, Enabled)
		VALUES ('t', 'Shop.Helper', 'Shop', 'Ask', '', 'Shop.Inner', 1)`)
	f.ref("Shop.Helper", "AGENT", "Shop.Inner", "AGENT", "call")
	x := toolOf(t, entryOf(t, collectShop(t, f), "Shop.Helper"), "Ask")
	if x.Type != "agent" {
		t.Errorf("type: %s", x.Type)
	}
	mustContain(t, effectsOf(x), "reads Shop.Docs")
}

func TestAgentsServerToolWithoutMicroflow(t *testing.T) {
	f := shopFixture(t)
	f.mcpServer("Shop.Server", true, "Shop.Auth")
	f.exec(`UPDATE published_mcp_services_data SET ToolCount = 1`)
	d := collectShop(t, f)
	if e := entryOf(t, d, "Shop.Server"); len(e.Tools) != 0 || e.Unnamed != 1 {
		t.Errorf("the authentication microflow is not a tool: %+v", e)
	}
	md, _ := renderAgentsBoth(t, d)
	mustContain(t, md, "1 tool names no microflow")
}

func TestAgentsSavedEntityIsNotAlsoInMemoryOnly(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Tool", false, "")
	f.agentTool("Shop.Helper", "T", "Microflow", "Shop.Tool", true, "")
	f.agentKB("Shop.Helper", "Docs", "Shop.Docs", true)
	f.does("Shop.Tool", "create", "Shop.Order")
	f.call("Shop.Tool", "Shop.SUB")
	f.does("Shop.SUB", "commit", "Shop.Order")
	d := collectShop(t, f)
	mustContain(t, effectsOf(toolOf(t, entryOf(t, d, "Shop.Helper"), "T")), "edits Shop.Order", "saves Shop.Order")
	md, _ := renderAgentsBoth(t, d)
	if strings.Contains(md, "in memory only) |") {
		t.Errorf("a saved entity is also shown as in memory only:\n%s", md)
	}
	mustContain(t, md, "| `Shop.Helper` | agent | 1 | 1 |", "| knowledge bases | 1 |")
}

func rowRulesOf(x AgentTool) string {
	var out []string
	for _, r := range x.RowRules {
		out = append(out, r.Entity+" off="+strings.Join(r.AccessOff, ",")+" on="+strings.Join(r.AccessOn, ","))
	}
	return strings.Join(out, "; ")
}

// A row rule guards only a flow that applies entity access, so the fact names
// every flow that touches the entity, not only the one on the shortest path.
func TestAgentsRowRulesPerFlow(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Tool", false, "")
	f.microflow("Shop.Safe", true, "")
	f.agentTool("Shop.Helper", "T", "Microflow", "Shop.Tool", true, "")
	f.call("Shop.Tool", "Shop.Safe")
	f.does("Shop.Tool", "retrieve", "Shop.Order")
	f.does("Shop.Safe", "retrieve", "Shop.Order")
	f.does("Shop.Unknown", "retrieve", "Shop.Order") // setting not known
	f.call("Shop.Tool", "Shop.Unknown")
	f.permission("Shop.User", "ENTITY", "Shop.Order", "READ", "[Shop.Owner = '[%CurrentUser%]']")
	d := collectShop(t, f)
	x := toolOf(t, entryOf(t, d, "Shop.Helper"), "T")
	if got := rowRulesOf(x); got != "Shop.Order off=Shop.Tool on=Shop.Safe" {
		t.Errorf("row rules: %s", got)
	}
	md, _ := renderAgentsBoth(t, d)
	mustContain(t, md, "access rules limit rows of `Shop.Order` per user, but are not applied in `Shop.Tool` (entity access off); entity access is on in `Shop.Safe`")

	g := shopFixture(t)
	g.microflow("Shop.Safe", true, "")
	g.agentTool("Shop.Helper", "T", "Microflow", "Shop.Safe", true, "")
	g.does("Shop.Safe", "retrieve", "Shop.Order")
	g.permission("Shop.User", "ENTITY", "Shop.Order", "READ", "[Shop.Owner = '[%CurrentUser%]']")
	md, _ = renderAgentsBoth(t, collectShop(t, g))
	mustContain(t, md, "access rules limit rows of `Shop.Order` per user; entity access is on in `Shop.Safe`")
}

func TestAgentsAsksFurtherDown(t *testing.T) {
	f := shopFixture(t)
	f.agent("Shop.Inner")
	f.agentTool("Shop.Helper", "Ask", "Agent", "Shop.Inner", true, "")
	f.agentTool("Shop.Inner", "Purge", "Microflow", "Shop.Purge", true, "UserConfirmationRequired")
	f.agentTool("Shop.Inner", "Weather", "MCP", "Shop.Weather", true, "UserConfirmationRequired")
	// One of two rows for the same document does not ask.
	f.agentTool("Shop.Inner", "Safe", "Microflow", "Shop.Read", true, "UserConfirmationRequired")
	f.agentTool("Shop.Inner", "Free", "Microflow", "Shop.Read", true, "")
	f.does("Shop.Purge", "delete", "Shop.Order")
	f.does("Shop.Read", "retrieve", "Shop.Log")
	d := collectShop(t, f)
	x := toolOf(t, entryOf(t, d, "Shop.Helper"), "Ask")
	asks := map[string]string{}
	for _, e := range x.Effects {
		asks[e.Target] = strings.Join(e.AsksAt, ",")
	}
	want := map[string]string{"Shop.Order": "Purge in Shop.Inner", "Shop.Weather": "Weather in Shop.Inner", "Shop.Log": ""}
	for k, v := range want {
		if asks[k] != v {
			t.Errorf("%s asks at %q, want %q", k, asks[k], v)
		}
	}
	// A top-level tool's own approval is not a nested step.
	if p := toolOf(t, entryOf(t, d, "Shop.Inner"), "Purge"); len(p.Effects) != 1 || len(p.Effects[0].AsksAt) != 0 {
		t.Errorf("own approval: %+v", p.Effects)
	}
	md, _ := renderAgentsBoth(t, d)
	mustContain(t, md, "(on this path `Shop.Inner` is set to ask the user before Purge)",
		"(on this path `Shop.Inner` is set to ask the user before Weather)")
}

func TestAgentsCannotSee(t *testing.T) {
	f := shopFixture(t)
	const call = "AgentCommons.Agent_Call_WithHistory"
	f.microflow("Shop.Chat", false, "")
	f.microflow("Shop.Once", false, "")
	f.microflow("Shop.Old", false, "")
	f.exec(`UPDATE microflows_data SET Excluded = 1 WHERE QualifiedName = 'Shop.Old'`)
	f.ref("Shop.Chat", "MICROFLOW", call, "JAVA_ACTION", "call")
	f.ref("Shop.Once", "MICROFLOW", "AgentCommons.Agent_Call_WithoutHistory", "JAVA_ACTION", "call")
	f.ref("Shop.Old", "MICROFLOW", call, "JAVA_ACTION", "call")
	f.ref("GenAICommons.Example", "MICROFLOW", call, "JAVA_ACTION", "call")
	f.ref("Shop.Old", "MICROFLOW", "Shop.Helper", "AGENT", "call")
	f.ref("Shop.Once", "MICROFLOW", "Shop.Helper", "AGENT", "call")
	d := collectShop(t, f,
		CodeTool{RegisteredBy: "Shop.Old", Action: actionAddFunction, Name: "a", Excluded: true},
		CodeTool{RegisteredBy: "Shop.Old", Action: actionAddFunction, Name: "b", Excluded: true})
	if got := strings.Join(d.RuntimeCallers, ","); got != "Shop.Chat,Shop.Once" {
		t.Errorf("runtime callers: %s", got)
	}
	if len(d.Excluded) != 1 || d.Excluded[0] != (ExcludedAgent{Name: "Shop.Old", Tools: 2}) {
		t.Errorf("excluded: %+v", d.Excluded)
	}
	if len(d.Agents) != 1 || strings.Join(d.Agents[0].RunBy, ",") != "Shop.Once" {
		t.Errorf("entries: %+v", d.Agents)
	}
	md, _ := renderAgentsBoth(t, d)
	mustContain(t, md, "## Agents this report cannot see",
		"These microflows run an agent stored in the database. Its tools are not in the model, so they are not listed here: `Shop.Chat`, `Shop.Once`.",
		"Excluded from the project, so not listed: `Shop.Old` (2 tools)")
	if strings.Index(md, "## Overview") > strings.Index(md, "## Agents this report cannot see") ||
		strings.Index(md, "## Agents this report cannot see") > strings.Index(md, "## Shop.Helper") {
		t.Errorf("section order:\n%s", md)
	}

	g := newFixture(t)
	g.module("Shop", "")
	g.ref("Shop.Chat", "MICROFLOW", call, "JAVA_ACTION", "call")
	md, _ = renderAgentsBoth(t, collectShop(t, g))
	mustContain(t, md, "No agent was found in the model", "## Agents this report cannot see", "`Shop.Chat`")
}

// Unnamed sends share a target word, so each flow keeps its own.
func TestAgentsUnnamedSendsPerFlow(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Tool", false, "")
	f.agentTool("Shop.Helper", "T", "Microflow", "Shop.Tool", true, "")
	f.call("Shop.Tool", "Shop.SUB_Post")
	f.call("Shop.Tool", "Shop.SUB_Get")
	for _, mf := range []string{"Shop.SUB_Post", "Shop.SUB_Get"} {
		f.agentActivity(mf, "RestCallAction", "", "", "")
		f.agentActivity(mf, "RestCallAction", "", "", "")
		f.agentActivity(mf, "ExecuteDatabaseQueryAction", "", "", "")
		f.does(mf, "create", "Shop.Draft")
	}
	d := collectShop(t, f)
	x := toolOf(t, entryOf(t, d, "Shop.Helper"), "T")
	var sends []string
	for _, e := range x.Effects {
		if e.Kind == EffectSends {
			sends = append(sends, strings.Join(e.Path, " > "))
		}
	}
	if len(sends) != 4 {
		t.Errorf("sends: %v", sends)
	}
	mustContain(t, strings.Join(sends, "\n"), "Shop.Tool > Shop.SUB_Post > REST call", "Shop.Tool > Shop.SUB_Get > REST call")
	md, _ := renderAgentsBoth(t, d)
	mustContain(t, md, "REST call in `Shop.SUB_Post`", "REST call in `Shop.SUB_Get`", "database query in `Shop.SUB_Get`",
		"| `Shop.Helper` | agent | 1 | 0 | 0 | 0 | 4 |")
	if strings.Contains(md, "T changes in memory only") {
		t.Errorf("in memory effects are noise on a path list:\n%s", md)
	}
}

func TestAgentsDisabledNoteLeavesKnowledgeBasesOut(t *testing.T) {
	f := shopFixture(t)
	f.agentTool("Shop.Helper", "Off", "Microflow", "Shop.Off", false, "")
	f.agentKB("Shop.Helper", "Docs", "Shop.Docs", false)
	md, _ := renderAgentsBoth(t, collectShop(t, f))
	mustContain(t, md, "| tools | 1 — 1 disabled |")
}

func TestAgentsPublishedToolNames(t *testing.T) {
	f := shopFixture(t)
	f.mcpServer("Shop.Server", false, "", "Shop.Find")
	f.does("Shop.Find", "retrieve", "Shop.Log")
	d, err := CollectAgents(f.cat, AgentsInput{Servers: []PublishedServer{{Name: "Shop.Server",
		Tools: []ServerTool{{Name: "find_all", Microflow: "Shop.Find"}, {Name: "empty"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	e := entryOf(t, d, "Shop.Server")
	if len(e.Tools) != 1 || e.Unnamed != 1 {
		t.Fatalf("server: %+v", e)
	}
	mustContain(t, effectsOf(toolOf(t, e, "find_all")), "reads Shop.Log")
	md, _ := renderAgentsBoth(t, d)
	mustContain(t, md, "find_all", "Authentication: off")
}

// A step that asks the user does not cover an effect another path reaches
// without asking.
func TestAgentsUnaskedPathWins(t *testing.T) {
	f := shopFixture(t)
	for _, mf := range []string{"Shop.Purge", "Shop.Free", "Shop.A"} {
		f.microflow(mf, false, "")
	}
	f.agent("Shop.Inner")
	f.agentTool("Shop.Helper", "Ask", "Agent", "Shop.Inner", true, "")
	f.agentTool("Shop.Inner", "Purge", "Microflow", "Shop.Purge", true, "UserConfirmationRequired")
	f.agentTool("Shop.Inner", "Free", "Microflow", "Shop.Free", true, "")
	f.does("Shop.Purge", "retrieve", "Shop.Order")
	f.does("Shop.Purge", "delete", "Shop.Order")
	f.does("Shop.Purge", "commit", "Shop.Log")
	f.call("Shop.Free", "Shop.A")
	f.does("Shop.A", "retrieve", "Shop.Order")
	// Without asking, Shop.Log is saved only by an event handler.
	f.does("Shop.Free", "commit", "Shop.Other")
	f.ref("Shop.Other", "ENTITY", "Shop.BCo", "MICROFLOW", "event")
	f.does("Shop.BCo", "commit", "Shop.Log")
	f.permission("Shop.User", "ENTITY", "Shop.Order", "READ", "[Shop.Owner = '[%CurrentUser%]']")
	d := collectShop(t, f)
	x := toolOf(t, entryOf(t, d, "Shop.Helper"), "Ask")

	if p := pathOf(t, x, EffectReads, "Shop.Order"); p != "Shop.Inner > Shop.Free > Shop.A > Shop.Order" {
		t.Errorf("path: %s", p)
	}
	for _, e := range x.Effects {
		switch e.Kind + " " + e.Target {
		case "reads Shop.Order":
			if len(e.AsksAt) != 0 || e.MayRun {
				t.Errorf("reads: %+v", e)
			}
		case "deletes Shop.Order":
			if strings.Join(e.AsksAt, ",") != "Purge in Shop.Inner" || e.MayRunUnasked {
				t.Errorf("deletes: %+v", e)
			}
		case "saves Shop.Log":
			if strings.Join(e.AsksAt, ",") != "Purge in Shop.Inner" || e.MayRun || !e.MayRunUnasked {
				t.Errorf("saves: %+v", e)
			}
		}
	}
	// The facts still cover every reached flow.
	if got := rowRulesOf(x); got != "Shop.Order off=Shop.Purge,Shop.A on=" && got != "Shop.Order off=Shop.A,Shop.Purge on=" {
		t.Errorf("row rules: %s", got)
	}
	md, _ := renderAgentsBoth(t, d)
	mustContain(t, md, "(on this path `Shop.Inner` is set to ask the user before Purge); another path may run it without asking")
}

func TestAgentsApprovalWording(t *testing.T) {
	f := shopFixture(t)
	for _, a := range []string{"HiddenForUser", "VisibleForUser", "UserConfirmationRequired", "Later"} {
		f.agentTool("Shop.Helper", a, "Microflow", "Shop."+a, true, a)
	}
	md, _ := renderAgentsBoth(t, collectShop(t, f))
	mustContain(t, md, "approval: HiddenForUser (runs without asking)",
		"approval: VisibleForUser (shown to the user, runs without asking)",
		"approval: UserConfirmationRequired (waits for the user)", "approval: Later |")
}

func TestAgentsOtherToolAdders(t *testing.T) {
	f := shopFixture(t)
	f.microflow("Shop.Old", false, "")
	f.exec(`UPDATE microflows_data SET Excluded = 1 WHERE QualifiedName = 'Shop.Old'`)
	want := map[string]string{
		"MCPClient.Request_AddMCPTool":                                         "JAVA_ACTION",
		"AmazonBedrockConnector.Request_AddComputerUseTool":                    "JAVA_ACTION",
		"MCPClient.Request_AddAllMCPToolsFromServer":                           "MICROFLOW",
		"MCPClient.Request_AddSpecificMCPToolFromServer":                       "MICROFLOW",
		"AgentCommons.Request_AddAgentCapabilities":                            "MICROFLOW",
		"AgentCommons.Request_AddSingleMCPTools":                               "MICROFLOW",
		"AgentCommons.Request_AddSingleMCPTools_SpecificServer":                "MICROFLOW",
		"GenAICommons.Request_AddKnowledgeBaseRetrieval":                       "MICROFLOW",
		"GenAICommons.Request_AddKnowledgeBaseRetrieval_ConsumedKnowledgeBase": "MICROFLOW",
		"AmazonBedrockConnector.Request_AddKnowledgeBaseTool_RAG":              "MICROFLOW",
	}
	for via, typ := range want {
		f.ref("Shop.Chat", "MICROFLOW", via, typ, "call")
	}
	f.ref("Shop.Old", "MICROFLOW", "MCPClient.Request_AddMCPTool", "JAVA_ACTION", "call")
	f.ref("GenAICommons.Example", "MICROFLOW", "MCPClient.Request_AddMCPTool", "JAVA_ACTION", "call")
	d := collectShop(t, f)
	if len(d.OtherToolAdders) != len(want) {
		t.Fatalf("adders: %+v", d.OtherToolAdders)
	}
	for _, a := range d.OtherToolAdders {
		if a.Flow != "Shop.Chat" || want[a.Via] == "" {
			t.Errorf("adder: %+v", a)
		}
	}
	md, _ := renderAgentsBoth(t, d)
	mustContain(t, md, "## Agents this report cannot see",
		"These microflows add tools in a way this report does not follow: `Shop.Chat` (`AgentCommons.Request_AddAgentCapabilities`, ",
		"`MCPClient.Request_AddAllMCPToolsFromServer`")
}

func TestAgentsExcludedDocuments(t *testing.T) {
	f := shopFixture(t)
	f.agentTool("Shop.Helper", "A", "Microflow", "Shop.A", true, "")
	f.agentTool("Shop.Helper", "B", "Microflow", "Shop.B", false, "")
	f.agentKB("Shop.Helper", "Docs", "Shop.Docs", true)
	f.mcpServer("Shop.Server", false, "", "Shop.A")
	d, err := CollectAgents(f.cat, AgentsInput{ExcludedDocs: []string{"Shop.Helper", "Shop.Server"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Agents) != 0 {
		t.Errorf("entries: %+v", d.Agents)
	}
	if len(d.Excluded) != 2 || d.Excluded[0] != (ExcludedAgent{Name: "Shop.Helper", Tools: 2}) ||
		d.Excluded[1] != (ExcludedAgent{Name: "Shop.Server", Tools: 1}) {
		t.Errorf("excluded: %+v", d.Excluded)
	}
	md, _ := renderAgentsBoth(t, d)
	mustContain(t, md, "Excluded from the project, so not listed: `Shop.Helper` (2 tools), `Shop.Server` (1 tool)")
}

func TestAgentsNoneFound(t *testing.T) {
	f := newFixture(t)
	f.module("Shop", "")
	md, _ := renderAgentsBoth(t, collectShop(t, f))
	mustContain(t, md, "No agent was found in the model", "AgentCommons", "not a statement that the app has none")
}

// `report all` shows the agents page only for an app that has something on
// it: an agent, an MCP server, or a flow that runs a stored agent.
func TestAgentsFound(t *testing.T) {
	for _, c := range []struct {
		name string
		data AgentsData
		want bool
	}{
		{"nothing", AgentsData{}, false},
		{"an agent", AgentsData{Agents: []AgentEntry{{Name: "M.A", Kind: KindAgent}}}, true},
		{"an MCP server", AgentsData{Agents: []AgentEntry{{Name: "M.S", Kind: KindMCPServer}}}, true},
		{"a stored agent's caller", AgentsData{RuntimeCallers: []string{"M.Run"}}, true},
	} {
		env, err := NewEnvelope("agents", "P", "now", "v", c.data, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := AgentsFound(env); got != c.want {
			t.Errorf("%s: AgentsFound = %v, want %v", c.name, got, c.want)
		}
	}
	if AgentsFound(nil) {
		t.Error("no envelope: nothing found")
	}
}
