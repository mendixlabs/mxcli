// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/sdk/agenteditor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// workflowDisabledMarker ends the label of a tool or knowledge base that is
// switched off.
const workflowDisabledMarker = " (disabled)"

// workflowStep is a drawn step that runs a microflow, which may run agents.
type workflowStep struct {
	id, microflow string
}

// workflowAgentSources holds the documents the agents of a workflow are read
// from, by qualified name.
type workflowAgentSources struct {
	agents     map[string]*agenteditor.Agent
	microflows map[string]*microflows.Microflow
}

// loadWorkflowAgentSources reads the agents and microflows of the project. It
// returns nil when the project has no agent, without reading the microflows. Of
// two documents with one name the one that is not excluded counts.
func loadWorkflowAgentSources(ctx *ExecContext, h *ContainerHierarchy) (*workflowAgentSources, error) {
	agents, err := ctx.Backend.ListAgentEditorAgents()
	if err != nil || len(agents) == 0 {
		return nil, err
	}
	mfs, err := ctx.Backend.ListMicroflows()
	if err != nil {
		return nil, err
	}
	s := &workflowAgentSources{
		agents:     make(map[string]*agenteditor.Agent),
		microflows: make(map[string]*microflows.Microflow),
	}
	for _, a := range agents {
		qn := h.GetQualifiedName(a.ContainerID, a.Name)
		if old, ok := s.agents[qn]; !ok || old.Excluded && !a.Excluded {
			s.agents[qn] = a
		}
	}
	for _, mf := range mfs {
		qn := h.GetQualifiedName(mf.ContainerID, mf.Name)
		if old, ok := s.microflows[qn]; !ok || old.Excluded && !mf.Excluded {
			s.microflows[qn] = mf
		}
	}
	return s, nil
}

// agentsRunBy lists the agents a microflow runs, in the order found: those a
// Java action is handed, here, in a loop, in a microflow it calls or in one it
// passes to a Java action. A document of the parameter type that is no agent (a
// model, a knowledge base, an MCP service) is ignored. An agent picked at run
// time, as an AgentCommons.Agent object, cannot be known and is not listed.
func (s *workflowAgentSources) agentsRunBy(microflow string) []string {
	var found []string
	listed := make(map[string]bool)
	visited := make(map[string]bool)
	var visit func(string)
	visit = func(qn string) {
		mf := s.microflows[qn]
		if mf == nil || visited[qn] {
			return
		}
		visited[qn] = true
		objects, _ := collectAllObjectsAndFlows(mf.ObjectCollection)
		for _, obj := range objects {
			activity, ok := obj.(*microflows.ActionActivity)
			if !ok {
				continue
			}
			switch a := activity.Action.(type) {
			case *microflows.MicroflowCallAction:
				if a.MicroflowCall != nil {
					visit(a.MicroflowCall.Microflow)
				}
			case *microflows.JavaActionCallAction:
				for _, m := range a.ParameterMappings {
					if m == nil {
						continue
					}
					switch v := m.Value.(type) {
					case *microflows.MicroflowParameterValue:
						visit(v.Microflow)
					case *microflows.CustomBlobDocumentCodeActionParameterValue:
						if name := v.CustomDocument; s.agents[name] != nil && !listed[name] {
							listed[name] = true
							found = append(found, name)
						}
					}
				}
			}
		}
	}
	visit(microflow)
	return found
}

// workflowAgentLink is a line between a step, an agent or a resource.
type workflowAgentLink struct {
	from, to string
	disabled bool
}

// workflowDetail is one "<key>: <value>" line of a node's details.
type workflowDetail struct {
	key, value string
}

// workflowAgentMap collects the agents and resources attached to a workflow
// diagram. Each is one node however often it is used.
type workflowAgentMap struct {
	r       *workflowMermaid
	sources *workflowAgentSources

	nodes []string
	links []*workflowAgentLink

	agentIDs, resourceIDs []string // in the order first met
	agentByName           map[string]string
	resourceByContent     map[string]string
	linkByEnds            map[[2]string]*workflowAgentLink
}

// attachAgents adds to the drawn steps the agents they run and what those use.
// load is only called when a step runs a microflow. A failure to read is noted
// in the output, and the workflow is drawn without agents.
func (r *workflowMermaid) attachAgents(load func() (*workflowAgentSources, error)) {
	if len(r.steps) == 0 {
		return
	}
	sources, err := load()
	if err != nil {
		r.agentsNotShown = strings.Join(strings.Fields(err.Error()), " ")
		return
	}
	if sources == nil {
		return
	}
	r.agentMap = &workflowAgentMap{
		r:                 r,
		sources:           sources,
		agentByName:       make(map[string]string),
		resourceByContent: make(map[string]string),
		linkByEnds:        make(map[[2]string]*workflowAgentLink),
	}
	for _, step := range r.steps {
		for _, name := range sources.agentsRunBy(step.microflow) {
			r.agentMap.useAgent(step.id, name, false)
		}
	}
}

// link joins two nodes once. A plain line has no direction, so two agents using
// each other get one; it is marked disabled only when every use of it is.
func (m *workflowAgentMap) link(from, to string, disabled bool) {
	ends := [2]string{min(from, to), max(from, to)}
	if l, ok := m.linkByEnds[ends]; ok {
		l.disabled = l.disabled && disabled
		return
	}
	l := &workflowAgentLink{from: from, to: to, disabled: disabled}
	m.linkByEnds[ends] = l
	m.links = append(m.links, l)
}

func (m *workflowAgentMap) linkLines() []string {
	lines := make([]string, 0, len(m.links))
	for _, l := range m.links {
		if l.disabled {
			lines = append(lines, fmt.Sprintf(`    %s ---|"disabled"| %s`, l.from, l.to))
		} else {
			lines = append(lines, fmt.Sprintf("    %s --- %s", l.from, l.to))
		}
	}
	return lines
}

func (m *workflowAgentMap) addNode(id, open, label, close string, details []workflowDetail) {
	m.nodes = append(m.nodes, fmt.Sprintf(`    %s%s"%s"%s`, id, open, label, close))
	for _, d := range details {
		m.r.detail(id, d.key, d.value)
	}
}

// useAgent links from to an agent, drawing the agent and what it uses when it
// is met for the first time, which also ends a cycle of agents.
func (m *workflowAgentMap) useAgent(from, name string, disabled bool) {
	if id, ok := m.agentByName[name]; ok {
		m.link(from, id, disabled)
		return
	}
	a := m.sources.agents[name]
	id := fmt.Sprintf("a%d", len(m.agentIDs)+1)
	m.agentByName[name] = id
	m.agentIDs = append(m.agentIDs, id)

	details := []workflowDetail{{"Agent", name}, {"Usage type", a.UsageType}}
	if a.Entity != nil {
		details = append(details, workflowDetail{"Context entity", a.Entity.QualifiedName})
	}
	details = append(details, workflowDetail{"Tool choice", a.ToolChoice}, workflowDetail{"Description", a.Description})
	hasModel := a.Model != nil && a.Model.QualifiedName != ""
	if !hasModel {
		details = append(details, workflowDetail{"Model", "not set"})
	}
	m.addNode(id, "(", workflowMermaidLabel("Agent: "+a.Name), ")", details)
	m.link(from, id, disabled)

	if hasModel {
		m.drawModel(id, a)
	}
	m.drawKnowledgeBases(id, a)
	m.drawTools(id, a)
}

// useResource links from to a resource node, shared by all uses with the same
// shape, label and details, and returns its ID.
func (m *workflowAgentMap) useResource(from, open, label, close string, enabled bool, details []workflowDetail) string {
	content := fmt.Sprintf("%q %q %v %q", open, label, enabled, details)
	id, ok := m.resourceByContent[content]
	if !ok {
		id = fmt.Sprintf("r%d", len(m.resourceIDs)+1)
		m.resourceByContent[content] = id
		m.resourceIDs = append(m.resourceIDs, id)
		if enabled {
			label = workflowMermaidLabel(label)
		} else {
			// The name is cut, so that the marker always fits.
			label = workflowMermaidLabel(workflowMermaidCut(label, workflowMermaidLabelMax-len(workflowDisabledMarker)) + workflowDisabledMarker)
		}
		m.addNode(id, open, label, close, details)
	}
	m.link(from, id, false)
	return id
}

func (m *workflowAgentMap) drawModel(agentID string, a *agenteditor.Agent) {
	label := "Model: " + shortDocName(a.Model.QualifiedName)
	var selected string
	if s := a.SelectedModel; s != nil {
		selected = s.Name
		if selected == "" {
			selected = s.ID
		}
	}
	if selected != "" {
		label += " (" + selected + ")"
	}
	m.useResource(agentID, "[/", label, "/]", true,
		[]workflowDetail{{"Model", a.Model.QualifiedName}, {"Selected model", selected}})
}

// workflowToolDocument is the qualified name of the document a tool or
// knowledge base points at, and the name to show for it: the document's, else
// its own.
func workflowToolDocument(doc *agenteditor.DocRef, ownName string) (qn, name string) {
	if doc != nil {
		qn = doc.QualifiedName
	}
	if name = shortDocName(qn); name == "" {
		name = ownName
	}
	return qn, name
}

func (m *workflowAgentMap) drawKnowledgeBases(agentID string, a *agenteditor.Agent) {
	for _, kb := range a.KBTools {
		qn, name := workflowToolDocument(kb.Document, kb.Name)
		if name == "" {
			continue
		}
		m.useResource(agentID, "[(", "Knowledge base: "+name, ")]", kb.Enabled, []workflowDetail{
			{"Knowledge base", qn}, {"Collection", kb.CollectionIdentifier}, {"Description", kb.Description}})
	}
}

// drawTools draws an agent's MCP services, then the agents it has as tools, then
// its other tools.
func (m *workflowAgentMap) drawTools(agentID string, a *agenteditor.Agent) {
	var mcp, agents, others []agenteditor.AgentTool
	for _, t := range a.Tools {
		switch {
		case t.Document != nil && m.sources.agents[t.Document.QualifiedName] != nil:
			agents = append(agents, t)
		case t.ToolType == "MCP":
			mcp = append(mcp, t)
		default:
			others = append(others, t)
		}
	}
	approval := func(t agenteditor.AgentTool) workflowDetail {
		d := workflowDetail{key: "Approval"}
		if t.UserAccessApproval == "UserConfirmationRequired" {
			d.value = "the user confirms each call"
		}
		return d
	}

	for _, t := range mcp {
		qn, name := workflowToolDocument(t.Document, t.Name)
		if name == "" {
			continue
		}
		m.useResource(agentID, "{{", "MCP service: "+name, "}}", t.Enabled, []workflowDetail{
			{"MCP service", qn}, approval(t), {"Description", t.Description}})
	}
	for _, t := range agents {
		m.useAgent(agentID, t.Document.QualifiedName, !t.Enabled)
	}
	for _, t := range others {
		var qn string
		if t.Document != nil {
			qn = t.Document.QualifiedName
		}
		name := t.Name
		if name == "" {
			name = shortDocName(qn)
		}
		if name == "" {
			continue
		}
		key := "Microflow"
		if t.ToolType == "Nanoflow" {
			key = "Nanoflow"
		}
		id := m.useResource(agentID, "[", "Tool: "+name, "]", t.Enabled, []workflowDetail{
			{key, qn}, approval(t), {"Description", t.Description}})
		// Only a microflow tool is followed: a nanoflow tool is not among the
		// microflows, and its own calls are not read.
		for _, sub := range m.sources.agentsRunBy(qn) {
			m.useAgent(id, sub, false)
		}
	}
}
