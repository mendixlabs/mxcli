// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// The reason of `workflow operation abort` is a Microflows$StringTemplate: a
// text with {n} placeholders and one parameter expression per placeholder.
// ako/mxcli#3188 (upstream mendixlabs/mxcli#2218): an expression after
// `reason` was stored as the template TEXT, so the workflow aborted with the
// literal reason "trim($Reason)", while check, exec and mx check all passed.

const abortReasonHeader = "create microflow M.SUB_Abort ($Workflow: System.Workflow, $Reason: String)\nreturns Boolean\nbegin\n"

func abortOperationOf(t *testing.T, oc *microflows.MicroflowObjectCollection) *microflows.AbortOperation {
	t.Helper()
	for _, obj := range oc.Objects {
		if aa, ok := obj.(*microflows.ActionActivity); ok {
			if a, ok := aa.Action.(*microflows.WorkflowOperationAction); ok {
				if op, ok := a.Operation.(*microflows.AbortOperation); ok {
					return op
				}
			}
		}
	}
	t.Fatal("no abort WorkflowOperationAction in the built flow")
	return nil
}

func abortReasonFold(t *testing.T, stmt string) (string, *microflows.AbortOperation) {
	t.Helper()
	described, oc := describeFold(t, abortReasonHeader+"  "+stmt+"\n  return true;\nend;")
	return described, abortOperationOf(t, oc)
}

// An expression is the whole reason: the template '{1}' with the expression
// as its one parameter — what log, show message and send email store.
func TestAbortReason_ExpressionBecomesOneParameterTemplate(t *testing.T) {
	described, op := abortReasonFold(t, "workflow operation abort $Workflow reason trim($Reason);")
	if op.Reason != "{1}" || len(op.ReasonParameters) != 1 || op.ReasonParameters[0] != "trim($Reason)" {
		t.Errorf("reason = {Text:%q Parameters:%q}, want {Text:\"{1}\" Parameters:[\"trim($Reason)\"]} — "+
			"the expression's source text was stored as literal reason text", op.Reason, op.ReasonParameters)
	}
	want := "workflow operation abort $Workflow reason '{1}' with ({1} = trim($Reason));"
	if !strings.Contains(described, want) {
		t.Errorf("describe = \n%s\nwant it to contain %s", described, want)
	}
}

// The template form: a string literal with {n} placeholders filled by
// `with (…)`, and describe gives the statement back unchanged.
func TestAbortReason_TemplateRoundTrips(t *testing.T) {
	stmt := "workflow operation abort $Workflow reason 'Aborted by {1}: {2}' with ({1} = '[%CurrentUser%]', {2} = trim($Reason));"
	described, op := abortReasonFold(t, stmt)
	if op.Reason != "Aborted by {1}: {2}" {
		t.Errorf("Reason = %q, want the template text", op.Reason)
	}
	if got := strings.Join(op.ReasonParameters, " | "); got != "'[%CurrentUser%]' | trim($Reason)" {
		t.Errorf("ReasonParameters = %q, want both parameters in placeholder order", got)
	}
	if !strings.Contains(described, stmt) {
		t.Errorf("describe did not give the statement back\n got:\n%s\nwant to contain:\n%s", described, stmt)
	}
	again, _ := describeFold(t, abortReasonHeader+described+"\nend;")
	if again != described {
		t.Errorf("describe is not a fixed point\nfirst:\n%s\n\nsecond:\n%s", described, again)
	}
}

// A plain string literal stays the literal reason text, unquoted.
func TestAbortReason_LiteralStaysText(t *testing.T) {
	described, op := abortReasonFold(t, "workflow operation abort $Workflow reason 'Cancelled by user';")
	if op.Reason != "Cancelled by user" || len(op.ReasonParameters) != 0 {
		t.Errorf("reason = {Text:%q Parameters:%q}, want the literal text and no parameters", op.Reason, op.ReasonParameters)
	}
	if !strings.Contains(described, "workflow operation abort $Workflow reason 'Cancelled by user';") {
		t.Errorf("describe = \n%s", described)
	}
}

func abortReasonRules(t *testing.T, stmt string) map[string]bool {
	t.Helper()
	prog, errs := visitor.Build(abortReasonHeader + "  " + stmt + "\n  return true;\nend;")
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs[0])
	}
	out := map[string]bool{}
	for _, v := range ValidateMicroflow(prog.Statements[0].(*ast.CreateMicroflowStmt)) {
		out[v.RuleID] = true
	}
	return out
}

// check refuses the two reasons Mendix cannot store: an expression that also
// states parameters (MDL-TEMPLATE01), and a template whose placeholders the
// parameters do not fill (MDL-TEMPLATE02, CE0720 in mxbuild).
func TestAbortReason_CheckRefusesUnstorableTemplates(t *testing.T) {
	if r := abortReasonRules(t, "workflow operation abort $Workflow reason trim($Reason) with ({1} = 'x');"); !r[messageTemplateRule] {
		t.Errorf("an expression reason with `with (…)` passed check; want %s, got %v", messageTemplateRule, r)
	}
	if r := abortReasonRules(t, "workflow operation abort $Workflow reason '{1} and {2}' with ({1} = $Reason);"); !r[templateGrammarRule] {
		t.Errorf("an unfilled {2} passed check; want %s, got %v", templateGrammarRule, r)
	}
	if r := abortReasonRules(t, "workflow operation abort $Workflow reason '{1}' with ({1} = $Reason);"); r[messageTemplateRule] || r[templateGrammarRule] {
		t.Errorf("a valid template was refused: %v", r)
	}
}
