// SPDX-License-Identifier: Apache-2.0

package testrunner

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// A test's @setup names a microflow the run calls before the body, so check has
// to see that call: a misspelt or missing setup flow passed "All references
// valid" and only failed the run (ako/mxcli#3089, mendixlabs/mxcli#2151). The
// header's setups come first, as at run time, and every body line stays where
// the author wrote it.
func TestCheckSourceCallsTheSetupMicroflows(t *testing.T) {
	src := `mdl 1;
/**
 * @setup Shared.Seed
 */
/
/**
 * @test probe one
 * @setup Administration.ZzNoSuchFlow
 */
declare $result Boolean = true;
/
`
	got, err := CheckSource(src, "probe.test.mdl")
	if err != nil {
		t.Fatalf("CheckSource: %v", err)
	}
	lines := strings.Split(got.MDL, "\n")
	if !strings.HasPrefix(strings.TrimSpace(lines[9]), "declare $result") {
		t.Fatalf("the body moved off line 10:\n%s", got.MDL)
	}
	prog, errs := visitor.Build(got.MDL)
	if len(errs) > 0 {
		t.Fatalf("does not parse: %v\n%s", errs, got.MDL)
	}
	if len(prog.Deprecations) != 0 || len(prog.LanguageNotes) != 0 {
		t.Fatalf("the setup calls are not canonical: %+v %+v\n%s", prog.Deprecations, prog.LanguageNotes, got.MDL)
	}
	var called []string
	for _, stmt := range prog.Statements {
		mf, ok := stmt.(*ast.CreateMicroflowStmt)
		if !ok {
			continue
		}
		for _, s := range mf.Body {
			if c, ok := s.(*ast.CallMicroflowStmt); ok {
				called = append(called, c.MicroflowName.String())
			}
		}
	}
	if want := "Shared.Seed,Administration.ZzNoSuchFlow"; strings.Join(called, ",") != want {
		t.Fatalf("calls = %v, want %s, in that order:\n%s", called, want, got.MDL)
	}
}
