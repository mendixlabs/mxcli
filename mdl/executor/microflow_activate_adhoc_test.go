// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// ako/mxcli#3229: `activate adhoc activity` writes Mendix 11.18's
// Microflows$ActivateAdHocSubProcessActivityAction.

func activateTestBuilder() *flowBuilder {
	call := func(name string) workflows.WorkflowActivity {
		c := &workflows.CallMicroflowTask{}
		c.Name = name
		return c
	}
	flow := func(acts ...workflows.WorkflowActivity) *workflows.Flow { return &workflows.Flow{Activities: acts} }
	ah := &workflows.AdHocSubProcessActivity{Flows: []*workflows.Flow{flow(call("requestPhotos")), flow(call("checkPolicy"), call("closeClaim"))}}
	ah.Name = "resolve"
	wf := &workflows.Workflow{Name: "WF", Flow: flow(call("before"), ah)}
	wf.ContainerID = "mod1"
	mb := &mock.MockBackend{
		ListWorkflowsFunc:  func() ([]*workflows.Workflow, error) { return []*workflows.Workflow{wf}, nil },
		ProjectVersionFunc: func() *types.ProjectVersion { return &types.ProjectVersion{MajorVersion: 11, MinorVersion: 18} },
	}
	h := &ContainerHierarchy{moduleIDs: map[model.ID]bool{"mod1": true}, moduleNames: map[model.ID]string{"mod1": "M"}}
	return &flowBuilder{backend: mb, hierarchy: h}
}

func TestActivateAdHocActivity_ParsesAndResolvesTarget(t *testing.T) {
	prog, errs := visitor.Build(`create microflow M.Act ($Workflow: System.Workflow) returns Boolean begin
  $Activated = activate adhoc activity $Workflow target M.WF.requestPhotos on error continue;
  return $Activated;
end;`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	stmt := prog.Statements[0].(*ast.CreateMicroflowStmt).Body[0].(*ast.ActivateAdHocActivityStmt)
	if stmt.OutputVariable != "Activated" || stmt.WorkflowVariable != "Workflow" || stmt.Target != "M.WF.requestPhotos" || stmt.ErrorHandling == nil {
		t.Fatalf("parsed %+v", stmt)
	}

	cases := []struct{ target, wantErr string }{
		{"M.WF.requestPhotos", ""},
		{"M.WF.checkPolicy", ""},
		// Only the first activity of a flow can be activated.
		{"M.WF.closeClaim", "not the first activity"},
		{"M.WF.before", "not the first activity"},
		{"M.Nope.x", "workflow not found"},
		{"M.WF", "Module.Workflow.Activity"},
	}
	for _, c := range cases {
		t.Run(c.target, func(t *testing.T) {
			fb := activateTestBuilder()
			a := &microflows.ActivateAdHocSubProcessActivityAction{}
			fb.setAdHocActivityTarget(a, c.target)
			got := strings.Join(fb.errors, "\n")
			if c.wantErr == "" {
				if got != "" || a.TargetActivity != c.target {
					t.Errorf("target = %q, errors %q", a.TargetActivity, got)
				}
				return
			}
			if !strings.Contains(got, c.wantErr) || a.TargetActivity != "" {
				t.Errorf("want error %q and no target, got %q, target %q", c.wantErr, got, a.TargetActivity)
			}
		})
	}
	// The refusal names what can be activated.
	fb := activateTestBuilder()
	fb.setAdHocActivityTarget(&microflows.ActivateAdHocSubProcessActivityAction{}, "M.WF.closeClaim")
	if !strings.Contains(fb.errors[0], "checkPolicy, requestPhotos") {
		t.Errorf("refusal does not list the candidates: %s", fb.errors[0])
	}
}

// MDL-WF29: no target is CE3157 on 11.18.0; exec refuses it too.
func TestActivateAdHocActivity_RequiresTarget(t *testing.T) {
	prog, errs := visitor.Build(`create microflow M.Act ($Workflow: System.Workflow) begin activate adhoc activity $Workflow; end;`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	var found bool
	for _, v := range ValidateMicroflow(prog.Statements[0].(*ast.CreateMicroflowStmt)) {
		found = found || (v.RuleID == "MDL-WF29" && strings.Contains(v.Message, "CE3157"))
	}
	if !found {
		t.Error("no MDL-WF29 violation for a missing target")
	}
	if !execEnforcedMicroflowRules["MDL-WF29"] {
		t.Error("exec must refuse MDL-WF29 too")
	}
}

func TestActivateAdHocActivity_Describe(t *testing.T) {
	a := &microflows.ActivateAdHocSubProcessActivityAction{OutputVariableName: "Activated", WorkflowVariable: "Workflow", TargetActivity: "M.WF.requestPhotos"}
	if got := formatAction(nil, a, nil, nil); got != "$Activated = activate adhoc activity $Workflow target M.WF.requestPhotos;" {
		t.Errorf("describe = %q", got)
	}
}
