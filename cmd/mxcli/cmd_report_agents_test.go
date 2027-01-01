// SPDX-License-Identifier: Apache-2.0

package main

import (
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/agenteditor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

func TestCodeToolsIn(t *testing.T) {
	basic := func(param, arg string) *microflows.JavaActionParameterMapping {
		return &microflows.JavaActionParameterMapping{Parameter: param,
			Value: &microflows.BasicCodeActionParameterValue{Argument: arg}}
	}
	call := func(action string, ms ...*microflows.JavaActionParameterMapping) *microflows.ActionActivity {
		return &microflows.ActionActivity{Action: &microflows.JavaActionCallAction{JavaAction: action, ParameterMappings: ms}}
	}
	const add = "GenAICommons.Request_AddFunction"
	first := call(add,
		basic(add+".ToolName", "'find-order'"),
		basic(add+".ToolDescription", "'Finds it'"),
		&microflows.JavaActionParameterMapping{Parameter: add + ".FunctionMicroflow",
			Value: &microflows.MicroflowParameterValue{Microflow: "Shop.Find"}},
		basic(add+".UserAccessApproval", "GenAICommons.ENUM_UserAccessApproval.UserConfirmationRequired"))
	// Inside a loop: the microflow as a literal, no approval, a name that is
	// not a literal.
	inLoop := call("MCPServer.AddTool",
		basic("MCPServer.AddTool.Name", "$Prefix + 'x'"),
		basic("MCPServer.AddTool.Microflow", "'Shop.Find'"))
	runTime := call(add,
		// A tool name is never read as the microflow.
		basic(add+".ToolName", "'Shop.Find'"),
		basic(add+".FunctionMicroflow", "$Chosen"),
		basic(add+".UserAccessApproval", "$Approval"))
	unset := call(add, basic(add+".ToolName", "'it''s'"), basic(add+".UserAccessApproval", "empty"))
	mf := &microflows.Microflow{ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{
		first,
		&microflows.LoopedActivity{ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{inLoop}}},
		runTime, unset,
		call("Shop.Other", basic("Shop.Other.Name", "'no'")),
	}}}

	got := codeToolsIn("Shop.Build", mf, map[string]bool{"Shop.Find": true})
	want := []projectreport.CodeTool{
		{RegisteredBy: "Shop.Build", Action: add, Name: "find-order", Microflow: "Shop.Find", Approval: "UserConfirmationRequired"},
		{RegisteredBy: "Shop.Build", Action: "MCPServer.AddTool", Microflow: "Shop.Find"},
		{RegisteredBy: "Shop.Build", Action: add, Name: "Shop.Find", Approval: projectreport.ApprovalRunTime},
		{RegisteredBy: "Shop.Build", Action: add, Name: "it's"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// An excluded microflow's tools are read too, marked, so the report can say
// what it leaves out.
func TestCodeToolsExcluded(t *testing.T) {
	mf := &microflows.Microflow{Excluded: true, ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{
		&microflows.ActionActivity{Action: &microflows.JavaActionCallAction{JavaAction: "GenAICommons.Request_AddFunction"}},
	}}}
	got := codeToolsOf([]*microflows.Microflow{mf}, []string{"Shop.Old"})
	if len(got) != 1 || !got[0].Excluded || got[0].RegisteredBy != "Shop.Old" {
		t.Errorf("got %+v", got)
	}
}

func TestCodeToolsReportPublishedServers(t *testing.T) {
	svc := &agenteditor.PublishedMCPService{Name: "Server", Tools: []agenteditor.PublishedMCPTool{
		{Name: "find_all", SourceMicroflow: &agenteditor.DocRef{QualifiedName: "Shop.Find"}},
		{Name: "empty"},
	}}
	got := publishedServers([]*agenteditor.PublishedMCPService{svc}, func(*agenteditor.PublishedMCPService) string { return "Shop.Server" })
	want := []projectreport.PublishedServer{{Name: "Shop.Server",
		Tools: []projectreport.ServerTool{{Name: "find_all", Microflow: "Shop.Find"}, {Name: "empty"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestCodeToolsReportExcludedDocs(t *testing.T) {
	got := excludedDocs(
		[]*agenteditor.Agent{{Name: "Old", Excluded: true}, {Name: "New"}},
		[]*agenteditor.PublishedMCPService{{Name: "Server", Excluded: true}, {Name: "Open"}},
		func(_ model.ID, name string) string { return "Shop." + name })
	if want := []string{"Shop.Old", "Shop.Server"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}
