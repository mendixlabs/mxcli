// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// ako/mxcli#3229: the ad-hoc sub-process (Mendix 11.18, beta). Every rule
// below was measured with mx check 11.18.0 on a workflow mxcli wrote, one
// workflow per case; the valid one built with 0 errors.

func adHocWf(body string) string {
	return "create workflow M.WF parameter $WorkflowContext: M.Ctx begin " + body + " end workflow;"
}

const adHocValid = `adhoc subprocess resolve caption 'Resolve claim'
    completes when $WorkflowContext/IsResolved
    path 1 { call microflow M.A as a1; }
    path 2 { call microflow M.B as b1; call microflow M.C as c1; };`

func TestAdHocSubProcess_Parses(t *testing.T) {
	stmt := parseWorkflowStmt(t, adHocWf("@annotation 'any order' "+adHocValid))
	ah, ok := stmt.Activities[0].(*ast.WorkflowAdHocSubProcessNode)
	if !ok {
		t.Fatalf("parsed as %T", stmt.Activities[0])
	}
	if ah.Name != "resolve" || ah.Caption != "Resolve claim" || ah.CompletionCondition != "$WorkflowContext/IsResolved" || ah.Annotation != "any order" {
		t.Errorf("parsed %+v", ah)
	}
	if len(ah.Paths) != 2 || len(ah.Paths[1].Activities) != 2 {
		t.Errorf("paths = %+v", ah.Paths)
	}
	built := buildAdHocSubProcess(ah)
	if built.Name != "resolve" || len(built.Flows) != 2 || len(built.Flows[1].Activities) != 2 {
		t.Errorf("built %+v", built)
	}
	// No end marker, unlike a parallel split's path.
	if _, ok := built.Flows[0].Activities[0].(*workflows.CallMicroflowTask); !ok || len(built.Flows[0].Activities) != 1 {
		t.Errorf("flow 1 = %#v", built.Flows[0].Activities)
	}
}

func adHocViolations(t *testing.T, body string) string {
	t.Helper()
	stmt := parseWorkflowStmt(t, adHocWf(body))
	var lines []string
	for _, v := range append(ValidateWorkflow(stmt), ValidateWorkflowJumpTargets(stmt)...) {
		lines = append(lines, v.RuleID+": "+v.Message)
	}
	return strings.Join(lines, "\n")
}

func TestAdHocSubProcess_CheckRules(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"no completion condition", `adhoc subprocess a1 path 1 { call microflow M.A; } path 2 { call microflow M.B; };`, "CE0126"},
		{"end workflow in a flow", `adhoc subprocess a1 completes when true path 1 { call microflow M.A; end workflow; } path 2 { call microflow M.B; };`, "holds `end workflow`"},
		{"nested", `adhoc subprocess a1 completes when true path 1 { call microflow M.A as x; adhoc subprocess a2 completes when true path 1 { call microflow M.B; }; call microflow M.C as y; };`, "cannot be nested"},
		{"boundary event inside", `adhoc subprocess a1 completes when true path 1 { call microflow M.A boundary event interrupting timer addDays([%CurrentDateTime%], 1) { }; call microflow M.B; };`, "boundary event"},
		{"empty flow", `adhoc subprocess a1 completes when true path 1 { call microflow M.A; } path 2 { };`, "CE4318"},
		{"starts with a jump", `adhoc subprocess a1 completes when true path 1 { jump to b1; call microflow M.B as b1; };`, "CE4322"},
		{"ends with a jump", `adhoc subprocess a1 completes when true path 1 { call microflow M.B as b1; jump to b1; };`, "CE4330"},
		{"ends with a decision", `adhoc subprocess a1 completes when true path 1 { call microflow M.A; decision d1 $WorkflowContext/IsResolved outcomes true -> { } false -> { }; };`, "CE4325"},
		{"jump between flows", `adhoc subprocess a1 completes when true path 1 { call microflow M.A as a1x; decision d1 true outcomes true -> { jump to b1; } false -> { }; call microflow M.C; } path 2 { call microflow M.B as b1; };`, "CE4324"},
		{"jump into a flow", `call microflow M.A as before1; decision d0 true outcomes true -> { jump to b2; } false -> { }; adhoc subprocess a1 completes when true path 1 { call microflow M.B as b1; call microflow M.B as b2; };`, "CE6682"},
		{"jump out of a flow", `call microflow M.A as before1; adhoc subprocess a1 completes when true path 1 { call microflow M.B as b1; decision d1 true outcomes true -> { jump to before1; } false -> { }; call microflow M.C; };`, "CE6682"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := adHocViolations(t, c.body); !strings.Contains(got, c.want) {
				t.Errorf("want %q, got:\n%s", c.want, got)
			}
		})
	}
	// CONTROLS: each built with 0 errors on 11.18.0.
	controls := []struct{ name, body string }{
		{"valid", adHocValid},
		{"one path", `adhoc subprocess a1 completes when true path 1 { call microflow M.A; };`},
		{"jump within a flow", `adhoc subprocess a1 completes when true path 1 { call microflow M.A as a1x; decision d1 true outcomes true -> { jump to a1x; } false -> { }; call microflow M.C; } path 2 { call microflow M.B; };`},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := adHocViolations(t, c.body); got != "" {
				t.Errorf("must pass, got:\n%s", got)
			}
		})
	}
}

// A call to a Boolean microflow gets true/false outcomes when exec binds it,
// which the statement does not write: exec refuses the flow that ends with it.
func TestAdHocSubProcess_RefusesBoundBranchingEnd(t *testing.T) {
	call := &workflows.CallMicroflowTask{Outcomes: []workflows.ConditionOutcome{&workflows.BooleanConditionOutcome{Value: true}, &workflows.BooleanConditionOutcome{Value: false}}}
	call.Name = "check"
	ah := &workflows.AdHocSubProcessActivity{Flows: []*workflows.Flow{{Activities: []workflows.WorkflowActivity{call}}}}
	ah.Name = "a1"
	err := adHocFlowEndsBranchingError([]workflows.WorkflowActivity{ah})
	if err == nil || !strings.Contains(err.Error(), "CE4325") {
		t.Fatalf("want CE4325 refusal, got %v", err)
	}
	// CONTROL: a call with no outcomes ends a flow fine.
	call.Outcomes = nil
	if err := adHocFlowEndsBranchingError([]workflows.WorkflowActivity{ah}); err != nil {
		t.Errorf("must pass, got %v", err)
	}
}

// Describe output re-parses into the same ad-hoc sub-process.
func TestAdHocSubProcess_DescribeRoundTrip(t *testing.T) {
	stmt := parseWorkflowStmt(t, adHocWf(adHocValid))
	built := buildAdHocSubProcess(stmt.Activities[0].(*ast.WorkflowAdHocSubProcessNode))
	lines := formatAdHocSubProcess(nil, built, "  ")
	out := strings.Join(lines, "\n")
	again := parseWorkflowStmt(t, adHocWf(out+";"))
	ah := again.Activities[0].(*ast.WorkflowAdHocSubProcessNode)
	if ah.Name != "resolve" || ah.Caption != "Resolve claim" || ah.CompletionCondition != "$WorkflowContext/IsResolved" || len(ah.Paths) != 2 {
		t.Errorf("round trip lost something:\n%s\n%+v", out, ah)
	}
	// A default caption is a trailing comment, after the condition.
	built.Caption, built.Name = "Ad-hoc sub-process", "a1"
	first := formatAdHocSubProcess(nil, built, "")[0]
	if first != "adhoc subprocess a1 completes when $WorkflowContext/IsResolved -- Ad-hoc sub-process" {
		t.Errorf("first line = %q", first)
	}
}

// Studio Pro 11.18.0 stored a completion condition with a trailing newline. A
// rewrite from describe output carries it back, so nothing changes; a real
// change is not carried.
func TestAdHocSubProcess_CarriesStoredCompletionCondition(t *testing.T) {
	mk := func(cond string) *workflows.AdHocSubProcessActivity {
		a := &workflows.AdHocSubProcessActivity{CompletionCondition: cond}
		a.Name = "resolve"
		return a
	}
	stored, declared := mk("$WorkflowContext/IsResolved\n"), mk("$WorkflowContext/IsResolved")
	carryWorkflowActivityNames([]workflows.WorkflowActivity{declared}, []workflows.WorkflowActivity{stored})
	if declared.CompletionCondition != stored.CompletionCondition {
		t.Errorf("condition = %q, want the stored %q", declared.CompletionCondition, stored.CompletionCondition)
	}
	changed := mk("$WorkflowContext/IsClosed")
	carryWorkflowActivityNames([]workflows.WorkflowActivity{changed}, []workflows.WorkflowActivity{stored})
	if changed.CompletionCondition != "$WorkflowContext/IsClosed" {
		t.Errorf("a changed condition was overwritten: %q", changed.CompletionCondition)
	}
}
