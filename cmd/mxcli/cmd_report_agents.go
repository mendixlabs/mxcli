// SPDX-License-Identifier: Apache-2.0

package main

import (
	"regexp"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
	"github.com/mendixlabs/mxcli/mdl/executor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/agenteditor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
	"github.com/spf13/cobra"
)

// In reportAllKinds, but `report all` leaves it out when nothing is found
// (projectreport.AgentsFound): most apps have no agents.
var reportAgentsCmd = newReportKindCmd(reportKindSpec{
	name:  "agents",
	short: "AI agents and MCP servers: their tools and what each tool can reach",
	long: `For every AI agent the app defines or publishes: which tools it has, what
each tool can reach through the whole call chain (reads, saves and deletes,
data sent out, code that cannot be read), and the facts that bear on
protection: approval, entity access, mentions of the current user and row-level
access rules.

The report states facts only. It gives no score and no verdict, and it does
not see agents stored in the database.`,
	example: `  mxcli report agents -p app.mpr -o agents.html
  mxcli report agents -p app.mpr --format json -o agents.json
  mxcli report agents --from agents.json -o agents.md`,
	flags: scopeFlags,
	collect: func(cmd *cobra.Command, projectPath string) (*projectreport.Envelope, error) {
		exec, cleanup, err := openReportCatalog(projectPath, "full", "source")
		if err != nil {
			return nil, err
		}
		defer cleanup()
		in, err := readAgentModel(exec)
		if err != nil {
			return nil, err
		}
		in.Scope = scopeOptions(cmd)
		data, err := projectreport.CollectAgents(exec.Catalog(), in)
		if err != nil {
			return nil, err
		}
		return projectreport.NewEnvelope("agents", reportProjectName(projectPath), reportNow(), version, data,
			projectreport.AgentsMethod, projectreport.AgentsLimits, nil)
	},
	render: projectreport.RenderAgents,
})

func init() {
	reportCmd.AddCommand(reportAgentsCmd)
}

// agentsSummary is the agents report's headline for the security page, nil
// when the app has no agent or published MCP server.
func agentsSummary(exec *executor.Executor, scope projectreport.ScopeOptions) (*projectreport.AgentsSummary, error) {
	in, err := readAgentModel(exec)
	if err != nil {
		return nil, err
	}
	in.Scope = scope
	data, err := projectreport.CollectAgents(exec.Catalog(), in)
	if err != nil {
		return nil, err
	}
	if len(data.Agents) == 0 {
		return nil, nil
	}
	sum := projectreport.SummarizeAgents(*data)
	return &sum, nil
}

// readAgentModel reads what the catalog does not hold: the tools microflows
// register, the tool names of published MCP services and which documents are
// excluded. The collector keeps the app modules' ones.
func readAgentModel(exec *executor.Executor) (projectreport.AgentsInput, error) {
	var in projectreport.AgentsInput
	mfs, err := exec.Backend().ListMicroflows()
	if err != nil {
		return in, err
	}
	svcs, err := exec.Backend().ListAgentEditorPublishedMCPServices()
	if err != nil {
		return in, err
	}
	agents, err := exec.Backend().ListAgentEditorAgents()
	if err != nil {
		return in, err
	}
	h, err := executor.NewContainerHierarchyFromBackend(exec.Backend())
	if err != nil {
		return in, err
	}
	names := make([]string, len(mfs))
	for i, mf := range mfs {
		names[i] = h.GetQualifiedName(mf.ContainerID, mf.Name)
	}
	servers := publishedServers(svcs, func(s *agenteditor.PublishedMCPService) string {
		return h.GetQualifiedName(s.ContainerID, s.Name)
	})
	in.CodeTools, in.Servers = codeToolsOf(mfs, names), servers
	in.ExcludedDocs = excludedDocs(agents, svcs, h.GetQualifiedName)
	return in, nil
}

func excludedDocs(agents []*agenteditor.Agent, svcs []*agenteditor.PublishedMCPService, qn func(model.ID, string) string) []string {
	var out []string
	for _, a := range agents {
		if a.Excluded {
			out = append(out, qn(a.ContainerID, a.Name))
		}
	}
	for _, s := range svcs {
		if s.Excluded {
			out = append(out, qn(s.ContainerID, s.Name))
		}
	}
	return out
}

// codeToolsOf returns every microflow's registrations; names holds the
// qualified name of each. Excluded ones are marked, so they can be counted.
func codeToolsOf(mfs []*microflows.Microflow, names []string) []projectreport.CodeTool {
	known := map[string]bool{}
	for _, n := range names {
		known[n] = true
	}
	var out []projectreport.CodeTool
	for i, mf := range mfs {
		for _, t := range codeToolsIn(names[i], mf, known) {
			t.Excluded = mf.Excluded
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].RegisteredBy < out[j].RegisteredBy })
	return out
}

func publishedServers(svcs []*agenteditor.PublishedMCPService, name func(*agenteditor.PublishedMCPService) string) []projectreport.PublishedServer {
	var out []projectreport.PublishedServer
	for _, s := range svcs {
		p := projectreport.PublishedServer{Name: name(s)}
		for _, t := range s.Tools {
			x := projectreport.ServerTool{Name: t.Name}
			if t.SourceMicroflow != nil {
				x.Microflow = t.SourceMicroflow.QualifiedName
			}
			p.Tools = append(p.Tools, x)
		}
		out = append(out, p)
	}
	return out
}

var (
	wholeString = regexp.MustCompile(`^'((?:[^']|'')*)'$`)
	enumLiteral = regexp.MustCompile(`^\w+\.\w+\.(\w+)$`)
)

// codeToolsIn returns the tools one microflow registers, loops included.
func codeToolsIn(qn string, mf *microflows.Microflow, known map[string]bool) []projectreport.CodeTool {
	var out []projectreport.CodeTool
	var walk func(oc *microflows.MicroflowObjectCollection)
	walk = func(oc *microflows.MicroflowObjectCollection) {
		if oc == nil {
			return
		}
		for _, obj := range oc.Objects {
			switch o := obj.(type) {
			case *microflows.LoopedActivity:
				walk(o.ObjectCollection)
			case *microflows.ActionActivity:
				a, ok := o.Action.(*microflows.JavaActionCallAction)
				if ok && (a.JavaAction == "GenAICommons.Request_AddFunction" || a.JavaAction == "MCPServer.AddTool") {
					out = append(out, codeTool(qn, a, known))
				}
			}
		}
	}
	walk(mf.ObjectCollection)
	return out
}

func codeTool(qn string, a *microflows.JavaActionCallAction, known map[string]bool) projectreport.CodeTool {
	t := projectreport.CodeTool{RegisteredBy: qn, Action: a.JavaAction}
	for _, m := range a.ParameterMappings {
		if m == nil {
			continue
		}
		var expr string
		switch v := m.Value.(type) {
		case *microflows.MicroflowParameterValue:
			if v.Microflow != "" {
				t.Microflow = v.Microflow
			}
			continue
		case *microflows.BasicCodeActionParameterValue:
			expr = strings.TrimSpace(v.Argument)
		case *microflows.ExpressionBasedCodeActionParameterValue:
			expr = strings.TrimSpace(v.Expression)
		case *microflows.StringTemplateParameterValue:
			if v.TypedTemplate != nil && len(v.TypedTemplate.Arguments) == 0 {
				expr = "'" + strings.ReplaceAll(v.TypedTemplate.Text, "'", "''") + "'"
			}
		}
		literal := ""
		if s := wholeString.FindStringSubmatch(expr); s != nil {
			literal = strings.ReplaceAll(s[1], "''", "'")
		}
		switch param := m.Parameter[strings.LastIndexByte(m.Parameter, '.')+1:]; param {
		case "ToolName", "Name":
			t.Name = literal
		case "UserAccessApproval":
			switch e := enumLiteral.FindStringSubmatch(expr); {
			case e != nil:
				t.Approval = e[1]
			case expr != "" && expr != "empty":
				t.Approval = projectreport.ApprovalRunTime
			}
		case "ToolDescription", "Description":
		default:
			if known[literal] && t.Microflow == "" {
				t.Microflow = literal
			}
		}
	}
	return t
}
