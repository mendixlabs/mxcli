// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2703: the workflow jump-to actions are built from MDL and
// described back as the same statements, `on error` clauses included, so a
// describe -> create round trip of WorkflowCommons' ACT_Workflow_JumpTo /
// ACT_WorkflowJumpToDetails_Apply is a fixed point. Before, they described as
// `-- Unsupported action: Microflows$...`.
const jumpToOptionMDL = `create microflow M.JumpTo ($Workflow: System.Workflow)
begin
  $WorkflowJumpToDetails = generate jump to options $Workflow on error without rollback begin
    return;
  end error;
  $Applied = apply jump to option $WorkflowJumpToDetails on error rollback;
  generate jump to options $Workflow;
  apply jump to option $WorkflowJumpToDetails;
end;`

func TestJumpToOptionActions_BuildAndDescribe(t *testing.T) {
	out, oc := describeBuilt(t, jumpToOptionMDL)
	var gen, apply int
	for _, obj := range oc.Objects {
		aa, ok := obj.(*microflows.ActionActivity)
		if !ok {
			continue
		}
		switch a := aa.Action.(type) {
		case *microflows.GenerateJumpToOptionsAction:
			gen++
			if a.WorkflowVariable != "Workflow" {
				t.Errorf("generate: WorkflowVariable = %q, want Workflow", a.WorkflowVariable)
			}
		case *microflows.ApplyJumpToOptionAction:
			apply++
			if a.WorkflowJumpToDetailsVariable != "WorkflowJumpToDetails" {
				t.Errorf("apply: WorkflowJumpToDetailsVariable = %q, want WorkflowJumpToDetails", a.WorkflowJumpToDetailsVariable)
			}
		}
	}
	if gen != 2 || apply != 2 {
		t.Fatalf("built %d generate and %d apply actions, want 2 and 2:\n%s", gen, apply, out)
	}
	for _, want := range []string{
		"$WorkflowJumpToDetails = generate jump to options $Workflow on error without rollback begin",
		// rollback is the default, which describe leaves implicit
		"$Applied = apply jump to option $WorkflowJumpToDetails;",
		"\ngenerate jump to options $Workflow;",
		"\napply jump to option $WorkflowJumpToDetails;",
	} {
		if !strings.Contains("\n"+out, want) {
			t.Errorf("describe lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Unsupported") {
		t.Errorf("describe still reports an unsupported action:\n%s", out)
	}
	header := jumpToOptionMDL[:strings.Index(jumpToOptionMDL, "\nbegin")]
	again, _ := describeBuilt(t, header+"\nbegin\n"+out+"\nend;")
	if again != out {
		t.Errorf("describe -> create is not a fixed point:\nfirst:\n%s\nsecond:\n%s", out, again)
	}
}

// Measured on mxbuild 11.17.0, one microflow per error-handling mode, both
// actions in each: `on error continue` is CE6035 "Error handling type is not
// supported" on both activities, and MDL076 refuses it at check. No clause,
// `rollback` and a custom handler with or without rollback build clean.
func TestJumpToOptionActions_ContinueIsRefused(t *testing.T) {
	for _, body := range []string{
		"$D = generate jump to options $Workflow on error continue;",
		"$A = apply jump to option $D on error continue;",
	} {
		if out := checkMicroflowBodyForTest(t, body); !strings.Contains(out, "MDL076") {
			t.Errorf("%s: want MDL076, got:\n%s", body, out)
		}
	}
	// CONTROLS, each clean on mxbuild 11.17.0.
	for _, body := range []string{
		"$D = generate jump to options $Workflow;",
		"$D = generate jump to options $Workflow on error rollback;",
		"$D = generate jump to options $Workflow on error without rollback begin\n  log error node 'M' 'x';\n  return;\nend error;",
		"$A = apply jump to option $D;",
		"$A = apply jump to option $D on error begin\n  log error node 'M' 'x';\n  return;\nend error;",
	} {
		if out := checkMicroflowBodyForTest(t, body); strings.Contains(out, "MDL076") {
			t.Errorf("%s: reported a statement mxbuild accepts:\n%s", body, out)
		}
	}
}
