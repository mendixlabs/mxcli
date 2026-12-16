// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2666 and #1432: a lint rule could not see a flow's variables. The
// activities table had no output variable, no "use return value", no variable
// a change/commit/delete works on, no background colour and no end event's
// return value, and microflows had no return variable name — so an
// unused-variable rule (Studio Pro's CW0094) or "activities on non-persistent
// entities are orange" could not be written.
func TestActivityVariableColumns(t *testing.T) {
	call := loopAction("call", &microflows.MicroflowCallAction{
		MicroflowCall:      &microflows.MicroflowCall{Microflow: "Loops.SUB_Total"},
		ResultVariableName: "Total", UseReturnVariable: true,
	})
	call.BackgroundColor = "Orange"
	// A call whose result is not used keeps its stored name; the output is
	// what the flow can read, and that is nothing.
	ignored := loopAction("ignored", &microflows.MicroflowCallAction{
		MicroflowCall:      &microflows.MicroflowCall{Microflow: "Loops.SUB_Total"},
		ResultVariableName: "Unused", UseReturnVariable: false,
	})
	// Studio Pro's shape for a call to a microflow that returns nothing: the
	// flag set, no name. There is no result to use.
	void := loopAction("void", &microflows.MicroflowCallAction{
		MicroflowCall:     &microflows.MicroflowCall{Microflow: "Loops.SUB_Log"},
		UseReturnVariable: true,
	})
	retrieve := loopAction("retrieve", &microflows.RetrieveAction{
		OutputVariable: "Orders",
		Source:         &microflows.DatabaseRetrieveSource{EntityQualifiedName: "Loops.Order"},
	})
	declare := loopAction("declare", &microflows.CreateVariableAction{VariableName: "Count", InitialValue: "0"})
	set := loopAction("set", &microflows.ChangeVariableAction{VariableName: "Count", Value: "$Count + 1"})
	change := loopAction("change", &microflows.ChangeObjectAction{ChangeVariable: "Order"})
	commit := loopAction("commit", &microflows.CommitObjectsAction{CommitVariable: "Orders"})
	del := loopAction("delete", &microflows.DeleteObjectAction{DeleteVariable: "Order"})
	loop := loopObj("loop", &microflows.LoopedActivity{
		LoopSource: &microflows.IterableList{ListVariableName: "Orders", VariableName: "Order"},
	})
	end := loopObj("end", &microflows.EndEvent{ReturnValue: "$Total"})

	mf := &microflows.Microflow{ContainerID: loopTestModule, Name: "MF_Vars", ReturnVariableName: "Result",
		ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{
			loopObj("start", &microflows.StartEvent{}),
			call, ignored, void, retrieve, declare, set, change, commit, del, loop, end,
		}}}
	mf.ID = "mf-vars"
	cat := buildFlowsForTest(t, []*microflows.Microflow{mf}, nil, nil)

	got := agentQueryRows(t, cat, `
		SELECT Id, OutputVariable, UsesReturnValue, InputVariable, BackgroundColor, ReturnValue
		FROM activities WHERE MicroflowQualifiedName = 'Loops.MF_Vars' ORDER BY Sequence`)
	want := []string{
		"start||0|||",
		"call|Total|1||Orange|",
		"ignored||0|||",
		"void||0|||",
		"retrieve|Orders|0|||",
		"declare|Count|0|||",
		"set||0|Count||",
		"change||0|Order||",
		"commit||0|Orders||",
		"delete||0|Order||",
		"loop|Order|0|Orders||",
		"end||0|||$Total",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("activities:\n got %q\nwant %q", got, want)
	}

	got = agentQueryRows(t, cat, `SELECT ReturnVariableName FROM microflows WHERE QualifiedName = 'Loops.MF_Vars'`)
	if len(got) != 1 || got[0] != "Result" {
		t.Errorf("microflows.ReturnVariableName = %q, want Result", got)
	}
}

// The same columns on Studio Pro-authored flows (ako/TestApp), read through
// the real model reader. Each value was read off the project.
func TestTestAppActivityVariables(t *testing.T) {
	cat := testAppActivities(t)
	for _, tc := range []struct{ name, query, want string }{
		{"retrieve output",
			`SELECT OutputVariable FROM activities
			 WHERE MicroflowQualifiedName = 'Services.SaveOrder' AND ActionType = 'RetrieveAction'`, "Customer"},
		{"commit input",
			`SELECT InputVariable FROM activities
			 WHERE MicroflowQualifiedName = 'Services.SaveOrder' AND ActionType = 'CommitObjectsAction'`, "Order"},
		{"stored background colour",
			`SELECT BackgroundColor FROM activities
			 WHERE MicroflowQualifiedName = 'Services.SaveOrder' AND ActionType = 'CommitObjectsAction'`, "Default"},
		{"return variable name",
			`SELECT ReturnVariableName FROM microflows WHERE QualifiedName = 'Services.SaveOrder'`, "OrderSaved"},
		{"end event return value",
			`SELECT ReturnValue FROM activities
			 WHERE MicroflowQualifiedName = 'FeedbackModule.SUB_Feedback_SendToServer'
			   AND ActivityType = 'EndEvent' AND ReturnValue != 'empty'`, "$Response"},
		// A call to a microflow that returns nothing stores the flag set and
		// no name: no result is used.
		{"void call",
			`SELECT UsesReturnValue || '|' || OutputVariable FROM activities
			 WHERE MicroflowQualifiedName = 'FeedbackModule.SUB_Feedback_SendToServer'
			   AND Caption = 'XSS Sanitize Feedback'`, "0|"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := agentQueryRows(t, cat, tc.query)
			if len(got) != 1 || got[0] != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
