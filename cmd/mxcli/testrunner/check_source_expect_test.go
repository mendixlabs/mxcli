// SPDX-License-Identifier: Apache-2.0

package testrunner

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/executor"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// check read an @expect's shape and function names but resolved nothing in it:
// a misspelt variable, a misspelt enumeration value and a Boolean compared with
// a number all passed, and failed only the build (ako/mxcli#3088,
// mendixlabs/mxcli#2150). The rendering now evaluates each condition after the
// body, as the run does, so the body's own rules (MDL098, E018, the reference
// pass) apply to it. It goes on the line the separator occupied, so the body
// keeps its lines.
func TestCheckSourceEvaluatesTheExpectations(t *testing.T) {
	src := `mdl 1;
/**
 * @test probe one
 * @expect $resultz = true
 * @expect count($items) = 0
 */
declare $result Boolean = true;
/
`
	got, err := CheckSource(src, "probe.test.mdl")
	if err != nil {
		t.Fatalf("CheckSource: %v", err)
	}
	lines := strings.Split(got.MDL, "\n")
	if !strings.HasPrefix(strings.TrimSpace(lines[6]), "declare $result") {
		t.Fatalf("the body moved off line 7:\n%s", got.MDL)
	}
	prog, errs := visitor.Build(got.MDL)
	if len(errs) > 0 {
		t.Fatalf("does not parse: %v\n%s", errs, got.MDL)
	}
	if len(prog.Deprecations) != 0 || len(prog.LanguageNotes) != 0 {
		t.Fatalf("the rendering is not canonical: %+v %+v\n%s", prog.Deprecations, prog.LanguageNotes, got.MDL)
	}
	var body []ast.MicroflowStatement
	for _, stmt := range prog.Statements {
		if mf, ok := stmt.(*ast.CreateMicroflowStmt); ok {
			body = mf.Body
		}
	}
	if len(body) != 4 {
		t.Fatalf("got %d statements, want the body, the aggregate and two conditions:\n%s", len(body), got.MDL)
	}
	if _, ok := body[1].(*ast.AggregateListStmt); !ok {
		t.Errorf("statement 2 is %T, want the COUNT the condition reads:\n%s", body[1], got.MDL)
	}
	for i, want := range []string{"$resultz", "$mxtest_count_items"} {
		d, ok := body[2+i].(*ast.DeclareStmt)
		if !ok {
			t.Fatalf("statement %d is %T, want a declare:\n%s", 3+i, body[2+i], got.MDL)
		}
		if !strings.Contains(got.MDL, want) || d.Type.Kind != ast.TypeBoolean {
			t.Errorf("condition %d does not read %s as a Boolean:\n%s", i+1, want, got.MDL)
		}
	}
}

// A @verify's selected column must have a name: Mendix's OQL refuses a bare
// `select count(*)` with "All OQL select columns must have a name", so the run
// could only ever report it as an ERROR (ako/mxcli#3088).
func TestParseVerifyRefusesAnUnnamedColumn(t *testing.T) {
	for _, raw := range []string{
		"select count(*) from System.User >= 0",
		"select distinct max(Age) from Mod.E = 3",
		"select 1 from Mod.E = 1",
	} {
		if _, err := ParseVerify(raw); err == nil || !strings.Contains(err.Error(), "name") {
			t.Errorf("ParseVerify(%q) = %v, want an error asking for a column name", raw, err)
		}
	}
	for _, raw := range []string{
		"select count(*) as n from System.User >= 0",
		"select count(*) n from System.User >= 0",
		"select Name from System.User where Name = 'x' = 'x'",
		"select U.Name from System.User as U = 'x'",
		"select (select count(*) from Mod.F) as n from Mod.E = 1",
	} {
		if _, err := ParseVerify(raw); err != nil {
			t.Errorf("ParseVerify(%q): %v", raw, err)
		}
	}
}

// An @expect's aggregate is rendered as `$mxtest_count_X = count $X;`, so an
// undefined list in `@expect count($lz) = 0` is the aggregate's operand — which
// MDL098 did not read until the follow-up to ako/mxcli#3080.
func TestCheckSourceReportsAnUndefinedExpectList(t *testing.T) {
	src := `mdl 1;
/**
 * @test probe one
 * @expect count($lz) = 0
 */
declare $result Boolean = true;
/
`
	got, err := CheckSource(src, "probe.test.mdl")
	if err != nil {
		t.Fatalf("CheckSource: %v", err)
	}
	prog, errs := visitor.Build(got.MDL)
	if len(errs) > 0 {
		t.Fatalf("does not parse: %v\n%s", errs, got.MDL)
	}
	var msgs []string
	for _, stmt := range prog.Statements {
		if mf, ok := stmt.(*ast.CreateMicroflowStmt); ok {
			for _, v := range executor.ValidateMicroflow(mf) {
				if v.RuleID == "MDL098" {
					msgs = append(msgs, v.Message)
				}
			}
		}
	}
	if len(msgs) != 1 || !strings.Contains(msgs[0], "$lz,") {
		t.Errorf("want one MDL098 naming $lz, got %q\n%s", msgs, got.MDL)
	}
}
