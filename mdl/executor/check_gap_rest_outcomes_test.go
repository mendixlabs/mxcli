// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 4, batch C (f80 f81 f82, and the CE6686 outcome half left
// over from the workflow batch): each passed check -p and exec, and MxBuild
// 11.16.1 rejected the project. Every case below was measured there, one
// project per case.

const prsHead = `mdl 1;
create module PRS;
create microflow PRS.P ($httpResponse: System.HttpResponse) begin log info node 'x' 'y'; end;
create microflow PRS.Q ($id: Integer, $a: Integer, $httpResponse: System.HttpResponse) begin log info node 'x' 'y'; end;
`

func prsService(path, body string) string {
	return prsHead + "create published rest service PRS.API ( path: '" + path + "', version: '1.0.0', ServiceName: 'X' ) { " + body + " };\n"
}

// f80 f82, and the two resource-name cases measured alongside them.
func TestPublishedRestShape(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"service path with a leading slash", prsService("/rest/x/v1", "resource 'items' { get '' microflow PRS.P; }"), "CE3471"},
		{"resource with a leading slash", prsService("rest/x/v1", "resource '/items' { get '' microflow PRS.P; }"), "CE0357"},
		{"resource twice", prsService("rest/x/v1", "resource 'items' { get '' microflow PRS.P; } resource 'items' { post '' microflow PRS.P; }"), "CE0331"},
		{"same method and path", prsService("rest/x/v1", "resource 'items' { get '' microflow PRS.P; get '' microflow PRS.P; }"), "CE0358"},
		{"trailing slash", prsService("rest/x/v1", "resource 'items' { get 'x' microflow PRS.P; get 'x/' microflow PRS.P; }"), "CE0358"},
		{"path parameter names", prsService("rest/x/v1", "resource 'items' { get '{id}' microflow PRS.Q; get '{a}' microflow PRS.Q; }"), "CE0358"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			got := mbViolations(t, c.src, "MDL129")
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Errorf("want one MDL129 naming %s, got %q", c.want, got)
			}
		})
	}
	accepted := []string{
		prsService("rest/x/v1/", "resource 'items' { get '' microflow PRS.P; }"),
		prsService("rest/x/v1", "resource 'items' { get 'a' microflow PRS.P; get 'A' microflow PRS.P; }"),
		prsService("rest/x/v1", "resource 'items' { get '' microflow PRS.P; post '' microflow PRS.P; }"),
		prsService("rest/x/v1", "resource 'items' { get '/x' microflow PRS.P; }"),
	}
	for _, src := range accepted {
		t.Run(src, func(t *testing.T) {
			if got := mbViolations(t, src, "MDL129"); len(got) != 0 {
				t.Errorf("control reported %q", got)
			}
		})
	}
}

// f81: an operation path naming a parameter its microflow does not have —
// CE1613 or CE0352. The match is case-sensitive.
func TestPublishedRestPathParameters(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"no such parameter", prsService("rest/x/v1", "resource 'items' { get '{id}' microflow PRS.P; }"), "names the path parameter {id}"},
		{"other case", prsService("rest/x/v1", "resource 'items' { get '{Id}' microflow PRS.Q; }"), "names the path parameter {Id}"},
		{"second parameter", prsService("rest/x/v1", "resource 'items' { get '{a}/{b}' microflow PRS.Q; }"), "names the path parameter {b}"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	if got := wfgCheck(t, prsService("rest/x/v1", "resource 'items' { get '{id}' microflow PRS.Q; get '{id}/{a}' microflow PRS.Q; }")); got != "" {
		t.Errorf("control must pass check -p, reported:\n%s", got)
	}
}

const outcomeFlows = `create microflow WFG.ME () returns enum WFG.Color as $R begin return WFG.Color.Red; end;
create microflow WFG.MB () returns Boolean as $R begin return true; end;
create microflow WFG.MV () begin log info node 'x' 'y'; end;`

// The outcomes must be exactly the result's values (CE6686); an enumeration
// outcome that is not a value is CE1613.
func TestWorkflowOutcomeSets(t *testing.T) {
	const red, blue, green, empty = "'WFG.Color.Red' -> { } ", "'WFG.Color.Blue' -> { } ", "'WFG.Color.Green' -> { } ", "'' -> { } "
	const tr, fa, def = "true -> { } ", "false -> { } ", "default -> { } "
	reported := []struct{ name, body, want string }{
		{"boolean call, true only", "call microflow WFG.MB outcomes " + tr + ";", "false is missing"},
		{"boolean call, enumeration outcomes", "call microflow WFG.MB outcomes " + red + empty + ";", "not enumeration values"},
		{"enumeration call, no outcomes", "call microflow WFG.ME;", "has no outcomes"},
		{"enumeration call, boolean outcomes", "call microflow WFG.ME outcomes " + tr + fa + ";", "not true and false"},
		{"enumeration call, value missing", "call microflow WFG.ME outcomes " + red + empty + ";", "leave out 'WFG.Color.Blue'"},
		{"enumeration call, default for a value", "call microflow WFG.ME outcomes " + red + empty + def + ";", "leave out 'WFG.Color.Blue'"},
		{"enumeration call, unknown value", "call microflow WFG.ME outcomes " + red + blue + green + empty + ";", "CE1613"},
		{"void call, outcomes", "call microflow WFG.MV outcomes " + tr + fa + ";", "returns nothing"},
		{"boolean decision, no outcomes", "decision $WorkflowContext/B;", "this decision has none"},
		{"boolean decision, true only", "decision $WorkflowContext/B outcomes " + tr + ";", "false is missing"},
		{"enumeration decision, no outcomes", "decision $WorkflowContext/C;", "has no outcomes"},
		{"enumeration decision, value missing", "decision $WorkflowContext/C outcomes " + red + empty + ";", "leave out 'WFG.Color.Blue'"},
		{"enumeration decision, unknown value", "decision $WorkflowContext/C outcomes " + red + blue + green + empty + ";", "CE1613"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, wfgHead+wfgFlow(outcomeFlows, c.body)); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	accepted := []string{
		"call microflow WFG.MB;",
		"call microflow WFG.MB outcomes " + tr + fa + ";",
		"call microflow WFG.ME outcomes " + red + empty + blue + ";",
		"call microflow WFG.ME outcomes " + red + empty + blue + def + ";",
		"call microflow WFG.MV;",
		"decision $WorkflowContext/C outcomes " + red + empty + blue + ";",
		"decision $WorkflowContext/B outcomes " + tr + fa + ";",
	}
	for _, body := range accepted {
		t.Run(body, func(t *testing.T) {
			if got := wfgCheck(t, wfgHead+wfgFlow(outcomeFlows, body)); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
