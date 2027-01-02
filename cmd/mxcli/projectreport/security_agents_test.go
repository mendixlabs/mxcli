// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"strings"
	"testing"
)

func agentsFixtureData() AgentsData {
	del := Effect{Kind: EffectDeletes, TargetType: "ENTITY", Target: "Lab.Note"}
	send := Effect{Kind: EffectSends, TargetType: "CONSUMED_MCP_SERVICE", Target: "Lab.Web"}
	return AgentsData{Agents: []AgentEntry{
		{Name: "Lab.A", Kind: KindAgent, Tools: []AgentTool{
			{Name: "Purge", Effects: []Effect{del}},
			{Name: "Web", Effects: []Effect{send}},
			{Name: "KB", Type: toolKnowledgeBase},
		}},
		{Name: "Lab.MCP", Kind: KindMCPServer, Tools: []AgentTool{{Name: "purge", Effects: []Effect{del}}}},
	}}
}

// The counts the agents page leads with and the security page repeats.
func TestSummarizeAgents(t *testing.T) {
	s := SummarizeAgents(agentsFixtureData())
	want := AgentsSummary{Agents: 1, MCPServers: 1, Tools: 3, KnowledgeBases: 1, SaveOrDelete: 2, SendOut: 1}
	if s != want {
		t.Errorf("SummarizeAgents = %+v, want %+v", s, want)
	}
}

// `report security` points to the agents report in one line when the app
// has an agent, and says nothing about agents when it has none.
func TestRenderSecurityAgentsLine(t *testing.T) {
	render := func(d SecurityData) string {
		env, err := NewEnvelope("security", "Lab", "now", "t", d, SecurityMethod, SecurityLimits, nil)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := RenderSecurity(env, nil)
		if err != nil {
			t.Fatal(err)
		}
		var md bytes.Buffer
		_ = RenderMarkdown(&md, doc)
		return md.String()
	}
	s := SummarizeAgents(agentsFixtureData())
	mustContain(t, render(SecurityData{Agents: &s}),
		"AI agents: 1 agent and 1 MCP server with 3 tools; 2 can save or delete data and 1 can send data out. What each tool reaches: `mxcli report agents`.")
	if got := render(SecurityData{}); strings.Contains(got, "AI agents:") {
		t.Error("an app with no agent gets no agents line")
	}
}
