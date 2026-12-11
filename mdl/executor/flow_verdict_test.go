// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/langver"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// check reports the flow refusal under the rule ID exec's warning carries, so
// a reader of either finds the same language change (ako/mxcli#876).
func TestFlowRebuildRuleIsTheLanguageChange(t *testing.T) {
	if FlowRebuildRule != flowRebuildRefused.Code {
		t.Fatalf("FlowRebuildRule = %q, flowRebuildRefused.Code = %q", FlowRebuildRule, flowRebuildRefused.Code)
	}
}

// The refusal check reports and the one exec returns are one function's text.
func TestFlowRefusalNamesTheFlowAndTheReason(t *testing.T) {
	d := &flowDecl{name: ast.QualifiedName{Module: "M", Name: "F"}}
	why := cannotSplice("the Loop at (1, 2) changes inside its body")
	msg := flowRefusal(d, why).Error()
	for _, want := range []string{"create or modify microflow M.F", "changes inside its body", "Nothing was written"} {
		if !strings.Contains(msg, want) {
			t.Errorf("want %q in %q", want, msg)
		}
	}
	// alter runs the same splice, so it is not offered for a change outside a
	// loop body; nor is drop + create, which keeps less than the rebuild
	// (ako/mxcli#1399). The deliberate rebuild is named with what it resets.
	if strings.Contains(msg, "Change activities with") || strings.Contains(msg, "drop the microflow") ||
		strings.Contains(msg, "in Studio Pro") {
		t.Errorf("the refusal names a route a headless author cannot take: %q", msg)
	}
	for _, want := range []string{"cannot make this change either", "without the `mdl 1;` header (mdl 0)",
		"get new element IDs", "module-role grants and documentation are kept", "mxcli layout flows M.F"} {
		if !strings.Contains(msg, want) {
			t.Errorf("want %q in %q", want, msg)
		}
	}
	// A read of an undeclared variable is the script's error: no rebuild is
	// offered for it.
	fault := &notSpliceable{reason: "the fragment uses $X, which is not declared on the path", scriptFault: true}
	if m := flowRefusal(d, fault).Error(); strings.Contains(m, "mdl 0") || !strings.Contains(m, "$X") {
		t.Errorf("a script fault must be refused on its own account: %q", m)
	}

	// Inside a loop alter splices what create or modify does: the refusal
	// names the alter that replaces the loop's body (ako/mxcli#1693), a
	// while addressed by its handle like any loop.
	inLoop := &notSpliceable{reason: "the While at (1, 2) changes inside its body", loopHandle: "while $N < 3"}
	msg = flowRefusal(d, inLoop).Error()
	want := "`alter microflow M.F { replace body of while $N < 3 with begin … end; };`"
	if !strings.Contains(msg, want) || strings.Contains(msg, "Change activities with") ||
		strings.Contains(msg, "replace while") {
		t.Errorf("want %q and no generic alter advice in %q", want, msg)
	}
	w := flowRebuildWarning(&ExecContext{LanguageVersion: langver.V0}, d, why)
	if !strings.Contains(w, "microflow M.F is rebuilt as a whole") {
		t.Errorf("rebuild warning: %q", w)
	}
}

// ako/mxcli#1681: "The refusal names `create or modify` even for `create or
// replace`". The two splice alike, so the refusal must name the statement the
// author wrote, not the one it is treated as.
func TestFlowRefusalNamesTheStatementAsWritten(t *testing.T) {
	why := cannotSplice("the Loop at (1, 2) changes inside its body")
	for _, tc := range []struct{ src, want string }{
		{"create or replace microflow M.F () begin end;", "create or replace microflow M.F:"},
		{"create or modify microflow M.F () begin end;", "create or modify microflow M.F:"},
		{"create or replace nanoflow M.N () begin end;", "create or replace nanoflow M.N:"},
	} {
		prog, errs := visitor.Build(tc.src)
		if len(errs) > 0 {
			t.Fatalf("parse %q: %v", tc.src, errs)
		}
		var d *flowDecl
		switch s := prog.Statements[0].(type) {
		case *ast.CreateMicroflowStmt:
			d = microflowDecl(s)
		case *ast.CreateNanoflowStmt:
			d = nanoflowDecl(s)
		}
		if msg := flowRefusal(d, why).Error(); !strings.HasPrefix(msg, tc.want) {
			t.Errorf("%s: refusal %q, want it to start with %q", tc.src, msg, tc.want)
		}
	}
}
