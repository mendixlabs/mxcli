// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

const assertHeader = "create microflow M.ACT_Asserts ($Total: Decimal)\nbegin\n"

// As describe prints them, so the block is also the expected description.
const assertStatements = `assert $Total = 10.5 (FailureMessage: 'Expected 10.5, got {1}' with ({1} = toString($Total)));
assert $Total > 0;`

// Each assert builds an AssertAction with the expression verbatim and the
// failure message as a string template; describe gives the statements back.
// (The fold harness builds under a microflow header; the activity is built
// and described the same in a testflow, which is where MDL-ASSERT01 lets it be.)
func TestAssert_BuildAndDescribeRoundTrip(t *testing.T) {
	src := assertHeader + "  " + strings.ReplaceAll(assertStatements, "\n", "\n  ") + "\nend;"
	described, oc := describeFold(t, src)

	var got []*microflows.AssertAction
	for _, obj := range oc.Objects {
		if aa, ok := obj.(*microflows.ActionActivity); ok {
			if a, ok := aa.Action.(*microflows.AssertAction); ok {
				got = append(got, a)
			}
		}
	}
	if len(got) != 2 {
		t.Fatalf("got %d assert actions, want 2", len(got))
	}
	if a := got[0]; a.Expression != "$Total = 10.5" || a.FailureMessage.Text != "Expected 10.5, got {1}" ||
		len(a.FailureMessage.Parameters) != 1 || a.FailureMessage.Parameters[0] != "toString($Total)" {
		t.Errorf("first assert built %#v", a)
	}
	if got[0].ErrorHandlingType != microflows.ErrorHandlingTypeRollback {
		t.Errorf("ErrorHandlingType = %q, want Rollback", got[0].ErrorHandlingType)
	}
	if a := got[1]; a.Expression != "$Total > 0" || a.FailureMessage.Text != "" {
		t.Errorf("second assert built %#v", a)
	}
	for _, line := range strings.Split(assertStatements, "\n") {
		if !strings.Contains(described, line) {
			t.Errorf("describe lost %q\n got:\n%s", line, described)
		}
	}
	again, _ := describeFold(t, assertHeader+described+"\nend;")
	if again != described {
		t.Errorf("describe is not a fixed point\nfirst:\n%s\n\nsecond:\n%s", described, again)
	}
}

// MDL-ASSERT01. Measured on mxbuild 11.18.0: an assert in a microflow is
// CE0009 "This action is not supported in microflows." check reports it, and
// exec refuses it rather than writing a microflow the build rejects.
func TestAssert_RefusedOutsideTestflow(t *testing.T) {
	for _, src := range []string{
		"create microflow M.MF () begin assert true; end;",
		"create rule M.R () returns Boolean begin assert true; return true; end;",
	} {
		prog, errs := visitor.Build(src)
		if len(errs) > 0 {
			t.Fatalf("parse %s: %v", src, errs)
		}
		if vs := ValidateProgram(prog, ""); !hasErrorRule(vs, assertOutsideTestflowRule) {
			t.Errorf("%s: want %s, got %+v", src, assertOutsideTestflowRule, vs)
		}
	}
	// CONTROL: the same assert in a testflow is clean.
	prog, errs := visitor.Build("create testflow M.TF begin assert true; end;")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if vs := ValidateProgram(prog, ""); hasErrorRule(vs, assertOutsideTestflowRule) {
		t.Errorf("assert in a testflow reported: %+v", vs)
	}
	// exec: the builder refuses it outside a testflow.
	fb := &flowBuilder{varTypes: map[string]string{}, declaredVars: map[string]string{}}
	fb.addAssertAction(&ast.AssertStmt{Expression: &ast.LiteralExpr{Kind: ast.LiteralBoolean, Value: true}})
	if errs := fb.GetErrors(); len(errs) == 0 || !strings.Contains(errs[0], assertOutsideTestflowRule) {
		t.Errorf("builder outside a testflow: errors %v, want %s", errs, assertOutsideTestflowRule)
	}
	fb = &flowBuilder{varTypes: map[string]string{}, declaredVars: map[string]string{}, isTestflow: true}
	fb.addAssertAction(&ast.AssertStmt{Expression: &ast.LiteralExpr{Kind: ast.LiteralBoolean, Value: true}})
	if errs := fb.GetErrors(); len(errs) > 0 {
		t.Errorf("builder in a testflow: %v", errs)
	}
}

// Studio Pro refuses it in a nanoflow too.
func TestAssert_RefusedInNanoflow(t *testing.T) {
	if vs := nanoflowViolations(t, "assert true;"); !hasErrorRule(vs, nanoflowActivityRule) {
		t.Errorf("assert in a nanoflow: want %s, got %+v", nanoflowActivityRule, vs)
	}
}
