// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2782: a Commit and a Change object activity name a variable, not
// an entity, and activities_for() left their EntityRef empty — so no rule
// could ask which entity a commit without events stores, although refs_from()
// already resolved it for the `commit` edge.
func TestActivityCommitAndChangeEntity(t *testing.T) {
	loop := loopObj("loop", &microflows.LoopedActivity{
		LoopSource: &microflows.IterableList{ListVariableName: "Sales", VariableName: "Sale"},
		ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{
			loopAction("change", &microflows.ChangeObjectAction{ChangeVariable: "Sale",
				Commit: microflows.CommitTypeYesWithoutEvents}),
			loopAction("commit", &microflows.CommitObjectsAction{CommitVariable: "Sale"}),
			// The list itself: a commit of a list stores its entity too.
			loopAction("commit-list", &microflows.CommitObjectsAction{CommitVariable: "Sales"}),
			// A variable the flow cannot type: no guess.
			loopAction("commit-unknown", &microflows.CommitObjectsAction{CommitVariable: "Unknown"}),
		}},
	})
	mf := &microflows.Microflow{ContainerID: loopTestModule, Name: "Act_Loop",
		Parameters: []*microflows.MicroflowParameter{
			{Name: "Sales", Type: &microflows.ListType{EntityQualifiedName: "Loops.Sale"}},
		},
		ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{loop}},
	}
	mf.ID = "mf-act"

	cat := buildFlowsForTest(t, []*microflows.Microflow{mf}, nil, nil)

	res, err := cat.Query(`SELECT Id, EntityRef, CommitType, WithEvents
		FROM activities WHERE ActivityType = 'ActionActivity'`)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	got := map[string][]any{}
	for _, r := range res.Rows {
		got[r[0].(string)] = r[1:]
	}
	want := map[string][]any{
		"change":         {"Loops.Sale", "YesWithoutEvents", int64(0)},
		"commit":         {"Loops.Sale", "", int64(0)},
		"commit-list":    {"Loops.Sale", "", int64(0)},
		"commit-unknown": {"", "", int64(0)},
	}
	cols := []string{"EntityRef", "CommitType", "WithEvents"}
	for id, w := range want {
		g, ok := got[id]
		if !ok {
			t.Errorf("no row for %s", id)
			continue
		}
		for i := range w {
			if g[i] != w[i] {
				t.Errorf("%s.%s = %#v, want %#v", id, cols[i], g[i], w[i])
			}
		}
	}
}
