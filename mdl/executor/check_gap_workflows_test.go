// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 3, the workflow batch (f59 f60): each passed check -p and
// exec, and MxBuild 11.16.1 rejected the project. Every case below was measured
// there, one project per case.
const wfgHead = `mdl 1;
create module WFG;
create enumeration WFG.Color (Red 'Red', Blue 'Blue');
create persistent entity WFG.Ctx (N: String(10), Qty: Integer, B: Boolean, C: enumeration(WFG.Color));
create persistent entity WFG.Other (L: String(10));
create microflow WFG.A () begin log info node 'x' 'y'; end;
`

func wfgFlow(mf, body string) string {
	return mf + "\ncreate workflow WFG.WF parameter $WorkflowContext: WFG.Ctx display 'W' begin " + body + " end workflow;\n"
}

func wfgCheck(t *testing.T, src string) string {
	t.Helper()
	exec, _, dir := openPedAppCopy(t)
	return strings.Join(agreeCheck(t, exec, dir, src), "\n")
}

func TestCheckGapWorkflows_Reported(t *testing.T) {
	cases := []struct{ name, src, want string }{
		// f59: a call microflow activity's microflow must return a Boolean, an
		// enumeration or nothing — CE6678.
		{"returns String", wfgFlow("create microflow WFG.M () returns String as $R begin return 'x'; end;", "call microflow WFG.M;"),
			"WFG.M returns String"},
		{"returns Integer", wfgFlow("create microflow WFG.M () returns Integer as $R begin return 1; end;", "call microflow WFG.M;"),
			"WFG.M returns Integer"},
		{"returns an object", wfgFlow("create microflow WFG.M () returns WFG.Other as $R begin $R = create WFG.Other (); return $R; end;", "call microflow WFG.M;"),
			"WFG.M returns WFG.Other"},
		// A parameter that is not the context entity and has no mapping — CE0117.
		{"unmapped String parameter", wfgFlow("create microflow WFG.M ($S: String) begin log info node 'x' $S; end;", "call microflow WFG.M;"),
			"WFG.M takes $S, which nothing passes"},
		{"unmapped other-entity parameter", wfgFlow("create microflow WFG.M ($O: WFG.Other) begin log info node 'x' 'y'; end;", "call microflow WFG.M;"),
			"WFG.M takes $O, which nothing passes"},
		// f60: a decision on a non-Boolean, non-enumeration attribute — CE0078.
		{"decision on String", wfgFlow("", "decision $WorkflowContext/N outcomes true -> { call microflow WFG.A; } false -> { } ;"),
			"is String, not a Boolean or an enumeration"},
		{"decision on Integer", wfgFlow("", "decision $WorkflowContext/Qty outcomes true -> { call microflow WFG.A; } false -> { } ;"),
			"is Integer, not a Boolean or an enumeration"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := wfgCheck(t, wfgHead+c.src)
			if !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
}

func TestCheckGapWorkflows_ControlsAccepted(t *testing.T) {
	srcs := []string{
		wfgFlow("create microflow WFG.M () returns Boolean as $R begin return true; end;", "call microflow WFG.M;"),
		wfgFlow("create microflow WFG.M () begin log info node 'x' 'y'; end;", "call microflow WFG.M;"),
		wfgFlow("create microflow WFG.M ($C: WFG.Ctx) begin log info node 'x' 'y'; end;", "call microflow WFG.M;"),
		wfgFlow("", "decision $WorkflowContext/B outcomes true -> { call microflow WFG.A; } false -> { } ;"),
		wfgFlow("", "decision $WorkflowContext/Qty > 1 outcomes true -> { call microflow WFG.A; } false -> { } ;"),
	}
	for _, s := range srcs {
		t.Run(s, func(t *testing.T) {
			if got := wfgCheck(t, wfgHead+s); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
