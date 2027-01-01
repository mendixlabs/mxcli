// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// A workflow activity a microflow notifies or activates, removed or changed by
// the script. Every `want` below was measured on mx check 11.18.0, one project
// per case; each passed `check -p` and was written by exec.

const wfTargetsStored = `create or modify workflow M.WF parameter $WorkflowContext: M.Ctx begin
  wait for notification waitPay caption 'Payment';
  notification pingMe caption 'Ping';
  user task ask 'Ask' page M.P
    outcomes 'Yes' { wait for notification waitYes; } 'No' { }
    boundary event non interrupting notification escNow 'Escalate' { call microflow M.A as escCall; }
    boundary event interrupting notification escLate 'Late' { call microflow M.A as lateCall; };
  parallel split par
    path 1 { wait for notification waitPath; }
    path 2 { call microflow M.A as other; };
  decision dec true outcomes true -> { wait for notification waitTrue; } false -> { };
  adhoc subprocess resolve completes when true
    path 1 { call microflow M.A as a1; call microflow M.B as a2; }
    path 2 { wait for notification dual; };
  %s
end workflow;`

const wfTargetsEsp = `event subprocess ESP 'Cancel' on interrupting notification espStart 'Cancel received' { call microflow M.A as cancelCall; };`

// storedTargets is wfTargetsStored as a statement, with edit applied.
func storedTargets(edit ...string) string {
	s := strings.Replace(wfTargetsStored, "%s", wfTargetsEsp, 1)
	return strings.NewReplacer(edit...).Replace(s)
}

func wfTargetsCtx(t *testing.T) *ExecContext {
	t.Helper()
	ctx := droppedRefsCtx(t)
	for _, e := range [][5]string{ // sourceType, sourceName, targetType, targetName, refKind
		{"MICROFLOW", "M.NWait", "WORKFLOW_ACTIVITY", "M.WF.waitPay", catalog.RefKindNotify},
		{"MICROFLOW", "M.NPing", "WORKFLOW_ACTIVITY", "M.WF.pingMe", catalog.RefKindNotify},
		{"MICROFLOW", "M.NYes", "WORKFLOW_ACTIVITY", "M.WF.waitYes", catalog.RefKindNotify},
		{"MICROFLOW", "M.NEsc", "WORKFLOW_ACTIVITY", "M.WF.escNow", catalog.RefKindNotify},
		{"MICROFLOW", "M.NLate", "WORKFLOW_ACTIVITY", "M.WF.escLate", catalog.RefKindNotify},
		{"MICROFLOW", "M.NPath", "WORKFLOW_ACTIVITY", "M.WF.waitPath", catalog.RefKindNotify},
		{"MICROFLOW", "M.NTrue", "WORKFLOW_ACTIVITY", "M.WF.waitTrue", catalog.RefKindNotify},
		{"MICROFLOW", "M.NEsp", "WORKFLOW_ACTIVITY", "M.WF.espStart", catalog.RefKindNotify},
		{"MICROFLOW", "M.NBoth", "WORKFLOW_ACTIVITY", "M.WF.dual", catalog.RefKindNotify},
		{"MICROFLOW", "M.ABoth", "WORKFLOW_ACTIVITY", "M.WF.dual", catalog.RefKindActivate},
		{"MICROFLOW", "M.AFirst", "WORKFLOW_ACTIVITY", "M.WF.a1", catalog.RefKindActivate},
		{"MICROFLOW", "M.NGone", "WORKFLOW_ACTIVITY", "M.WF.goneBefore", catalog.RefKindNotify},
		{"MICROFLOW", "M.Starts", "WORKFLOW", "M.WF", catalog.RefKindCall},
		{"WORKFLOW", "M.Parent", "WORKFLOW", "M.WF", catalog.RefKindCall},
	} {
		if _, err := ctx.Catalog.CatalogDB().Exec(
			`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ProjectId, SnapshotId)
			 VALUES (?, '', ?, ?, '', ?, ?, 'p', 's')`, e[0], e[1], e[2], e[3], e[4]); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	mod := mkModule("M")
	stmt := mustBuild(t, "mdl 1;\n"+storedTargets()).Statements[0].(*ast.CreateWorkflowStmt)
	flow, esps, err := buildWorkflowFlows(&ExecContext{Output: &bytes.Buffer{}, Backend: &mock.MockBackend{}}, stmt, nil)
	if err != nil {
		t.Fatalf("build the stored workflow: %v", err)
	}
	wf := mkWorkflow(mod.ID, "WF")
	wf.Flow, wf.EventSubProcesses = flow, esps
	ctx.Backend = &mock.MockBackend{
		IsConnectedFunc:   func() bool { return true },
		ListModulesFunc:   func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListWorkflowsFunc: func() ([]*workflows.Workflow, error) { return []*workflows.Workflow{wf}, nil },
	}
	return ctx
}

func violationLines(vs []linter.Violation) string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Message)
	}
	return strings.Join(out, "\n")
}

func TestCheckWorkflowActivityTargets(t *testing.T) {
	cases := []struct {
		name, script string
		want         []string // one per violation: "<user> <target> <code>"
	}{
		{"drop a wait", `alter workflow M.WF { drop waitPay };`, []string{"M.NWait M.WF.waitPay CE1613"}},
		{"drop a wait by its caption", `alter workflow M.WF { drop 'Payment' };`, []string{"M.NWait M.WF.waitPay CE1613"}},
		{"drop a notification", `alter workflow M.WF { drop pingMe };`, []string{"M.NPing M.WF.pingMe CE1613"}},
		{"drop a task: its events and what its outcomes hold go too", `alter workflow M.WF { drop ask };`,
			[]string{"M.NYes M.WF.waitYes CE1613", "M.NEsc M.WF.escNow CE1613", "M.NLate M.WF.escLate CE1613"}},
		{"drop a boundary event by place", `alter workflow M.WF { drop ask boundary event 2 };`, []string{"M.NLate M.WF.escLate CE1613"}},
		{"drop an outcome", `alter workflow M.WF { drop ask outcome 'Yes' };`, []string{"M.NYes M.WF.waitYes CE1613"}},
		{"drop a path", `alter workflow M.WF { drop par path 1 };`, []string{"M.NPath M.WF.waitPath CE1613"}},
		{"drop a branch", `alter workflow M.WF { drop dec outcome true };`, []string{"M.NTrue M.WF.waitTrue CE1613"}},
		{"replace under another name", `alter workflow M.WF { replace waitPay with { wait for notification waitPay2; } };`,
			[]string{"M.NWait M.WF.waitPay CE1613"}},
		{"replace by another kind a notify reaches", `alter workflow M.WF { replace waitPay with { notification waitPay; } };`,
			[]string{"M.NWait M.WF.waitPay CE1613"}},
		{"replace by a kind no notify reaches", `alter workflow M.WF { replace waitPay with { call microflow M.A as waitPay; } };`,
			[]string{"M.NWait M.WF.waitPay CE1613"}},
		{"replace the ad-hoc sub-process by a plain activity of the target's name",
			`alter workflow M.WF { replace resolve with { call microflow M.A as a1; } };`,
			[]string{"M.AFirst M.WF.a1 CE9109", "M.NBoth M.WF.dual CE1613", "M.ABoth M.WF.dual CE1613"}},
		{"a rewrite leaves the event sub-process out", strings.Replace(wfTargetsStored, "%s", "", 1), []string{"M.NEsp M.WF.espStart CE1613"}},
		{"a rewrite makes the start non interrupting", storedTargets("ESP 'Cancel' on interrupting", "ESP 'Cancel' on non interrupting"), []string{"M.NEsp M.WF.espStart CE1613"}},
		{"a rewrite puts an activity before the first of a path",
			storedTargets("path 2 { wait for notification dual; }", "path 2 { call microflow M.A as z1; wait for notification dual; }"),
			[]string{"M.ABoth M.WF.dual CE3742"}},
		{"a rewrite after the drop still lacks the target",
			"drop workflow M.WF;\n" + storedTargets("wait for notification waitPay caption 'Payment';", ""),
			[]string{"M.NWait M.WF.waitPay CE1613"}},
		{"an alter of what the script itself wrote", storedTargets() + "\nalter workflow M.WF { drop pingMe };", []string{"M.NPing M.WF.pingMe CE1613"}},

		// CONTROLS: mx check reports 0 errors on each.
		{"a rewrite that restates everything (describe, then exec)", storedTargets(), nil},
		{"drop what nothing targets", `alter workflow M.WF { drop par path 2 };`, nil},
		{"replace by the same name and kind", `alter workflow M.WF { replace waitPay with { wait for notification waitPay caption 'Again'; } };`, nil},
		{"dropped, then put back by a later statement",
			"alter workflow M.WF { drop waitPay };\nalter workflow M.WF { insert before pingMe { wait for notification waitPay; } };", nil},
		{"the microflow is rewritten in the script",
			"create or modify microflow M.NWait ($W: System.Workflow) begin end;\nalter workflow M.WF { drop waitPay };", nil},
		{"the microflow is dropped in the script", "drop microflow M.NWait;\nalter workflow M.WF { drop waitPay };", nil},
		{"dropped and created again in full", "drop workflow M.WF;\n" + storedTargets(), nil},
		{"an activity the check cannot find (exec refuses it)", `alter workflow M.WF { drop nope; drop waitPay };`, nil},
		{"a workflow that is not in the project", `alter workflow M.Other { drop waitPay };`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := CheckDroppedMemberReferences(wfTargetsCtx(t), mustBuild(t, "mdl 1;\n"+c.script))
			if len(got) != len(c.want) {
				t.Fatalf("want %d violation(s), got %d:\n%s", len(c.want), len(got), violationLines(got))
			}
			for _, w := range c.want {
				f := strings.Fields(w)
				found := false
				for _, v := range got {
					if v.RuleID == droppedMemberRefRule && strings.Contains(v.Message, "microflow "+f[0]) &&
						strings.Contains(v.Message, f[1]+"`") && strings.Contains(v.Message, f[2]) {
						found = true
					}
				}
				if !found {
					t.Errorf("no violation says %q:\n%s", w, violationLines(got))
				}
			}
			if strings.Contains(violationLines(got), "M.NGone") {
				t.Errorf("a target that was already gone is not the script's doing:\n%s", violationLines(got))
			}
		})
	}
}

// Dropping the workflow breaks whoever starts it and whoever targets one of
// its activities (CE1613 at each, mx check 11.18.0).
func TestCheckDroppedWorkflowReferences(t *testing.T) {
	got := CheckDroppedMemberReferences(wfTargetsCtx(t), mustBuild(t, "mdl 1;\ndrop workflow M.WF;"))
	if len(got) != 1 {
		t.Fatalf("want one violation, got %d:\n%s", len(got), violationLines(got))
	}
	for _, w := range []string{"drop workflow M.WF", "microflow M.ABoth", "CE1613"} {
		if !strings.Contains(got[0].Message, w) {
			t.Errorf("message lacks %q: %s", w, got[0].Message)
		}
	}
	if !strings.Contains(got[0].Suggestion, "`show references to M.WF.<activity>`") {
		t.Errorf("the tip does not say how to list an activity's users: %s", got[0].Suggestion)
	}
	// CONTROL: the caller workflow is altered by the script, the rest dropped.
	quiet := "drop microflow M.NWait;\ndrop microflow M.NPing;\ndrop microflow M.NYes;\ndrop microflow M.NEsc;\ndrop microflow M.NLate;\n" +
		"drop microflow M.NPath;\ndrop microflow M.NTrue;\ndrop microflow M.NEsp;\ndrop microflow M.NBoth;\ndrop microflow M.ABoth;\n" +
		"drop microflow M.AFirst;\ndrop microflow M.NGone;\ndrop microflow M.Starts;\n"
	got = CheckDroppedMemberReferences(wfTargetsCtx(t), mustBuild(t, "mdl 1;\n"+quiet+"drop workflow M.WF;"))
	if len(got) != 1 || !strings.Contains(got[0].Message, "leaves workflow M.Parent still using it") {
		t.Errorf("want only workflow M.Parent named, got:\n%s", violationLines(got))
	}
	got = CheckDroppedMemberReferences(wfTargetsCtx(t), mustBuild(t, "mdl 1;\n"+quiet+"drop workflow M.Parent;\ndrop workflow M.WF;"))
	if len(got) != 0 {
		t.Errorf("every user is dropped too: want none, got:\n%s", violationLines(got))
	}
}
