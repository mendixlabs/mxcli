// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#3057: a Boolean compared with `empty` passed check and was CE0117
// "Error(s) in expression." in mx check. Measured on MxBuild 11.12.8 in a fresh
// app: `$Note/Sticky != empty` (Sticky inherited from Log) and `$B = empty` (a
// Boolean parameter) are CE0117; `$Note/Text != empty` (a String) is clean.
//
// The inherited attribute is the issue's own repro, and it was invisible to the
// catalog tier: an attribute is indexed on the entity that declares it, and the
// reader did not follow `extends`.

const boolEmptyEntities = `create module BE;
create persistent entity BE.Log (Date: DateTime, Sticky: Boolean);
create persistent entity BE.Note extends BE.Log (Text: String(200));
`

func boolEmptyFlow(name, ret string) string {
	return "create microflow BE." + name + " ($Note: BE.Note, $Log: BE.Log, $B: Boolean) returns Boolean begin return " +
		ret + "; end;\n"
}

func boolEmptyCheck(t *testing.T, exec *Executor, dir, src string) string {
	t.Helper()
	out := agreeCheck(t, exec, dir, src)
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs[0])
	}
	for _, v := range exec.TypeCheckProgram(prog) {
		if v.Severity == linter.SeverityError {
			out = append(out, v.RuleID+": "+v.Message)
		}
	}
	return strings.Join(out, "\n")
}

func TestBooleanComparedWithEmptyRefused(t *testing.T) {
	const want = "Comparing a Boolean with empty"
	cases := []struct {
		name, ret string
		refused   bool
	}{
		{"InheritedAttr", "$Note/Sticky != empty", true},
		{"OwnAttr", "$Log/Sticky = empty", true},
		{"Variable", "$B = empty", true},
		{"VariableReversed", "empty != $B", true},
		// Controls.
		{"StringAttr", "$Note/Text != empty", false},
		{"DateTimeAttr", "$Note/Date != empty", false},
		{"BooleanLiteral", "$Note/Sticky = false", false},
		{"ObjectEmpty", "$Note != empty", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The entities in the same script: the reader learns them, and the
			// generalization, from the statements.
			exec, _, dir := openPedAppCopy(t)
			got := boolEmptyCheck(t, exec, dir, boolEmptyEntities+boolEmptyFlow("F", c.ret))
			if c.refused != strings.Contains(got, want) {
				t.Errorf("script entities: %s refused = %v, want %v\n%s", c.ret, !c.refused, c.refused, got)
			}
		})
	}
	// The entities already stored: the generalization comes from the catalog.
	exec, _, dir := openPedAppCopy(t)
	if err := agreeExec(t, exec, "mdl 1;\n"+boolEmptyEntities); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if got := boolEmptyCheck(t, exec, dir, "mdl 1;\n"+boolEmptyFlow("G", "$Note/Sticky != empty")); !strings.Contains(got, want) {
		t.Errorf("stored entities: inherited Boolean != empty not refused\n%s", got)
	}
	if got := boolEmptyCheck(t, exec, dir, "mdl 1;\n"+boolEmptyFlow("H", "$Note/Text != empty")); got != "" {
		t.Errorf("stored entities: control refused\n%s", got)
	}
}
