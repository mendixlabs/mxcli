// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// CodeTool is one tool a microflow registers with a Java action, read from the
// model: the catalog's refs record the passed microflow as a plain call, which
// cannot be told apart from a helper.
type CodeTool struct {
	RegisteredBy string `json:"registeredBy"`
	Action       string `json:"action"`
	Name         string `json:"name,omitempty"`
	// Microflow is "" when it is chosen at run time.
	Microflow string `json:"microflow,omitempty"`
	// Approval is the stored value's last segment, "" when unset, or
	// ApprovalRunTime.
	Approval string `json:"approval,omitempty"`
	// Excluded marks a registering microflow that is excluded from the project.
	Excluded bool `json:"excluded,omitempty"`
}

// PublishedServer is a published MCP service's tools as the model names them:
// the catalog holds their microflows only.
type PublishedServer struct {
	Name  string
	Tools []ServerTool
}

// ServerTool is the name an outside agent sees and the microflow behind it.
type ServerTool struct{ Name, Microflow string }

// ExcludedAgent is a registration left out because its microflow is excluded.
type ExcludedAgent struct {
	Name  string `json:"name"`
	Tools int    `json:"tools"`
}

// RowRule names the app's flows that touch an entity with a per-user access
// rule, by whether they apply entity access.
type RowRule struct {
	Entity    string   `json:"entity"`
	AccessOff []string `json:"accessOff,omitempty"`
	AccessOn  []string `json:"accessOn,omitempty"`
}

// The Java actions that run an agent stored in the database.
var runStoredAgent = map[string]bool{
	"AgentCommons.Agent_Call_WithHistory":    true,
	"AgentCommons.Agent_Call_WithoutHistory": true,
}

const approvalAsk = "UserConfirmationRequired"

// OtherToolAdder is an app flow that gives a request tools in a way the report
// does not follow.
type OtherToolAdder struct {
	Flow string `json:"flow"`
	Via  string `json:"via"`
}

// The known ways besides Request_AddFunction, with the ref target type of each.
var otherToolAdders = map[string]string{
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

// The Java actions that register a tool.
const (
	actionAddFunction = "GenAICommons.Request_AddFunction"
	actionAddTool     = "MCPServer.AddTool"
)

// ApprovalRunTime is a code tool's approval given by a variable or expression.
const ApprovalRunTime = "chosen at run time"

// AgentsInput is what the agents report reads besides the catalog.
type AgentsInput struct {
	Scope     ScopeOptions
	CodeTools []CodeTool
	Servers   []PublishedServer
	// ExcludedDocs are the agent documents and published MCP services that
	// are excluded from the project: the catalog does not say.
	ExcludedDocs []string
}

// AgentsData is the collected agents report.
type AgentsData struct {
	Scope  Scope        `json:"scope"`
	Agents []AgentEntry `json:"agents"`
	// RuntimeCallers are app flows that run an agent stored in the database,
	// whose tools the model does not hold.
	RuntimeCallers  []string         `json:"runtimeCallers,omitempty"`
	OtherToolAdders []OtherToolAdder `json:"otherToolAdders,omitempty"`
	Excluded        []ExcludedAgent  `json:"excluded,omitempty"`
	// SourceIndexed says whether microflow bodies were read; without them no
	// flow can be seen to mention the current user.
	SourceIndexed bool `json:"sourceIndexed"`
}

// Kinds of entry.
const (
	KindAgent     = "agent"
	KindCodeAgent = "agent set up in code"
	KindMCPServer = "MCP server"
)

const toolKnowledgeBase = "knowledge base"

var toolTypeName = map[string]string{"NANOFLOW": "nanoflow", "AGENT": "agent",
	"CONSUMED_MCP_SERVICE": "MCP service", "KNOWLEDGE_BASE": toolKnowledgeBase}

// AgentEntry is one agent, or one published MCP server.
type AgentEntry struct {
	Name  string   `json:"name"`
	Kind  string   `json:"kind"`
	Model string   `json:"model,omitempty"`
	RunBy []string `json:"runBy,omitempty"`
	// Authentication is a published server's authentication microflow, "none",
	// or "" when the catalog does not say.
	Authentication string `json:"authentication,omitempty"`
	// Unnamed counts a published server's tools that name no microflow.
	Unnamed int         `json:"unnamedTools,omitempty"`
	Tools   []AgentTool `json:"tools"`
}

// AgentTool is one tool and what it can reach.
type AgentTool struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Target   string `json:"target,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	// ApprovalApplies is false where no approval is stored: knowledge bases
	// and MCP server tools.
	ApprovalApplies bool   `json:"approvalApplies"`
	Approval        string `json:"approval,omitempty"`
	// EntityAccess is the tool microflow's setting, nil for other targets.
	EntityAccess *bool `json:"entityAccess,omitempty"`
	// UserCheck names the app's reached flows that mention the current user;
	// UserCheckMayRun those reached only through an event handler.
	UserCheck       []string  `json:"userCheck,omitempty"`
	UserCheckMayRun []string  `json:"userCheckMayRun,omitempty"`
	RowRules        []RowRule `json:"rowRules,omitempty"`
	Effects         []Effect  `json:"effects,omitempty"`
}

// Kinds of effect.
const (
	EffectReads   = "reads"
	EffectSaves   = "saves"
	EffectDeletes = "deletes"
	EffectEdits   = "edits"
	EffectSends   = "sends"
	EffectStarts  = "starts"
	EffectOpaque  = "opaque"
)

// Target types the catalog's refs do not name.
const (
	targetUnknown        = "UNKNOWN"
	targetREST           = "REST"
	targetWebService     = "WEB_SERVICE"
	targetExternalAction = "EXTERNAL_ACTION"
	targetDatabaseQuery  = "DATABASE_QUERY"
)

// Effect is one thing a tool's call chain can do.
type Effect struct {
	Kind       string   `json:"kind"`
	TargetType string   `json:"targetType"`
	Target     string   `json:"target"`
	Path       []string `json:"path"`
	MayRun     bool     `json:"mayRun,omitempty"`
	// HandlerOn is the entity whose event handler starts the MayRun part.
	HandlerOn string `json:"handlerOn,omitempty"`
	InModule  string `json:"inModule,omitempty"`
	// In is the flow of a send that has no name of its own.
	In string `json:"in,omitempty"`
	// AsksAt are the nested agent steps on Path that ask the user first, each
	// as "<tool> in <agent>".
	AsksAt []string `json:"asksAt,omitempty"`
	// MayRunUnasked: Path certainly runs and asks; a path that does not ask
	// reaches the same thing through an event handler only.
	MayRunUnasked bool `json:"mayRunUnasked,omitempty"`
}

func (e Effect) key() [5]string {
	return [5]string{e.Kind, e.TargetType, e.Target, e.InModule, e.In}
}

type agentNode struct{ typ, name string }

type agentEdge struct {
	to   agentNode
	kind string
}

// agentVisit is a node on the walk, with the shortest path to it.
type agentVisit struct {
	node      agentNode
	path      []string
	mayRun    bool
	handlerOn string
	asksAt    []string
}

type agentGraph struct {
	app        map[string]bool
	out        map[agentNode][]agentEdge
	handlers   map[string][]string // entity → event handler microflows
	activities map[string][]map[string]string
	disabled   map[[2]string]bool // agent, document
	// asks names the tool of a document that every enabled row in the agent
	// sets to ask the user.
	asks       map[[2]string]string
	gen        map[string]string
	entityType map[string]string
}

func isFlowType(t string) bool { return t == "MICROFLOW" || t == "NANOFLOW" || t == "RULE" }

// trace walks from a tool's target and returns what it can do and the flows it
// passes. With unasked set, steps that ask the user are not taken. Definite edges are walked to the end before any event handler, so a
// short path through a handler never hides a longer one that certainly runs.
func (g *agentGraph) trace(start agentNode, unasked bool) ([]Effect, []agentVisit) {
	var effects []Effect
	var flows []agentVisit
	seenEffect := map[[5]string]bool{}
	addIn := func(v agentVisit, kind, targetType, target, module, flow string) {
		in := ""
		if !g.app[module] {
			in = module
		}
		k := [5]string{kind, targetType, target, in, flow}
		if seenEffect[k] {
			return
		}
		seenEffect[k] = true
		effects = append(effects, Effect{Kind: kind, TargetType: targetType, Target: target,
			Path: extend(v.path, target), MayRun: v.mayRun, HandlerOn: v.handlerOn, InModule: in, In: flow, AsksAt: v.asksAt})
	}
	add := func(v agentVisit, kind, targetType, target, module string) {
		addIn(v, kind, targetType, target, module, "")
	}

	switch start.typ {
	case "KNOWLEDGE_BASE", "CONSUMED_MCP_SERVICE":
		kind := EffectReads
		if start.typ == "CONSUMED_MCP_SERVICE" {
			kind = EffectSends
		}
		return []Effect{{Kind: kind, TargetType: start.typ, Target: start.name, Path: []string{start.name}}}, nil
	}

	seen := map[agentNode]bool{}
	queue := []agentVisit{{node: start, path: []string{start.name}}}
	var later []agentVisit
	for len(queue) > 0 || len(later) > 0 {
		if len(queue) == 0 {
			queue, later = later, nil
		}
		next := 0
		for i := range queue {
			if len(queue[i].path) < len(queue[next].path) {
				next = i
			}
		}
		v := queue[next]
		queue = append(queue[:next], queue[next+1:]...)
		if seen[v.node] {
			continue
		}
		seen[v.node] = true
		push := func(from agentVisit, n agentNode) {
			queue = append(queue, agentVisit{node: n, path: extend(from.path, n.name), mayRun: from.mayRun, handlerOn: from.handlerOn, asksAt: from.asksAt})
		}
		module := moduleOf(v.node.name)

		if v.node.typ == "AGENT" {
			for _, e := range g.out[v.node] {
				if g.disabled[[2]string{v.node.name, e.to.name}] {
					continue
				}
				step := v
				if tool, ok := g.asks[[2]string{v.node.name, e.to.name}]; ok {
					if unasked {
						continue
					}
					step.asksAt = extend(v.asksAt, tool+" in "+v.node.name)
				}
				switch {
				case e.kind == "call" && (isFlowType(e.to.typ) || e.to.typ == "AGENT"):
					push(step, e.to)
				case e.kind == "tool" && e.to.typ == "KNOWLEDGE_BASE":
					add(step, EffectReads, e.to.typ, e.to.name, module)
				case e.kind == "tool" && e.to.typ == "CONSUMED_MCP_SERVICE":
					add(step, EffectSends, e.to.typ, e.to.name, module)
				}
			}
			continue
		}
		if !isFlowType(v.node.typ) {
			continue
		}
		flows = append(flows, v)

		committed := map[string]bool{}
		runsAgent := false
		for _, e := range g.out[v.node] {
			switch {
			case e.kind == "commit":
				committed[e.to.name] = true
			case e.kind == "call" && e.to.typ == "AGENT":
				runsAgent = true
			}
		}
		restNamed := false
		var stored []agentVisit
		for _, e := range g.out[v.node] {
			t := e.to
			switch e.kind {
			case "call":
				switch {
				case isFlowType(t.typ) || t.typ == "AGENT":
					push(v, t)
				case t.typ == "JAVA_ACTION" && runsAgent && strings.HasPrefix(t.name, "AgentEditorCommons.Agent_CallDocument"):
					// The agent it runs is followed, so nothing is hidden.
				case t.typ == "JAVA_ACTION" || t.typ == "JAVASCRIPT_ACTION":
					add(v, EffectOpaque, t.typ, t.name, module)
				case t.typ == "WORKFLOW":
					add(v, EffectStarts, t.typ, t.name, module)
				case t.typ == "REST_OPERATION":
					restNamed = true
					add(v, EffectSends, t.typ, t.name, module)
				}
			case "retrieve":
				add(v, EffectReads, t.typ, t.name, module)
			case "commit", "delete":
				if g.entityType[t.name] == "NON_PERSISTENT" {
					continue
				}
				kind := EffectSaves
				if e.kind == "delete" {
					kind = EffectDeletes
				}
				add(v, kind, t.typ, t.name, module)
				// A handler on a generalization runs for its specializations.
				for ent, i := t.name, 0; ent != "" && i < 20; ent, i = g.gen[ent], i+1 {
					for _, h := range g.handlers[ent] {
						stored = append(stored, agentVisit{node: agentNode{"MICROFLOW", h}, path: extend(v.path, h), mayRun: true, handlerOn: ent, asksAt: v.asksAt})
					}
				}
			case "create", "change":
				if !committed[t.name] || g.entityType[t.name] == "NON_PERSISTENT" {
					add(v, EffectEdits, t.typ, t.name, module)
				}
			}
		}
		for _, s := range stored {
			if v.mayRun {
				queue = append(queue, s)
			} else {
				later = append(later, s)
			}
		}

		for _, a := range g.activities[v.node.name] {
			service := strings.Trim(a["ServiceRef"]+"."+a["ActionRef"], ".")
			// A send with a generic name is kept once per flow.
			send := func(targetType, name, generic string) {
				if name != "" {
					add(v, EffectSends, targetType, name, module)
					return
				}
				addIn(v, EffectSends, targetType, generic, module, v.node.name)
			}
			switch a["ActionType"] {
			case "RestCallAction":
				send(targetREST, "", "REST call")
			case "RestOperationCallAction":
				if !restNamed {
					send("REST_OPERATION", "", "REST operation")
				}
			case "WebServiceCallAction":
				send(targetWebService, service, "web service call")
			case "CallExternalAction":
				send(targetExternalAction, service, "external action")
			case "ExecuteDatabaseQueryAction":
				send(targetDatabaseQuery, "", "database query")
			case "CommitObjectsAction", "DeleteObjectAction", "ChangeObjectAction":
				// A variable whose entity is not known in the flow has no ref.
				if a["EntityRef"] != "" {
					continue
				}
				kind := EffectSaves
				switch {
				case a["ActionType"] == "DeleteObjectAction":
					kind = EffectDeletes
				case a["ActionType"] == "ChangeObjectAction" && (a["CommitType"] == "" || a["CommitType"] == "No"):
					continue
				}
				add(v, kind, targetUnknown, "an object whose type is not known here", module)
			}
		}
	}
	return effects, flows
}

func extend(path []string, s string) []string {
	return append(append(make([]string, 0, len(path)+1), path...), s)
}

// AgentsFound says whether an agents report has anything to show: an agent,
// an MCP server, or a flow that runs an agent stored in the database. `report
// all` leaves the page out otherwise.
func AgentsFound(env *Envelope) bool {
	if env == nil {
		return false
	}
	var d AgentsData
	if err := env.Decode(&d); err != nil {
		return false
	}
	return len(d.Agents) > 0 || len(d.RuntimeCallers) > 0
}

// CollectAgents lists every agent and MCP server the app defines, with what
// each tool can reach.
func CollectAgents(q Querier, in AgentsInput) (*AgentsData, error) {
	scope, err := LoadScope(q, in.Scope)
	if err != nil {
		return nil, err
	}
	d := &AgentsData{Scope: scope, Agents: []AgentEntry{}}
	g := &agentGraph{app: setOf(scope.App), out: map[agentNode][]agentEdge{}, handlers: map[string][]string{},
		activities: map[string][]map[string]string{}, disabled: map[[2]string]bool{},
		asks: map[[2]string]string{}, gen: map[string]string{}, entityType: map[string]string{}}

	ex, err := rows(q, `SELECT QualifiedName FROM microflows_data WHERE Excluded = 1`)
	if err != nil {
		return nil, err
	}
	excluded := map[string]bool{}
	for _, r := range ex {
		excluded[r["QualifiedName"]] = true
	}

	refs, err := rows(q, `SELECT SourceType, SourceName, TargetType, TargetName, RefKind FROM refs
		WHERE RefKind IN ('call', 'tool', 'retrieve', 'commit', 'delete', 'create', 'change', 'event', 'model', 'publish')
		ORDER BY SourceType, SourceName, RefKind, TargetType, TargetName`)
	if err != nil {
		return nil, err
	}
	model := map[string]string{}
	runBy := map[string][]string{}
	publish := map[string][]string{}
	for _, r := range refs {
		from, to := agentNode{r["SourceType"], r["SourceName"]}, agentNode{r["TargetType"], r["TargetName"]}
		switch r["RefKind"] {
		case "event":
			g.handlers[from.name] = appendUnique(g.handlers[from.name], to.name)
		case "model":
			model[from.name] = to.name
		case "publish":
			if from.typ == "PUBLISHED_MCP_SERVICE" {
				publish[from.name] = append(publish[from.name], to.name)
			}
		default:
			g.out[from] = append(g.out[from], agentEdge{to: to, kind: r["RefKind"]})
			appFlow := (from.typ == "MICROFLOW" || from.typ == "NANOFLOW") && g.app[moduleOf(from.name)] && !excluded[from.name]
			if appFlow && to.typ == "AGENT" {
				runBy[to.name] = appendUnique(runBy[to.name], from.name)
			}
			if appFlow && r["RefKind"] == "call" && runStoredAgent[to.name] {
				d.RuntimeCallers = appendUnique(d.RuntimeCallers, from.name)
			}
			if appFlow && r["RefKind"] == "call" && otherToolAdders[to.name] == to.typ {
				if a := (OtherToolAdder{Flow: from.name, Via: to.name}); !slices.Contains(d.OtherToolAdders, a) {
					d.OtherToolAdders = append(d.OtherToolAdders, a)
				}
			}
		}
	}

	acts, err := rows(q, `SELECT MicroflowQualifiedName, ActionType, COALESCE(ServiceRef, '') AS ServiceRef,
		COALESCE(ActionRef, '') AS ActionRef, COALESCE(EntityRef, '') AS EntityRef, COALESCE(CommitType, '') AS CommitType
		FROM activities_data WHERE ActionType IN ('RestCallAction', 'RestOperationCallAction', 'WebServiceCallAction',
			'CallExternalAction', 'ExecuteDatabaseQueryAction', 'CommitObjectsAction', 'DeleteObjectAction', 'ChangeObjectAction')
		ORDER BY MicroflowQualifiedName, ActionType, ServiceRef, ActionRef`)
	if err != nil {
		return nil, err
	}
	for _, a := range acts {
		g.activities[a["MicroflowQualifiedName"]] = append(g.activities[a["MicroflowQualifiedName"]], a)
	}

	ents, err := rows(q, `SELECT QualifiedName, COALESCE(EntityType, '') AS EntityType,
		COALESCE(Generalization, '') AS Generalization FROM entities`)
	if err != nil {
		return nil, err
	}
	for _, e := range ents {
		g.entityType[e["QualifiedName"]] = strings.ToUpper(e["EntityType"])
		g.gen[e["QualifiedName"]] = e["Generalization"]
	}

	// An agent's own tool rows. A document is skipped only when every row
	// naming it in that agent is disabled.
	tools, err := rows(q, `SELECT Agent, COALESCE(Name, '') AS Name, COALESCE(ToolType, '') AS ToolType,
		COALESCE(Document, '') AS Document, COALESCE(Enabled, 0) AS Enabled,
		COALESCE(UserAccessApproval, '') AS Approval FROM agent_tools_data ORDER BY Agent, Name, Document`)
	if err != nil {
		return nil, err
	}
	kbs, err := rows(q, `SELECT Agent, COALESCE(Name, '') AS Name, '`+toolKnowledgeBase+`' AS ToolType,
		COALESCE(KnowledgeBase, '') AS Document, COALESCE(Enabled, 0) AS Enabled, '' AS Approval
		FROM agent_knowledge_bases_data ORDER BY Agent, Name, KnowledgeBase`)
	if err != nil {
		return nil, err
	}
	toolsOf := map[string][]map[string]string{}
	enabled := map[[2]string]bool{}
	for _, t := range append(tools, kbs...) {
		toolsOf[t["Agent"]] = append(toolsOf[t["Agent"]], t)
		k := [2]string{t["Agent"], t["Document"]}
		if isTrue(t["Enabled"]) {
			enabled[k] = true
			delete(g.disabled, k)
		} else if !enabled[k] {
			g.disabled[k] = true
		}
	}

	notAsking := map[[2]string]bool{}
	for _, t := range tools {
		if !isTrue(t["Enabled"]) {
			continue
		}
		k := [2]string{t["Agent"], t["Document"]}
		if t["Approval"] != approvalAsk {
			notAsking[k] = true
			delete(g.asks, k)
		} else if !notAsking[k] {
			g.asks[k] = nonEmpty(t["Name"], t["Document"])
		}
	}

	sort.Slice(d.OtherToolAdders, func(i, j int) bool {
		a, b := d.OtherToolAdders[i], d.OtherToolAdders[j]
		return a.Flow < b.Flow || a.Flow == b.Flow && a.Via < b.Via
	})

	facts, err := loadToolFacts(q, g, d)
	if err != nil {
		return nil, err
	}

	excludedDoc := setOf(in.ExcludedDocs)
	agents, err := rows(q, `SELECT QualifiedName FROM agents_data ORDER BY QualifiedName`)
	if err != nil {
		return nil, err
	}
	for _, a := range agents {
		name := a["QualifiedName"]
		if !g.app[moduleOf(name)] {
			continue
		}
		if excludedDoc[name] {
			n := 0
			for _, t := range toolsOf[name] {
				if t["ToolType"] != toolKnowledgeBase {
					n++
				}
			}
			d.Excluded = append(d.Excluded, ExcludedAgent{Name: name, Tools: n})
			continue
		}
		e := AgentEntry{Name: name, Kind: KindAgent, Model: model[name], RunBy: runBy[name], Tools: []AgentTool{}}
		for _, t := range toolsOf[name] {
			x := AgentTool{Name: t["Name"], Target: t["Document"], Disabled: !isTrue(t["Enabled"]),
				ApprovalApplies: true, Approval: t["Approval"]}
			// The stored ToolType is "MCP", "Microflow" or empty; the edge's
			// target type was resolved from the document itself.
			n := agentNode{"MICROFLOW", x.Target}
			if t["ToolType"] == "MCP" {
				n.typ = "CONSUMED_MCP_SERVICE"
			}
			for _, edge := range g.out[agentNode{"AGENT", name}] {
				if edge.to.name == x.Target && (edge.kind == "call" || edge.kind == "tool") {
					n.typ = edge.to.typ
				}
			}
			if t["ToolType"] == toolKnowledgeBase {
				n.typ, x.ApprovalApplies = "KNOWLEDGE_BASE", false
			}
			x.Type = nonEmpty(toolTypeName[n.typ], "microflow")
			x.Name = nonEmpty(x.Name, x.Target)
			facts.apply(g, &x, n)
			e.Tools = append(e.Tools, x)
		}
		d.Agents = append(d.Agents, e)
	}

	codeEntries := map[[2]string]*AgentEntry{}
	var codeKeys [][2]string
	left := map[string]int{}
	for _, c := range in.CodeTools {
		if !g.app[moduleOf(c.RegisteredBy)] {
			continue
		}
		if c.Excluded {
			left[c.RegisteredBy]++
			continue
		}
		kind := KindCodeAgent
		if c.Action == actionAddTool {
			kind = KindMCPServer
		}
		k := [2]string{kind, c.RegisteredBy}
		e := codeEntries[k]
		if e == nil {
			e = &AgentEntry{Name: c.RegisteredBy, Kind: kind, Tools: []AgentTool{}}
			codeEntries[k] = e
			codeKeys = append(codeKeys, k)
		}
		x := AgentTool{Name: nonEmpty(c.Name, "(name set at run time)"), Type: "microflow", Target: c.Microflow,
			ApprovalApplies: kind == KindCodeAgent, Approval: c.Approval}
		facts.apply(g, &x, agentNode{"MICROFLOW", c.Microflow})
		e.Tools = append(e.Tools, x)
	}
	sort.Slice(codeKeys, func(i, j int) bool { return codeKeys[i][1] < codeKeys[j][1] })
	for _, k := range codeKeys {
		if k[0] == KindCodeAgent {
			d.Agents = append(d.Agents, *codeEntries[k])
		}
	}

	for name, n := range left {
		d.Excluded = append(d.Excluded, ExcludedAgent{Name: name, Tools: n})
	}
	named := map[string][]ServerTool{}
	for _, s := range in.Servers {
		named[s.Name] = s.Tools
	}
	servers, err := rows(q, `SELECT QualifiedName, COALESCE(AuthenticationEnabled, 0) AS AuthenticationEnabled,
		COALESCE(AuthenticationMicroflow, '') AS AuthenticationMicroflow, COALESCE(ToolCount, 0) AS ToolCount
		FROM published_mcp_services_data ORDER BY QualifiedName`)
	if err != nil {
		return nil, err
	}
	for _, s := range servers {
		name := s["QualifiedName"]
		if !g.app[moduleOf(name)] {
			continue
		}
		if excludedDoc[name] {
			d.Excluded = append(d.Excluded, ExcludedAgent{Name: name, Tools: atoi(s["ToolCount"])})
			continue
		}
		auth := s["AuthenticationMicroflow"]
		e := AgentEntry{Name: name, Kind: KindMCPServer, Authentication: nonEmpty(auth, "on"), Tools: []AgentTool{}}
		if !isTrue(s["AuthenticationEnabled"]) {
			e.Authentication = "off"
		}
		list, ok := named[name]
		if !ok {
			// Without the model's list, the publish edges name the microflows;
			// the authentication microflow is one of them.
			targets := publish[name]
			for i, t := range targets {
				if t == auth {
					targets = append(targets[:i:i], targets[i+1:]...)
					break
				}
			}
			e.Unnamed = max(atoi(s["ToolCount"])-len(targets), 0)
			for _, t := range targets {
				list = append(list, ServerTool{Microflow: t})
			}
		}
		for _, t := range list {
			if t.Microflow == "" {
				e.Unnamed++
				continue
			}
			x := AgentTool{Name: nonEmpty(t.Name, shortName(t.Microflow)), Type: "microflow", Target: t.Microflow}
			facts.apply(g, &x, agentNode{"MICROFLOW", t.Microflow})
			e.Tools = append(e.Tools, x)
		}
		d.Agents = append(d.Agents, e)
	}
	for _, k := range codeKeys {
		if k[0] == KindMCPServer {
			d.Agents = append(d.Agents, *codeEntries[k])
		}
	}
	sort.Slice(d.Excluded, func(i, j int) bool { return d.Excluded[i].Name < d.Excluded[j].Name })
	return d, nil
}

func isTrue(s string) bool { return s == "1" || strings.EqualFold(s, "true") }

// toolFacts is what the protection facts are read from.
type toolFacts struct {
	entityAccess map[string]bool
	mentionsUser map[string]bool
	rowRules     map[string]bool
}

func loadToolFacts(q Querier, g *agentGraph, d *AgentsData) (*toolFacts, error) {
	f := &toolFacts{entityAccess: map[string]bool{}, mentionsUser: map[string]bool{}, rowRules: map[string]bool{}}
	mfs, err := rows(q, `SELECT QualifiedName, ApplyEntityAccess FROM microflows WHERE MicroflowType = 'MICROFLOW'`)
	if err != nil {
		return nil, err
	}
	for _, m := range mfs {
		f.entityAccess[m["QualifiedName"]] = isTrue(m["ApplyEntityAccess"])
	}
	src, err := rows(q, `SELECT QualifiedName, SourceText FROM source WHERE ObjectType IN ('MICROFLOW', 'NANOFLOW', 'RULE')`)
	if err != nil {
		return nil, err
	}
	d.SourceIndexed = len(src) > 0
	for _, s := range src {
		if callerCheck.MatchString(s["SourceText"]) {
			f.mentionsUser[s["QualifiedName"]] = true
		}
	}
	perms, err := rows(q, `SELECT ElementName, COALESCE(XPathConstraint, '') AS XPath FROM permissions WHERE ElementType = 'ENTITY'`)
	if err != nil {
		return nil, err
	}
	for _, p := range perms {
		if c := ClassifyXPath(p["XPath"]); c == AccessOwn || c == AccessViaUser {
			f.rowRules[p["ElementName"]] = true
		}
	}
	return f, nil
}

// preferUnasked keeps a "asks the user" note only where every path found asks:
// an effect also reached without asking takes that path instead. A certain
// path is not given up for one that only may run.
func (g *agentGraph) preferUnasked(start agentNode, effects []Effect) []Effect {
	if !slices.ContainsFunc(effects, func(e Effect) bool { return len(e.AsksAt) > 0 }) {
		return effects
	}
	free, _ := g.trace(start, true)
	unasked := map[[5]string]Effect{}
	for _, e := range free {
		unasked[e.key()] = e
	}
	for i, e := range effects {
		u, ok := unasked[e.key()]
		switch {
		case !ok || len(e.AsksAt) == 0:
		case !u.MayRun || e.MayRun:
			effects[i] = u
		default:
			effects[i].MayRunUnasked = true
		}
	}
	return effects
}

// apply traces a tool from its target and fills its facts. A disabled tool is
// not traced.
func (f *toolFacts) apply(g *agentGraph, x *AgentTool, n agentNode) {
	if x.Disabled || x.Target == "" {
		return
	}
	if ea, ok := f.entityAccess[n.name]; ok && n.typ == "MICROFLOW" {
		x.EntityAccess = &ea
	}
	effects, flows := g.trace(n, false)
	x.Effects = g.preferUnasked(n, effects)
	for _, v := range flows {
		name := v.node.name
		if !g.app[moduleOf(name)] || !f.mentionsUser[name] {
			continue
		}
		if v.mayRun {
			x.UserCheckMayRun = appendUnique(x.UserCheckMayRun, name)
		} else {
			x.UserCheck = appendUnique(x.UserCheck, name)
		}
	}
	x.RowRules = f.rowRulesOf(g, flows)
}

// rowRulesOf reads each passed flow's own edges, not the effects: those keep
// one path per entity, and the rule holds or not per flow.
func (f *toolFacts) rowRulesOf(g *agentGraph, flows []agentVisit) []RowRule {
	by := map[string]*RowRule{}
	var ents []string
	for _, v := range flows {
		name := v.node.name
		on, known := f.entityAccess[name]
		if !known || v.node.typ != "MICROFLOW" || !g.app[moduleOf(name)] {
			continue
		}
		for _, e := range g.out[v.node] {
			touches := e.kind == "retrieve" || e.kind == "commit" || e.kind == "delete"
			if !touches || e.to.typ != "ENTITY" || !f.rowRules[e.to.name] {
				continue
			}
			r := by[e.to.name]
			if r == nil {
				r = &RowRule{Entity: e.to.name}
				by[e.to.name] = r
				ents = append(ents, e.to.name)
			}
			if on {
				r.AccessOn = appendUnique(r.AccessOn, name)
			} else {
				r.AccessOff = appendUnique(r.AccessOff, name)
			}
		}
	}
	sort.Strings(ents)
	var out []RowRule
	for _, e := range ents {
		out = append(out, *by[e])
	}
	return out
}

// ---------------------------------------------------------------- render

var AgentsMethod = []string{
	"Read from the model and the mxcli catalog (`refresh catalog full` and `source`). Nothing ran against the app.",
	"An agent is an agent document, or a microflow that registers functions with `GenAICommons.Request_AddFunction`. An MCP server is a published MCP service document, or a microflow that calls `MCPServer.AddTool`.",
	"What a tool reaches is followed from its microflow, nanoflow or agent through every call, including microflows passed to Java actions and the enabled tools of agents it runs. The shortest path is shown. Disabled tools are listed and not followed.",
	"A stored save or delete also follows the entity's event handlers; what is found only there is marked \"may run\".",
	"A change or create with no commit of that entity in the same flow is shown as in memory only; a later flow may commit it.",
	"\"Mentions the current user\" means a reached flow of the app uses `$currentUser` or `[%CurrentUser%]`. \"Access rules limit rows per user\" means the entity has at least one access rule whose XPath is about the current user; each reached app microflow that reads, saves or deletes it is named by its own entity access setting.",
	"\"Set to ask the user\" is said only when every path found asks. A step asks where every enabled entry for it in a nested agent requires confirmation.",
}

var AgentsLimits = []string{
	"Agents and tools created at run time as AgentCommons objects are not seen.",
	"Tools added to a request are recognised only for `Request_AddFunction`, `MCPServer.AddTool` and the known GenAI Commons, MCP Client, Agent Commons and Amazon Bedrock actions listed as not followed. An agent set up through a connector's own actions may be missed.",
	"The access rule fact covers retrieves by entity, commits and deletes, not retrieves over an association.",
	"Tools registered by a microflow that is excluded from the project are not listed: it does not run.",
	"The tools of a consumed MCP service are decided by the remote server.",
	"Java and JavaScript code is not read.",
	"A mention of the current user does not prove that the filter is right.",
	"Entity access is shown as a setting. Its effect depends on how the tool is called: the GenAI Commons documentation says function microflows do not respect entity access of the current user.",
	"Event handlers are listed whatever event they are for.",
	"Saves can be missed: a commit or delete of an object whose type is not known inside its flow is listed without an entity, and commits done by an import mapping are not seen. What a started workflow does is not followed.",
	"Prompts are not judged.",
}

// maxNames is how many names a table cell lists.
const maxNames = 5

func capped(items []string) string {
	if len(items) <= maxNames {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:maxNames], ", ") + fmt.Sprintf(" +%d more", len(items)-maxNames)
}

// targetName writes a document name as code and a plain description as it is.
func targetName(e Effect) string {
	if e.In != "" {
		return e.Target + " in `" + e.In + "`"
	}
	if strings.Contains(e.Target, ".") && e.TargetType != targetUnknown {
		return "`" + e.Target + "`"
	}
	return e.Target
}

// effectLabel is an effect as a table cell names it.
func effectLabel(e Effect) string {
	s := targetName(e)
	switch {
	case e.Kind == EffectDeletes:
		s = "deletes " + s
	case e.Kind == EffectEdits:
		s += " (in memory only)"
	case e.TargetType == "KNOWLEDGE_BASE":
		s = "knowledge base " + s
	case e.TargetType == "ASSOCIATION":
		s = "association " + s
	case e.TargetType == "CONSUMED_MCP_SERVICE":
		s = "MCP service " + s
	}
	if e.MayRun {
		s += " (may run)"
	}
	return s
}

// shown is a tool without the "in memory only" effects on entities it also
// certainly saves: one flow changes, another commits. The JSON keeps both.
func shown(x AgentTool) AgentTool {
	saved := map[string]bool{}
	for _, e := range x.Effects {
		if e.Kind == EffectSaves && !e.MayRun {
			saved[e.Target] = true
		}
	}
	var out []Effect
	for _, e := range x.Effects {
		if e.Kind != EffectEdits || !saved[e.Target] {
			out = append(out, e)
		}
	}
	x.Effects = out
	return x
}

// appLabels lists the app's own effects of the given kinds.
func appLabels(x AgentTool, kinds ...string) []string {
	var out []string
	for _, k := range kinds {
		for _, e := range x.Effects {
			if e.Kind == k && e.InModule == "" {
				out = append(out, effectLabel(e))
			}
		}
	}
	return out
}

func hasEffect(x AgentTool, kinds ...string) bool {
	for _, e := range x.Effects {
		for _, k := range kinds {
			if e.Kind == k {
				return true
			}
		}
	}
	return false
}

// stores reports whether a tool saves or deletes an entity, and whether it
// commits or deletes an object whose type is unknown, which may be in memory
// only and so is counted apart.
func stores(x AgentTool) (known, unknown bool) {
	for _, e := range x.Effects {
		if e.Kind != EffectSaves && e.Kind != EffectDeletes {
			continue
		}
		if e.TargetType == targetUnknown {
			unknown = true
		} else {
			known = true
		}
	}
	return known, unknown
}

// countTargets is how many different things an entry's tools do these to,
// objects of unknown type left out.
func countTargets(a AgentEntry, kinds ...string) int {
	seen := map[[3]string]bool{}
	for _, x := range a.Tools {
		for _, e := range x.Effects {
			for _, k := range kinds {
				if e.Kind == k && e.TargetType != targetUnknown {
					seen[[3]string{e.TargetType, e.Target, e.In}] = true
				}
			}
		}
	}
	return len(seen)
}

func approvalFact(x AgentTool) string {
	switch x.Approval {
	case "":
		return "approval not set: this tool starts without asking"
	case ApprovalRunTime:
		return "approval set at run time"
	case "HiddenForUser":
		return "approval: HiddenForUser (runs without asking)"
	case "VisibleForUser":
		return "approval: VisibleForUser (shown to the user, runs without asking)"
	case approvalAsk:
		return "approval: UserConfirmationRequired (waits for the user)"
	}
	return "approval: " + x.Approval
}

func rowRuleFact(r RowRule) string {
	s := "access rules limit rows of `" + r.Entity + "` per user"
	on := "entity access is on in " + capped(codeList(r.AccessOn))
	if len(r.AccessOff) == 0 {
		return s + "; " + on
	}
	s += ", but are not applied in " + capped(codeList(r.AccessOff)) + " (entity access off)"
	if len(r.AccessOn) > 0 {
		s += "; " + on
	}
	return s
}

// asksNote says which nested steps on an effect's path ask the user.
func asksNote(e Effect) string {
	s := ""
	for _, a := range e.AsksAt {
		i := strings.LastIndex(a, " in ")
		s += " (on this path `" + a[i+4:] + "` is set to ask the user before " + a[:i] + ")"
	}
	if e.MayRunUnasked {
		s += "; another path may run it without asking"
	}
	return s
}

func toolFactsText(x AgentTool) string {
	if x.Disabled {
		return "disabled, not traced"
	}
	var f []string
	if x.ApprovalApplies {
		f = append(f, approvalFact(x))
	}
	if x.EntityAccess != nil {
		f = append(f, "entity access "+onOff(*x.EntityAccess))
	}
	if len(x.UserCheck) > 0 {
		f = append(f, "mentions the current user in "+capped(codeList(x.UserCheck)))
	}
	if len(x.UserCheckMayRun) > 0 {
		f = append(f, "an event handler that may run mentions the current user in "+capped(codeList(x.UserCheckMayRun)))
	}
	for _, r := range x.RowRules {
		f = append(f, rowRuleFact(r))
	}
	if s := appLabels(x, EffectStarts); len(s) > 0 {
		f = append(f, "starts workflow "+capped(s))
	}
	n, outside := 0, false
	for _, e := range x.Effects {
		if e.InModule != "" {
			outside = true
		} else if e.Kind == EffectOpaque {
			n++
		}
	}
	if n > 0 {
		f = append(f, "runs code this report cannot read (listed below)")
	}
	if outside {
		f = append(f, "does more inside modules outside the app (listed below)")
	}
	return strings.Join(f, "; ")
}

func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// moduleLine says in one line what a tool does inside one module outside the
// app. Code that cannot be read is named in full.
func moduleLine(module string, effects []Effect) string {
	count := map[[2]string]int{}
	var sends, opaque []string
	for _, e := range effects {
		switch e.Kind {
		case EffectSends:
			sends = appendUnique(sends, sendWord(e))
		case EffectOpaque:
			opaque = append(opaque, targetName(e))
		default:
			count[[2]string{e.Kind, e.TargetType}]++
		}
	}
	var parts []string
	for _, c := range []struct{ kind, typ, verb, one, many string }{
		{EffectReads, "ENTITY", "reads", "entity", "entities"},
		{EffectReads, "ASSOCIATION", "reads", "association", "associations"},
		{EffectReads, "KNOWLEDGE_BASE", "reads", "knowledge base", "knowledge bases"},
		{EffectSaves, "ENTITY", "saves", "entity", "entities"},
		{EffectSaves, targetUnknown, "saves", "object of unknown type", "objects of unknown type"},
		{EffectDeletes, "ENTITY", "deletes", "entity", "entities"},
		{EffectDeletes, targetUnknown, "deletes", "object of unknown type", "objects of unknown type"},
		{EffectEdits, "ENTITY", "changes in memory only", "entity", "entities"},
		{EffectStarts, "WORKFLOW", "starts", "workflow", "workflows"},
	} {
		if n := count[[2]string{c.kind, c.typ}]; n > 0 {
			parts = append(parts, c.verb+" "+countOf(n, c.one, c.many))
		}
	}
	if len(sends) > 0 {
		parts = append(parts, "sends out ("+strings.Join(sends, ", ")+")")
	}
	if len(opaque) > 0 {
		parts = append(parts, "runs code this report cannot read ("+strings.Join(opaque, ", ")+")")
	}
	return "through " + module + ": " + strings.Join(parts, ", ")
}

func sendWord(e Effect) string {
	switch e.TargetType {
	case targetREST, "REST_OPERATION":
		return "REST"
	case targetWebService:
		return "web service"
	case targetExternalAction:
		return "external action"
	case targetDatabaseQuery:
		return "database query"
	}
	return "MCP"
}

var effectVerb = map[string]string{EffectReads: "reads", EffectSaves: "saves", EffectDeletes: "deletes",
	EffectEdits: "changes in memory only", EffectSends: "sends to", EffectStarts: "starts", EffectOpaque: "runs"}

func entryBlocks(a AgentEntry) []Block {
	t := Table{Columns: []string{"Tool", "Runs", "Reads", "Saves / deletes", "Sends out", "Facts"}}
	var paths, opaque, modules []string
	for _, x := range a.Tools {
		x = shown(x)
		runs := "`" + x.Target + "`"
		switch {
		case x.Target == "" && x.Type == "microflow":
			runs = "microflow chosen at run time"
		case x.Target == "":
			runs = ""
		case x.Type != "microflow":
			runs = x.Type + " " + runs
		}
		t.Rows = append(t.Rows, []string{x.Name, runs,
			capped(appLabels(x, EffectReads)),
			capped(appLabels(x, EffectSaves, EffectDeletes, EffectEdits)),
			capped(appLabels(x, EffectSends)),
			toolFactsText(x)})
		byModule := map[string][]Effect{}
		for _, e := range x.Effects {
			if e.InModule != "" {
				byModule[e.InModule] = append(byModule[e.InModule], e)
				continue
			}
			if e.Kind == EffectOpaque {
				opaque = append(opaque, x.Name+": "+targetName(e)+", through `"+strings.Join(e.Path, " → ")+"`"+asksNote(e))
				continue
			}
			if e.Kind != EffectEdits && (len(e.Path) > 2 || len(e.AsksAt) > 0) {
				s := x.Name + " " + effectVerb[e.Kind] + " " + targetName(e) + ": `" + strings.Join(e.Path, " → ") + "`" + asksNote(e)
				if e.MayRun {
					s += " (may run, event handler on `" + e.HandlerOn + "`)"
				}
				paths = append(paths, s)
			}
		}
		var names []string
		for m := range byModule {
			names = append(names, m)
		}
		sort.Strings(names)
		for _, m := range names {
			modules = append(modules, x.Name+" "+moduleLine(m, byModule[m]))
		}
	}
	var out []Block
	if len(a.Tools) > 0 {
		out = append(out, t)
	} else {
		out = append(out, Para{Text: "No tools."})
	}
	for _, s := range []struct {
		title string
		items []string
	}{{"How it gets there:", paths}, {"Code this report cannot read:", opaque}, {"Inside modules outside the app:", modules}} {
		if len(s.items) > 0 {
			out = append(out, Para{Text: s.title}, Bullets{Items: s.items})
		}
	}
	return out
}

func entryIntro(a AgentEntry) string {
	var parts []string
	switch {
	case a.Kind == KindAgent:
		parts = append(parts, "Agent")
		if a.Model != "" {
			parts = append(parts, "Model `"+a.Model+"`")
		}
		if len(a.RunBy) > 0 {
			parts = append(parts, "Run by "+capped(codeList(a.RunBy)))
		} else {
			parts = append(parts, "No app flow names it")
		}
	case a.Kind == KindCodeAgent:
		parts = append(parts, "Agent set up in code by `"+a.Name+"`")
	case a.Authentication == "":
		parts = append(parts, "MCP server set up in code by `"+a.Name+"`", "Authentication is not read")
	case a.Authentication == "off":
		parts = append(parts, "Published MCP server", "Authentication: off")
	case a.Authentication == "on":
		parts = append(parts, "Published MCP server", "Authentication: on, no microflow named")
	default:
		parts = append(parts, "Published MCP server", "Authentication: `"+a.Authentication+"`")
	}
	if a.Unnamed > 0 {
		parts = append(parts, countOf(a.Unnamed, "tool names", "tools name")+" no microflow")
	}
	return strings.Join(parts, ". ") + "."
}

// unseenSections says which agents are known about and not listed.
func unseenSections(d AgentsData) []Section {
	var blocks []Block
	if len(d.RuntimeCallers) > 0 {
		blocks = append(blocks, Para{Text: "These microflows run an agent stored in the database. Its tools are not in the model, so they are not listed here: " +
			strings.Join(codeList(d.RuntimeCallers), ", ") + "."})
	}
	if len(d.OtherToolAdders) > 0 {
		var flows []string
		vias := map[string][]string{}
		for _, a := range d.OtherToolAdders {
			if vias[a.Flow] == nil {
				flows = append(flows, a.Flow)
			}
			vias[a.Flow] = append(vias[a.Flow], a.Via)
		}
		var items []string
		for _, f := range flows {
			items = append(items, "`"+f+"` ("+strings.Join(codeList(vias[f]), ", ")+")")
		}
		blocks = append(blocks, Para{Text: "These microflows add tools in a way this report does not follow: " + strings.Join(items, ", ") + "."})
	}
	if len(d.Excluded) > 0 {
		var items []string
		for _, e := range d.Excluded {
			items = append(items, "`"+e.Name+"` ("+countOf(e.Tools, "tool", "tools")+")")
		}
		blocks = append(blocks, Para{Text: "Excluded from the project, so not listed: " + strings.Join(items, ", ")})
	}
	if blocks == nil {
		return nil
	}
	return []Section{{ID: "unseen", Title: "Agents this report cannot see", Blocks: blocks}}
}

// AgentsSummary is the headline count of an agents report, which the agents
// page leads with and the security page repeats in one line.
type AgentsSummary struct {
	Agents         int `json:"agents"`
	MCPServers     int `json:"mcpServers"`
	Tools          int `json:"tools"`
	KnowledgeBases int `json:"knowledgeBases"`
	Disabled       int `json:"disabled,omitempty"`
	// SaveOrDelete counts tools that save or delete an entity; UnknownOnly
	// those that only commit or delete objects of unknown type.
	SaveOrDelete int `json:"saveOrDelete"`
	UnknownOnly  int `json:"unknownOnly,omitempty"`
	SendOut      int `json:"sendOut"`
}

// SummarizeAgents counts an agents report's entries and tools.
func SummarizeAgents(d AgentsData) AgentsSummary {
	var s AgentsSummary
	for _, a := range d.Agents {
		if a.Kind == KindMCPServer {
			s.MCPServers++
		} else {
			s.Agents++
		}
		for _, x := range a.Tools {
			if x.Type == toolKnowledgeBase {
				s.KnowledgeBases++
			} else {
				s.Tools++
			}
			if x.Disabled && x.Type != toolKnowledgeBase {
				s.Disabled++
			}
			switch known, unknown := stores(x); {
			case known:
				s.SaveOrDelete++
			case unknown:
				s.UnknownOnly++
			}
			if hasEffect(x, EffectSends) {
				s.SendOut++
			}
		}
	}
	return s
}

// Line is the security page's one line on the app's agents.
func (s AgentsSummary) Line() string {
	return fmt.Sprintf("AI agents: %s and %s with %s; %d can save or delete data and %d can send data out. What each tool reaches: `mxcli report agents`.",
		countOf(s.Agents, "agent", "agents"), countOf(s.MCPServers, "MCP server", "MCP servers"),
		countOf(s.Tools, "tool", "tools"), s.SaveOrDelete, s.SendOut)
}

// RenderAgents builds the agents page.
func RenderAgents(env *Envelope, ann *Annotations) (Doc, error) {
	var d AgentsData
	if err := env.Decode(&d); err != nil {
		return Doc{}, err
	}
	doc := Doc{Title: "AI agents", Subtitle: "What each agent's tools can reach"}
	sum := SummarizeAgents(d)
	agents, servers, tools, knowledge := sum.Agents, sum.MCPServers, sum.Tools, sum.KnowledgeBases
	disabled, writing, unknownOnly, sending := sum.Disabled, sum.SaveOrDelete, sum.UnknownOnly, sum.SendOut
	toolNote := ""
	if disabled > 0 {
		toolNote = fmt.Sprintf("%d disabled", disabled)
	}
	const counted = "includes modules outside the app and event handlers that may run"
	writeNote := counted
	if unknownOnly > 0 {
		writeNote += fmt.Sprintf("; %d more only commit or delete objects of unknown type", unknownOnly)
	}
	doc.Stats = []Stat{
		{Label: "agents", Value: fmt.Sprint(agents)},
		{Label: "MCP servers", Value: fmt.Sprint(servers)},
		{Label: "tools", Value: fmt.Sprint(tools), Note: toolNote},
		{Label: "knowledge bases", Value: fmt.Sprint(knowledge)},
		{Label: "tools that save or delete data", Value: fmt.Sprint(writing), Note: writeNote},
		{Label: "tools that send data out", Value: fmt.Sprint(sending), Note: counted},
	}
	if len(d.Agents) == 0 {
		doc.Sections = append(doc.Sections, Section{ID: "none", Title: "Agents", Blocks: []Block{Callout{Kind: "info",
			Text: "No agent was found in the model. Agents stored in the database (AgentCommons) are not visible here, so this is not a statement that the app has none."}}})
		doc.Sections = append(doc.Sections, unseenSections(d)...)
		return Frame(env, ann, doc), nil
	}
	ov := Table{Columns: []string{"Agent", "Kind", "Tools", "Knowledge bases", "Reads", "Saves / deletes", "Sends out"}}
	for _, a := range d.Agents {
		kbs := 0
		for _, x := range a.Tools {
			if x.Type == toolKnowledgeBase {
				kbs++
			}
		}
		ov.Rows = append(ov.Rows, []string{"`" + a.Name + "`", a.Kind, fmt.Sprint(len(a.Tools) - kbs), fmt.Sprint(kbs),
			fmt.Sprint(countTargets(a, EffectReads)), fmt.Sprint(countTargets(a, EffectSaves, EffectDeletes)),
			fmt.Sprint(countTargets(a, EffectSends))})
	}
	ovBlocks := []Block{ov}
	if !d.SourceIndexed {
		ovBlocks = append([]Block{Callout{Kind: "warn", Text: "Microflow bodies were not indexed, so no flow can be seen to mention the current user."}}, ovBlocks...)
	}
	doc.Sections = append(doc.Sections, Section{ID: "overview", Title: "Overview",
		Intro:  "How many different things each one's tools read, save or delete, and send to, counting every module.",
		Blocks: ovBlocks})
	doc.Sections = append(doc.Sections, unseenSections(d)...)
	for i, a := range d.Agents {
		doc.Sections = append(doc.Sections, Section{ID: fmt.Sprintf("agent-%d", i+1), Title: a.Name,
			Intro: entryIntro(a), Blocks: entryBlocks(a)})
	}
	return Frame(env, ann, doc), nil
}
