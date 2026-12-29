// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/wfnames"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// workflowMermaidLabelMax is the longest node or edge label, in runes.
const workflowMermaidLabelMax = 60

// workflowToMermaid generates a Mermaid flowchart for a workflow. A stored
// workflow is a tree of flows rather than a graph of sequence flows, so the
// edges are derived from the nesting: every outcome flow rejoins at the activity
// after the one that carries it, unless it ends or jumps. A step that runs an
// agent gets the agent and what it uses attached.
func workflowToMermaid(ctx *ExecContext, name ast.QualifiedName) error {
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}

	allWorkflows, err := ctx.Backend.ListWorkflows()
	if err != nil {
		return mdlerrors.NewBackend("list workflows", err)
	}

	wf, ok := pickLive(allWorkflows,
		func(w *workflows.Workflow) bool {
			return h.GetModuleName(h.FindModuleID(w.ContainerID)) == name.Module && w.Name == name.Name
		},
		func(w *workflows.Workflow) bool { return w.Excluded },
	)
	if !ok {
		return mdlerrors.NewNotFound("workflow", name.String())
	}

	out, err := renderWorkflowMermaid(wf, func() (*workflowAgentSources, error) {
		return loadWorkflowAgentSources(ctx, h)
	})
	if err != nil {
		return err
	}
	fmt.Fprint(ctx.Output, out)
	return nil
}

// edgeEnd is an open end of the diagram: the node the next edge leaves from,
// and the label that edge carries.
type edgeEnd struct {
	id, label string
}

// workflowMermaid collects the lines of one workflow diagram. Node IDs are
// numbered in visiting order, so the output is the same on every run.
type workflowMermaid struct {
	nodes  []string // node and subgraph lines
	edges  []string
	agents []string            // node IDs of AI agent tasks
	info   map[string][]string // node ID -> detail lines
	notes  map[string]string   // node ID -> annotation, printed after the details

	nodeCount, subgraphCount, depth int

	activities map[string]workflows.WorkflowActivity // activity name -> activity
	rendered   map[string]string                     // activity name -> node ID
	jumps      []edgeEnd                             // jump node ID and target name

	steps          []workflowStep // steps that run a microflow, in the order drawn
	agentMap       *workflowAgentMap
	agentsNotShown string // why the agents could not be read
}

func renderWorkflowMermaid(wf *workflows.Workflow, loadAgents func() (*workflowAgentSources, error)) (string, error) {
	r := &workflowMermaid{
		info:       make(map[string][]string),
		notes:      make(map[string]string),
		activities: make(map[string]workflows.WorkflowActivity),
		rendered:   make(map[string]string),
	}
	// A jump may point forward, so its label needs the target before it is drawn.
	wfnames.WalkActivities(wf, func(act workflows.WorkflowActivity) {
		if _, seen := r.activities[act.GetName()]; !seen && act.GetName() != "" {
			r.activities[act.GetName()] = act
		}
	})

	var main []workflows.WorkflowActivity
	if wf.Flow != nil {
		main = wf.Flow.Activities
	}
	// The main flow always has one start and, when a path reaches its end, one
	// End: below Mendix 11.3 no End is stored.
	var start string
	var open []edgeEnd
	if len(main) > 0 {
		if s, ok := main[0].(*workflows.StartWorkflowActivity); ok {
			open = r.renderActivity(s, nil)
			start = open[0].id
			main = main[1:]
		}
	}
	if start == "" {
		start = r.terminal("Start", nil)
		open = []edgeEnd{{id: start}}
	}
	open = r.renderFlow(&workflows.Flow{Activities: main}, open)
	if len(open) > 0 && (len(main) == 0 || !isWorkflowEnd(main[len(main)-1])) {
		r.terminal("End", open)
	}

	for _, esp := range wf.EventSubProcesses {
		if esp != nil {
			r.renderEventSubProcess(esp)
		}
	}

	for _, j := range r.jumps {
		if target, ok := r.rendered[j.label]; ok {
			r.edges = append(r.edges, fmt.Sprintf("    %s -.-> %s", j.id, target))
		}
	}

	r.attachAgents(loadAgents)

	return r.output(start)
}

func isWorkflowEnd(act workflows.WorkflowActivity) bool {
	_, ok := act.(*workflows.EndWorkflowActivity)
	return ok
}

func (r *workflowMermaid) output(start string) (string, error) {
	for id, note := range r.notes {
		r.detail(id, "Note", note)
	}
	var sb strings.Builder
	sb.WriteString("flowchart TD\n")
	// Agent nodes follow the workflow's nodes, and their links its edges.
	var agentNodes, agentLinks []string
	if r.agentMap != nil {
		agentNodes, agentLinks = r.agentMap.nodes, r.agentMap.linkLines()
	}
	for _, lines := range [][]string{r.nodes, agentNodes, r.edges, agentLinks} {
		for _, line := range lines {
			sb.WriteString(line + "\n")
		}
	}
	fmt.Fprintf(&sb, "    style %s fill:#4CAF50,color:#fff\n", start)
	if len(r.agents) > 0 {
		sb.WriteString("    classDef agent fill:#7E57C2,color:#fff\n")
		fmt.Fprintf(&sb, "    class %s agent\n", strings.Join(r.agents, ","))
	}
	if m := r.agentMap; m != nil {
		if len(m.agentIDs) > 0 {
			sb.WriteString("    classDef agentDoc fill:#D1C4E9,stroke:#7E57C2,color:#222\n")
			fmt.Fprintf(&sb, "    class %s agentDoc\n", strings.Join(m.agentIDs, ","))
		}
		if len(m.resourceIDs) > 0 {
			sb.WriteString("    classDef resource fill:#F5F5F5,stroke:#7E57C2,color:#222\n")
			fmt.Fprintf(&sb, "    class %s resource\n", strings.Join(m.resourceIDs, ","))
		}
	}

	// Metadata for the webview, as renderFlowMermaid emits it.
	sb.WriteString("\n%% @type flowchart\n")
	sb.WriteString("%% @direction TD\n")
	if r.agentsNotShown != "" {
		sb.WriteString("%% Agents are not shown: " + r.agentsNotShown + "\n")
	}
	if len(r.info) > 0 {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(r.info); err != nil {
			return "", fmt.Errorf("encode node details: %w", err)
		}
		sb.WriteString("%% @nodeinfo " + strings.TrimSuffix(buf.String(), "\n") + "\n")
	}
	return sb.String(), nil
}

func (r *workflowMermaid) line(format string, args ...any) {
	r.nodes = append(r.nodes, strings.Repeat("    ", r.depth+1)+fmt.Sprintf(format, args...))
}

// terminal adds a Start or End node. Its label is fixed text, written unquoted
// as the microflow diagram writes it.
func (r *workflowMermaid) terminal(label string, entries []edgeEnd) string {
	r.nodeCount++
	id := fmt.Sprintf("n%d", r.nodeCount)
	r.line("%s([%s])", id, label)
	r.connect(entries, id)
	return id
}

// node adds a node of the shape given by its brackets, draws an edge to it from
// every entry and returns its ID.
func (r *workflowMermaid) node(open, label, close string, entries []edgeEnd) string {
	r.nodeCount++
	id := fmt.Sprintf("n%d", r.nodeCount)
	r.line(`%s%s"%s"%s`, id, open, workflowMermaidLabel(label), close)
	r.connect(entries, id)
	return id
}

func (r *workflowMermaid) connect(entries []edgeEnd, to string) {
	for _, e := range entries {
		if label := workflowMermaidLabel(e.label); label != "" {
			r.edges = append(r.edges, fmt.Sprintf(`    %s -->|"%s"| %s`, e.id, label, to))
		} else {
			r.edges = append(r.edges, fmt.Sprintf("    %s --> %s", e.id, to))
		}
	}
}

func (r *workflowMermaid) detail(id, key, value string) {
	if value = strings.TrimSpace(value); value != "" {
		r.info[id] = append(r.info[id], key+": "+value)
	}
}

// register records where an activity was drawn: the node a jump to it points
// at, and its note.
func (r *workflowMermaid) register(id, name, note string) {
	if _, seen := r.rendered[name]; !seen && name != "" {
		r.rendered[name] = id
	}
	r.notes[id] = note
}

// renderFlow draws the activities of a flow one after the other, starting from
// the given open ends, and returns the ends that are still open. A nil or empty
// flow passes its entries through.
func (r *workflowMermaid) renderFlow(flow *workflows.Flow, entries []edgeEnd) []edgeEnd {
	if flow == nil {
		return entries
	}
	for _, act := range flow.Activities {
		entries = r.renderActivity(act, entries)
	}
	return entries
}

func (r *workflowMermaid) renderActivity(act workflows.WorkflowActivity, entries []edgeEnd) []edgeEnd {
	// draw adds the node of this activity and records it.
	draw := func(open, kind, caption, close string) string {
		id := r.node(open, workflowMermaidKind(kind, caption), close, entries)
		var note string
		if an, ok := act.(interface{ GetAnnotation() string }); ok {
			note = an.GetAnnotation()
		}
		r.register(id, act.GetName(), note)
		return id
	}
	itself := func(id string) []edgeEnd { return []edgeEnd{{id: id}} }

	switch a := act.(type) {
	case nil, *workflows.EndOfParallelSplitPathActivity, *workflows.EndOfBoundaryEventPathActivity,
		*workflows.WorkflowAnnotationActivity, *workflows.EventSubProcessStartActivity:
		// Nothing to draw. An event sub-process draws its own start event.
		return entries
	case *workflows.StartWorkflowActivity:
		id := r.terminal("Start", entries)
		r.register(id, a.Name, a.Annotation)
		return itself(id)
	case *workflows.EndWorkflowActivity:
		r.register(r.terminal("End", entries), a.Name, a.Annotation)
		return nil
	case *workflows.UserTask:
		kind := "User task"
		if a.IsMulti {
			kind = "Multi-user task"
		}
		id := draw("[", kind, workflowActivityLabel(a), "]")
		r.detail(id, "Page", a.Page)
		r.detail(id, "Due", a.DueDate)
		var exits []edgeEnd
		drawn := false
		for _, o := range a.Outcomes {
			if o == nil {
				continue
			}
			drawn = true
			label := o.Value
			if label == "" {
				label = o.Caption
			}
			if label == "" {
				label = o.Name
			}
			exits = append(exits, r.renderFlow(o.Flow, []edgeEnd{{id: id, label: label}})...)
		}
		if !drawn {
			exits = itself(id)
		}
		r.renderBoundaryEvents(id, a.BoundaryEvents)
		return exits
	case *workflows.CallMicroflowTask:
		kind := "Call microflow"
		if a.IsAgent {
			kind = "AI agent task"
		}
		caption := workflowActivityLabel(a)
		if caption == "" {
			caption = shortDocName(a.Microflow)
		}
		id := draw("[", kind, caption, "]")
		if a.IsAgent {
			r.agents = append(r.agents, id)
		}
		r.steps = append(r.steps, workflowStep{id: id, microflow: a.Microflow})
		r.detail(id, "Microflow", a.Microflow)
		exits := r.renderConditionOutcomes(id, a.Outcomes)
		r.renderBoundaryEvents(id, a.BoundaryEvents)
		return exits
	case *workflows.SystemTask:
		caption := workflowActivityLabel(a)
		if caption == "" {
			caption = shortDocName(a.Microflow)
		}
		id := draw("[", "Call microflow", caption, "]")
		r.steps = append(r.steps, workflowStep{id: id, microflow: a.Microflow})
		r.detail(id, "Microflow", a.Microflow)
		return r.renderConditionOutcomes(id, a.Outcomes)
	case *workflows.CallWorkflowActivity:
		caption := workflowActivityLabel(a)
		if caption == "" {
			caption = shortDocName(a.Workflow)
		}
		id := draw("[[", "Call workflow", caption, "]]")
		r.detail(id, "Workflow", a.Workflow)
		r.renderBoundaryEvents(id, a.BoundaryEvents)
		return itself(id)
	case *workflows.ExclusiveSplitActivity:
		// The decision's label is its own text, with no kind in front.
		caption := a.Caption
		if caption == "" {
			caption = a.Expression
		}
		if caption == "" {
			caption = "Decision"
		}
		id := draw("{", caption, "", "}")
		r.detail(id, "Expression", a.Expression)
		return r.renderConditionOutcomes(id, a.Outcomes)
	case *workflows.ParallelSplitActivity:
		id := draw("{{", "Parallel split", "", "}}")
		var ends []edgeEnd
		drawn := false
		for _, o := range a.Outcomes {
			if o == nil {
				continue
			}
			drawn = true
			ends = append(ends, r.renderFlow(o.Flow, itself(id))...)
		}
		switch {
		case !drawn:
			return itself(id)
		case len(ends) == 0:
			return nil
		}
		return itself(r.node("{{", "Join", "}}", ends))
	case *workflows.JumpToActivity:
		target := a.TargetActivity
		if t, ok := r.activities[a.TargetActivity]; ok && t.GetCaption() != "" {
			target = t.GetCaption()
		}
		id := draw("[", "Jump to", target, "]")
		r.jumps = append(r.jumps, edgeEnd{id: id, label: a.TargetActivity})
		return nil
	case *workflows.WaitForTimerActivity:
		id := draw("([", "Wait for timer", workflowActivityLabel(a), "])")
		r.detail(id, "Delay", a.DelayExpression)
		return itself(id)
	case *workflows.WaitForNotificationActivity:
		id := draw("([", "Wait for notification", workflowActivityLabel(a), "])")
		r.renderBoundaryEvents(id, a.BoundaryEvents)
		return itself(id)
	case *workflows.NotificationActivity:
		return itself(draw("([", "Notification", workflowActivityLabel(a), "])"))
	case *workflows.AdHocSubProcessActivity:
		return r.renderAdHocSubProcess(a, entries)
	case *workflows.GenericWorkflowActivity:
		kind := strings.TrimPrefix(a.TypeString, "Workflows$")
		return itself(draw("[", kind, workflowActivityLabel(a), "]"))
	default:
		return itself(draw("[", a.ActivityType(), workflowActivityLabel(a), "]"))
	}
}

// renderConditionOutcomes draws the outcome flows of a decision or a microflow
// call and returns their open ends.
func (r *workflowMermaid) renderConditionOutcomes(id string, outcomes []workflows.ConditionOutcome) []edgeEnd {
	var exits []edgeEnd
	drawn := false
	for _, outcome := range outcomes {
		var label string
		switch o := outcome.(type) {
		case nil:
			continue
		case *workflows.BooleanConditionOutcome:
			label = o.GetName()
		case *workflows.EnumerationValueConditionOutcome:
			label = shortDocName(o.Value)
			if label == "" {
				label = "empty"
			}
		case *workflows.VoidConditionOutcome:
			if len(outcomes) > 1 {
				label = "default"
			}
		}
		drawn = true
		exits = append(exits, r.renderFlow(outcome.GetFlow(), []edgeEnd{{id: id, label: label}})...)
	}
	if !drawn {
		return []edgeEnd{{id: id}}
	}
	return exits
}

// renderBoundaryEvents draws each boundary event of an activity with its path,
// which does not rejoin the flow the activity is on.
func (r *workflowMermaid) renderBoundaryEvents(activityID string, events []*workflows.BoundaryEvent) {
	for _, e := range events {
		if e == nil {
			continue
		}
		kind := "Timer"
		caption := e.Caption
		if e.IsNotification() {
			kind = "Notification"
			if caption == "" {
				caption = e.Name
			}
		} else if caption == "" {
			caption = e.TimerDelay
		}
		if e.IsNonInterrupting() {
			kind = "Non-interrupting " + strings.ToLower(kind)
		}
		id := r.node("([", workflowMermaidKind(kind, caption), "])", nil)
		r.detail(id, "Delay", e.TimerDelay)
		r.edges = append(r.edges, fmt.Sprintf("    %s -.-> %s", activityID, id))
		r.renderFlow(e.Flow, []edgeEnd{{id: id}})
	}
}

// openSubgraph starts a subgraph; the lines up to closeSubgraph belong to it.
func (r *workflowMermaid) openSubgraph(title string) string {
	r.subgraphCount++
	id := fmt.Sprintf("s%d", r.subgraphCount)
	r.line(`subgraph %s["%s"]`, id, workflowMermaidLabel(title))
	r.depth++
	return id
}

func (r *workflowMermaid) closeSubgraph() {
	r.depth--
	r.line("end")
}

// renderAdHocSubProcess draws the flows of an ad-hoc sub-process side by side:
// they run in any order, so none has an incoming edge and none leads on. The
// sub-process as a whole is what the surrounding flow enters and leaves.
func (r *workflowMermaid) renderAdHocSubProcess(a *workflows.AdHocSubProcessActivity, entries []edgeEnd) []edgeEnd {
	id := r.openSubgraph(workflowMermaidKind("Ad-hoc sub-process", workflowActivityLabel(a)))
	r.connect(entries, id)
	r.register(id, a.Name, a.Annotation)
	r.detail(id, "Completes when", a.CompletionCondition)
	r.line("direction TB")
	for _, flow := range a.Flows {
		r.renderFlow(flow, nil)
	}
	r.closeSubgraph()
	return []edgeEnd{{id: id}}
}

func (r *workflowMermaid) renderEventSubProcess(esp *workflows.EventSubProcess) {
	caption := esp.Caption
	if caption == "" {
		caption = esp.Name
	}
	id := r.openSubgraph(workflowMermaidKind("Event sub-process", caption))
	r.notes[id] = esp.Annotation
	var open []edgeEnd
	if s := esp.Start(); s != nil {
		kind := "Interrupting"
		if !s.Interrupting {
			kind = "Non-interrupting"
		}
		if s.Timer {
			kind += " timer"
		} else {
			kind += " notification"
		}
		start := r.node("([", workflowMermaidKind(kind, s.Caption), "])", nil)
		r.register(start, s.Name, s.Annotation)
		open = []edgeEnd{{id: start}}
	}
	r.renderFlow(esp.Flow, open)
	r.closeSubgraph()
}

// workflowActivityLabel is an activity's caption, else its name.
func workflowActivityLabel(a workflows.WorkflowActivity) string {
	if c := a.GetCaption(); c != "" {
		return c
	}
	return a.GetName()
}

// workflowMermaidKind is "<kind>: <caption>", or the kind alone when there is no
// caption or it only repeats the kind, as Studio Pro's default captions do.
func workflowMermaidKind(kind, caption string) string {
	if c := strings.TrimSpace(caption); c == "" || strings.EqualFold(c, kind) {
		return kind
	}
	return kind + ": " + caption
}

// workflowMermaidCut makes s one line of at most limit runes: whitespace runs
// become one space, and a cut ends in an ellipsis.
func workflowMermaidCut(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if runes := []rune(s); len(runes) > limit {
		s = string(runes[:limit-3]) + "..."
	}
	return s
}

// workflowMermaidLabel makes s safe inside a quoted Mermaid label: it is cut to
// one line of workflowMermaidLabelMax runes, and then escaped. Mermaid renders
// HTML in labels, so angle brackets are escaped too.
func workflowMermaidLabel(s string) string {
	s = sanitizeMermaidLabel(workflowMermaidCut(s, workflowMermaidLabelMax))
	s = strings.ReplaceAll(s, "<", "#lt;")
	return strings.ReplaceAll(s, ">", "#gt;")
}
