// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3225: testflows (Microflows$Testflow, Mendix 11.18) were readable
// and writable from MDL but the catalog never listed them, so `select … from
// testflows` had no table, a testflow's activities were in no activities row,
// and a microflow called only from a testflow had no caller in refs.

// testflowBody is
//
//	start
//	call microflow Loops.ACT_Run
//	assert
//	loop
//	    assert
//	end
func testflowBody() *microflows.MicroflowObjectCollection {
	loop := loopObj("tf-loop", &microflows.LoopedActivity{
		ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{
			loopAction("tf-assert2", &microflows.AssertAction{}),
		}},
	})
	return &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{
		loopObj("tf-start", &microflows.StartEvent{}),
		loopAction("tf-call", &microflows.MicroflowCallAction{
			MicroflowCall: &microflows.MicroflowCall{Microflow: "Loops.ACT_Run"},
		}),
		loopAction("tf-assert1", &microflows.AssertAction{}),
		loop,
		loopObj("tf-end", &microflows.EndEvent{}),
	}}
}

func sampleTestflow() *microflows.Testflow {
	tf := &microflows.Testflow{ContainerID: loopTestModule, Name: "TF_Run", Excluded: true, ObjectCollection: testflowBody()}
	tf.ID = "tf-run"
	return tf
}

func TestTestflowsAreCatalogued(t *testing.T) {
	mf := &microflows.Microflow{ContainerID: loopTestModule, Name: "ACT_Run"}
	mf.ID = "mf-run"
	cat := buildFlowsWithTestflowsForTest(t, []*microflows.Microflow{mf}, []*microflows.Testflow{sampleTestflow()})

	res, err := cat.Query(`SELECT QualifiedName, MicroflowType, Excluded, ActivityCount, TotalActivityCount, AssertCount FROM testflows`)
	if err != nil {
		t.Fatalf("testflows view: %v", err)
	}
	if res.Count != 1 {
		t.Fatalf("testflows has %d rows, want 1", res.Count)
	}
	r := res.Rows[0]
	if r[0] != "Loops.TF_Run" || r[1] != MicroflowTypeTestflow {
		t.Errorf("row = %v, want Loops.TF_Run / %s", r, MicroflowTypeTestflow)
	}
	if ex, _ := r[2].(int64); ex != 1 {
		t.Errorf("Excluded = %v, want 1", r[2])
	}
	// Top level: call, assert, loop. Total adds the assert in the loop.
	if top, _ := r[3].(int64); top != 3 {
		t.Errorf("ActivityCount = %v, want 3", r[3])
	}
	if total, _ := r[4].(int64); total != 4 {
		t.Errorf("TotalActivityCount = %v, want 4", r[4])
	}
	if asserts, _ := r[5].(int64); asserts != 2 {
		t.Errorf("AssertCount = %v, want 2 (one in the loop)", r[5])
	}

	// A testflow is not presented as a microflow: the objects view types it
	// on its own, and the microflow row's AssertCount stays 0.
	res, err = cat.Query(`SELECT QualifiedName, ObjectType FROM objects WHERE QualifiedName LIKE 'Loops.%' ORDER BY QualifiedName`)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"Loops.ACT_Run", "MICROFLOW"}, {"Loops.TF_Run", "TESTFLOW"}}
	if res.Count != len(want) {
		t.Fatalf("objects = %v, want %v", res.Rows, want)
	}
	for i, w := range want {
		if res.Rows[i][0] != w[0] || res.Rows[i][1] != w[1] {
			t.Errorf("objects[%d] = %v, want %v", i, res.Rows[i], w)
		}
	}

	// The body is in the activities table, the loop's assert included.
	res, err = cat.Query(`SELECT Id FROM activities WHERE MicroflowQualifiedName = 'Loops.TF_Run' AND ActionType = 'AssertAction' ORDER BY Id`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 2 {
		t.Errorf("assert activity rows = %v, want tf-assert1 and tf-assert2", res.Rows)
	}
}

// A microflow called only from a testflow has the testflow as its caller.
func TestTestflowBodyMakesReferences(t *testing.T) {
	cat, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()

	b := layoutBuilder(t, cat, &mock.MockBackend{
		ListTestflowsFunc: func() ([]*microflows.Testflow, error) {
			tf := sampleTestflow()
			tf.ContainerID = "mod-l"
			return []*microflows.Testflow{tf}, nil
		},
	}, map[model.ID]map[string]any{})
	if err := b.buildReferences(); err != nil {
		t.Fatalf("buildReferences: %v", err)
	}

	var sourceType, source, kind string
	err = b.tx.QueryRow(`SELECT SourceType, SourceName, RefKind FROM refs WHERE TargetName = 'Loops.ACT_Run'`).
		Scan(&sourceType, &source, &kind)
	if err != nil {
		t.Fatalf("no ref to Loops.ACT_Run: %v", err)
	}
	if sourceType != RefObjectTestflow || source != "L.TF_Run" || kind != RefKindCall {
		t.Errorf("ref = %s %s %s, want %s L.TF_Run %s", sourceType, source, kind, RefObjectTestflow, RefKindCall)
	}
}
