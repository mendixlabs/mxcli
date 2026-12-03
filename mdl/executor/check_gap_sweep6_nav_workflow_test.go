// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 6, f135 f137 f138: each passed check -p, and MxBuild 11.16.1
// rejected the project. Every case was measured there, one project per case.

// f135: a home microflow that takes a parameter — CE0528.
func TestHomeMicroflowParameters(t *testing.T) {
	const head = "mdl 1;\ncreate module NH;\n"
	got := pageProgramViolations(t, head+"create microflow NH.H ($S: String) begin log info node 'x' $S; end;\n"+
		"create or modify navigation Responsive home microflow NH.H;\n", "MDL123")
	if len(got) != 1 || !strings.Contains(got[0], "CE0528") || !strings.Contains(got[0], "$S") {
		t.Errorf("want one MDL123 naming CE0528 and $S, got %q", got)
	}
	if got := pageProgramViolations(t, head+"create microflow NH.H () begin log info node 'x' 'y'; end;\n"+
		"create or modify navigation Responsive home microflow NH.H;\n", "MDL123"); len(got) != 0 {
		t.Errorf("control reported %q", got)
	}
}

const wfDupHead = `mdl 1;
create module WD;
create persistent entity WD.Ctx ( N: String(10), B: Boolean, D: DateTime );
`

func wfDup(attrs, body string) string {
	return wfDupHead + "create workflow WD.WF parameter $WorkflowContext: WD.Ctx display 'W' " + attrs + " begin " + body + " end workflow;\n"
}

// f137: an outcome written twice — CE6686.
func TestWorkflowDuplicateOutcomes(t *testing.T) {
	for _, body := range []string{
		"decision $WorkflowContext/B outcomes true -> { } true -> { } false -> { };",
		"decision $WorkflowContext/B outcomes true -> { } false -> { } false -> { };",
	} {
		got := pageProgramViolations(t, wfDup("", body), "MDL-WF24")
		if len(got) != 1 || !strings.Contains(got[0], "CE6686") {
			t.Errorf("%s: want one MDL-WF24 naming CE6686, got %q", body, got)
		}
	}
	if got := pageProgramViolations(t, wfDup("", "decision $WorkflowContext/B outcomes true -> { } false -> { };"), "MDL-WF24"); len(got) != 0 {
		t.Errorf("control reported %q", got)
	}
}

// f138: a due date that is not a DateTime — CE0117.
func TestWorkflowDueDateType(t *testing.T) {
	for _, attr := range []string{"due date $WorkflowContext/N", "due date $WorkflowContext/B"} {
		t.Run(attr, func(t *testing.T) {
			if got := wfgCheck(t, wfDup(attr, "")); !strings.Contains(got, "not a DateTime") || !strings.Contains(got, "CE0117") {
				t.Errorf("check -p must report the due date, reported:\n%s", got)
			}
		})
	}
	for _, attr := range []string{"due date $WorkflowContext/D", "due date addDays([%CurrentDateTime%], 1)"} {
		t.Run(attr, func(t *testing.T) {
			if got := wfgCheck(t, wfDup(attr, "")); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
