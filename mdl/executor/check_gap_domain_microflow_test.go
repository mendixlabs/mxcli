// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// Check-gap sweep 3, the domain and microflow batch (f58 f62 f67 f68 f72): each
// passed check -p and exec, and MxBuild 11.16.1 rejected the project. Every case
// below was measured there, one project per case.
const dmHead = `mdl 1;
create module DMG;
create persistent entity DMG.Base (Code: String(10));
create persistent entity DMG.Item extends DMG.Base (Name: String(100), Qty: Integer);
create persistent entity DMG.Other (L: String(10));
create persistent entity DMG.SubOther extends DMG.Other (X: String(10));
create persistent entity DMG.Third (T: String(10));
create association DMG.Item_Other from DMG.Item to DMG.Other;
create java action DMG.JInt(N: integer not null) returns string as $$ return "x"; $$;
create java action DMG.JDec(D: decimal not null) returns string as $$ return "x"; $$;
create java action DMG.JStr(S: string not null) returns string as $$ return S; $$;
create java action DMG.JBool(B: boolean not null) returns string as $$ return "x"; $$;
`

func dmFlow(body string) string {
	return "create microflow DMG.F ($I: DMG.Item, $O: DMG.Other, $SO: DMG.SubOther, $X: DMG.Third) returns String as $R begin " +
		body + " return 'x'; end;\n"
}

func dmCheck(t *testing.T, src string) string {
	t.Helper()
	exec, _, dir := openPedAppCopy(t)
	out := agreeCheck(t, exec, dir, src)
	// check -p also runs the catalog-backed expression tier, which agreeCheck
	// does not; the Java action argument types live there.
	prog, _ := visitor.Build(src)
	for _, v := range exec.TypeCheckProgram(prog) {
		if v.Severity == linter.SeverityError {
			out = append(out, v.RuleID+": "+v.Message)
		}
	}
	return strings.Join(out, "\n")
}

func TestCheckGapDomainMicroflow_Reported(t *testing.T) {
	cases := []struct{ name, flow, want string }{
		// f62: a Java action argument of the wrong type — CE0117.
		{"java string to integer", dmFlow("$s = call java action DMG.JInt(N = 'abc');"), "Parameter $N of DMG.JInt is an Integer"},
		{"java decimal to integer", dmFlow("$s = call java action DMG.JInt(N = 1.5);"), "Parameter $N of DMG.JInt is an Integer"},
		{"java integer to string", dmFlow("$s = call java action DMG.JStr(S = $I/Qty);"), "Parameter $S of DMG.JStr is a String"},
		{"java string to boolean", dmFlow("$s = call java action DMG.JBool(B = 'true');"), "Parameter $B of DMG.JBool is a Boolean"},
		// f67: an association set to an object of the wrong entity — CE0117.
		{"create assoc unrelated", dmFlow("$n = create DMG.Item (Item_Other = $X);"), "sets Item_Other to $X, a DMG.Third"},
		{"create assoc own entity", dmFlow("$n = create DMG.Item (Item_Other = $I);"), "sets Item_Other to $I, a DMG.Item"},
		{"change assoc unrelated", dmFlow("change $I (Item_Other = $X);"), "sets Item_Other to $X, a DMG.Third"},
		// f68: a retrieve over an association from an entity that is not an end — CE0020.
		{"retrieve unrelated start", dmFlow("retrieve $L from $X/DMG.Item_Other;"), "$X is a DMG.Third, which is not an end of DMG.Item_Other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := dmCheck(t, dmHead+c.flow)
			if !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
}

func TestCheckGapDomainMicroflow_ControlsAccepted(t *testing.T) {
	flows := []string{
		dmFlow("$s = call java action DMG.JInt(N = $I/Qty);"),
		dmFlow("$s = call java action DMG.JDec(D = $I/Qty);"),
		dmFlow("$n = create DMG.Item (Item_Other = $O);"),
		dmFlow("$n = create DMG.Item (Item_Other = $SO);"),
		dmFlow("retrieve $L from $I/DMG.Item_Other;"),
		dmFlow("retrieve $L from $O/DMG.Item_Other;"),
	}
	for _, f := range flows {
		t.Run(f, func(t *testing.T) {
			if got := dmCheck(t, dmHead+f); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}

func dmProgramViolations(t *testing.T, src, rule string) []string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	var out []string
	for _, v := range ValidateProgram(prog, "") {
		if v.RuleID == rule {
			out = append(out, v.Message)
		}
	}
	return out
}

const schedBase = "mdl 1;\ncreate module SE;\ncreate persistent entity SE.Item (N: String(10));\n"

func schedEvent(mf string) string {
	return mf + "\ncreate scheduled event SE.Ev ( Microflow: SE.Job, Repeat: Daily, HourOfDay: 4, MinuteOfHour: 0, " +
		"TimeZone: Server, Enabled: true, StartDateTime: '2026-01-01T04:00:00Z' );\n"
}

// f58: a scheduled event's microflow with a parameter — CE7247 "Microflow
// should not have parameters", for a primitive and an object parameter alike.
// Any return type builds.
func TestScheduledEventMicroflowParameters(t *testing.T) {
	for _, mf := range []string{
		"create microflow SE.Job ($T: String) begin log info node 'x' $T; end;",
		"create microflow SE.Job ($I: SE.Item) begin log info node 'x' 'y'; end;",
	} {
		got := dmProgramViolations(t, schedBase+schedEvent(mf), "MDL124")
		if len(got) != 1 || !strings.Contains(got[0], "CE7247") {
			t.Errorf("%s: want one MDL124 naming CE7247, got %q", mf, got)
		}
	}
	for _, mf := range []string{
		"create microflow SE.Job () begin log info node 'x' 'y'; end;",
		"create microflow SE.Job () returns String as $R begin return 'x'; end;",
		"create microflow SE.Job () returns Boolean as $R begin return true; end;",
	} {
		if got := dmProgramViolations(t, schedBase+schedEvent(mf), "MDL124"); len(got) != 0 {
			t.Errorf("%s: control reported %q", mf, got)
		}
	}
}

// f72: a constant of type Binary — CE0046 "Invalid data type 'Binary'.".
func TestConstantBinaryType(t *testing.T) {
	got := dmProgramViolations(t, "mdl 1;\ncreate module CB;\ncreate constant CB.K ( Type: binary, DefaultValue: '' );\n", "MDL125")
	if len(got) != 1 || !strings.Contains(got[0], "CE0046") {
		t.Errorf("want one MDL125 naming CE0046, got %q", got)
	}
	if got := dmProgramViolations(t, "mdl 1;\ncreate module CB;\ncreate constant CB.K ( Type: long, DefaultValue: '5' );\n", "MDL125"); len(got) != 0 {
		t.Errorf("control reported %q", got)
	}
}
