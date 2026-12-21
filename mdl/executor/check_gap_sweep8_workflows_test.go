// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 8, f168 f169 f170 f193 f196 f197: each passed check -p, and
// MxBuild 11.16.1 rejected the project. Every case below, reported and
// control, was measured there, one project per case.

const w8Head = `mdl 1;
create module W8;
create persistent entity W8.Item ( Name: String(100) );
create persistent entity W8.Base ( B: String(10) );
create persistent entity W8.Ctx extends W8.Base ( N: String(10), When: DateTime );
create persistent entity W8.Sub extends W8.Ctx ( S: String(10) );
create page W8.TaskPage ( Title: 'T', Layout: Atlas_Core.Atlas_Default, Params: ( $UserTask: System.WorkflowUserTask ) ) { actionbutton b (Caption: 'Done', Action: complete task 'Done') };
`

// w8Task is a workflow on W8.Ctx with one user task carrying clauses and,
// after its outcomes, a boundary event.
func w8Task(pre, clauses, boundary string) string {
	return w8Head + pre + "\ncreate workflow W8.W parameter $WorkflowContext: W8.Ctx display 'W' begin user task T1 'Do it' page W8.TaskPage " +
		clauses + " outcomes 'Done' { } " + boundary + "; end workflow;\n"
}

func w8Tgt(groups bool, ret string) string {
	kind := "users"
	if groups {
		kind = "groups"
	}
	return w8Task("create microflow W8.Tgt ($Workflow: System.Workflow, $C: W8.Ctx) returns List of "+ret+" as $L begin $L = create list of "+ret+"; return $L; end;",
		"targeting "+kind+" microflow W8.Tgt", "")
}

func w8CallWf(sub string) string {
	return w8Head + "create workflow W8.WS parameter $WorkflowContext: " + sub + " display 'S' begin end workflow;\n" +
		"create workflow W8.W parameter $WorkflowContext: W8.Ctx display 'W' begin call workflow W8.WS; end workflow;\n"
}

func w8MfCall(param string) string {
	return w8Head + "create workflow W8.WS parameter $WorkflowContext: W8.Ctx display 'S' begin end workflow;\n" +
		"create microflow W8.St ($C: " + param + ") begin $Wf = call workflow W8.WS ($C); end;\n"
}

func TestSweep8WorkflowGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"timer delay an Integer", w8Task("", "", "boundary event interrupting timer 5 { }"), "CE0117"},
		{"timer delay a String attribute", w8Task("", "", "boundary event interrupting timer $WorkflowContext/N { }"), "CE0117"},
		{"targeting users returns another entity", w8Tgt(false, "W8.Item"), "CE5012"},
		{"targeting groups returns another entity", w8Tgt(true, "W8.Item"), "CE5012"},
		{"call workflow on another entity", w8CallWf("W8.Item"), "CE0117"},
		{"call workflow on a specialization", w8CallWf("W8.Sub"), "CE0117"},
		{"microflow call workflow, another entity", w8MfCall("W8.Item"), "CE1827"},
		{"microflow call workflow, a generalization", w8MfCall("W8.Base"), "CE1827"},
		{"due date a String attribute", w8Task("", "due date $WorkflowContext/N", ""), "CE0117"},
		{"due date an Integer", w8Task("", "due date 5", ""), "CE0117"},
		{"task name parameter a DateTime", w8Task("", "task name 'T {1}' with ({1} = $WorkflowContext/When)", ""), "CE0117"},
		{"task name parameter an Integer", w8Task("", "task name 'T {1}' with ({1} = 5)", ""), "CE0117"},
		{"description parameter a DateTime", w8Task("", "description 'D {1}' with ({1} = $WorkflowContext/When)", ""), "CE0117"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %s, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"timer addDays", w8Task("", "", "boundary event interrupting timer addDays([%CurrentDateTime%], 1) { }")},
		{"timer DateTime attribute", w8Task("", "", "boundary event interrupting timer $WorkflowContext/When { }")},
		{"targeting users returns System.User", w8Tgt(false, "System.User")},
		{"targeting groups returns System.WorkflowGroup", w8Tgt(true, "System.WorkflowGroup")},
		{"call workflow on the same entity", w8CallWf("W8.Ctx")},
		{"call workflow on a generalization", w8CallWf("W8.Base")},
		{"microflow call workflow, the context entity", w8MfCall("W8.Ctx")},
		{"microflow call workflow, a specialization", w8MfCall("W8.Sub")},
		{"due date a DateTime attribute", w8Task("", "due date $WorkflowContext/When", "")},
		{"task name parameter a String", w8Task("", "task name 'T {1}' with ({1} = $WorkflowContext/N)", "")},
		{"task name parameter toString", w8Task("", "task name 'T {1}' with ({1} = toString($WorkflowContext/When))", "")},
	}
	for _, c := range controls {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
