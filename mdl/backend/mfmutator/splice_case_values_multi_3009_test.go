// SPDX-License-Identifier: Apache-2.0

package mfmutator

import (
	"sort"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3009: Studio Pro draws an enumeration split's outgoing flow with
// several values selected as ONE flow whose CaseValues list holds a case per
// value; mxcli draws a flow per value. The splice read only the first case of
// a flow, so the others looked like values with no flow, and a `create or
// modify` that restated them drew a second flow for each — a decision with
// two outgoing flows for the same value, which `mx check` does not catch.
//
// multiCaseUnit is split -(A, B)-> a1; split -(C)-> c1; a1, c1 -> merge -> end.
func multiCaseUnit() bson.D {
	objs := []bson.D{
		obj("start", "Microflows$StartEvent", 100, 200),
		obj("split", "Microflows$ExclusiveSplit", 250, 200),
		obj("a1", "Microflows$ActionActivity", 450, 100),
		obj("c1", "Microflows$ActionActivity", 450, 300),
		obj("merge", "Microflows$ExclusiveMerge", 600, 200),
		obj("end", "Microflows$EndEvent", 750, 200),
	}
	fAB := caseFlow("fAB", "split", "a1", 0, 3, "A")
	dSet(fAB, "CaseValues", append(dGet(fAB, "CaseValues").(bson.A), bson.D{
		{Key: "$ID", Value: bin("fABc2")},
		{Key: "$Type", Value: "Microflows$EnumerationCase"},
		{Key: "Value", Value: "B"},
	}))
	flows := []bson.D{
		flow("fs", "start", "split", 1, 3, false),
		fAB,
		caseFlow("fC", "split", "c1", 2, 3, "C"),
		flow("fa", "a1", "merge", 1, 0, false),
		flow("fc", "c1", "merge", 1, 2, false),
		flow("fm", "merge", "end", 1, 3, false),
	}
	return unit(objs, flows)
}

// splitOut is each flow leaving the split: its destination and its values.
func splitOut(t *testing.T, saved []byte) map[string][]string {
	t.Helper()
	g := graphOf(t, saved)
	normal, _ := g.outgoing(uid("split"))
	out := map[string][]string{}
	for _, f := range normal {
		values := enumFlowValues(f)
		sort.Strings(values)
		out[f.id] = values
	}
	return out
}

func valueCount(out map[string][]string) map[string]int {
	n := map[string]int{}
	for _, values := range out {
		for _, v := range values {
			n[v]++
		}
	}
	return n
}

// The issue's case: the stored values restated, branch by branch. Nothing is
// added; every value keeps the one flow it had.
func TestSetCaseValues_SameValuesOnASharedFlowAddNoFlow_3009(t *testing.T) {
	m, deps := newMutator(t, multiCaseUnit())
	values := [][]string{{"A", "B"}, {"C"}}
	if err := m.SetCaseValues(model.ID(uid("split")), paired(values, values), nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if deps.saved == nil {
		return
	}
	out := splitOut(t, deps.saved)
	if len(out) != 2 {
		t.Errorf("%d flows leave the split, want the stored 2: %v", len(out), out)
	}
	for v, n := range valueCount(out) {
		if n != 1 {
			t.Errorf("%s is on %d flows, want 1: %v", v, n, out)
		}
	}
	if got := out[uid("fAB")]; len(got) != 2 {
		t.Errorf("the shared flow carries %v, want A and B", got)
	}
}

// A value joins the shared flow's branch: it is put on that flow, and its
// own flow goes.
func TestSetCaseValues_ValueJoinsASharedFlow_3009(t *testing.T) {
	m, deps := newMutator(t, multiCaseUnit())
	branches := paired([][]string{{"A", "B"}}, [][]string{{"A", "B", "C"}})
	if err := m.SetCaseValues(model.ID(uid("split")), branches, nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	out := splitOut(t, deps.saved)
	if len(out) != 1 || len(out[uid("fAB")]) != 3 {
		t.Errorf("want the shared flow alone, carrying A, B and C: %v", out)
	}
}

// A value leaves the shared flow for another branch: it gets a flow of its
// own, and the shared flow keeps the value that stays.
func TestSetCaseValues_ValueLeavesASharedFlow_3009(t *testing.T) {
	m, deps := newMutator(t, multiCaseUnit())
	values := [][]string{{"A", "B"}, {"C"}}
	if err := m.SetCaseValues(model.ID(uid("split")), paired(values, [][]string{{"A"}, {"C", "B"}}), nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	out := splitOut(t, deps.saved)
	if got := out[uid("fAB")]; len(got) != 1 || got[0] != "A" {
		t.Errorf("the shared flow carries %v, want A alone", got)
	}
	for v, n := range valueCount(out) {
		if n != 1 {
			t.Errorf("%s is on %d flows, want 1: %v", v, n, out)
		}
	}
	if valueCount(out)["B"] != 1 {
		t.Errorf("B lost its flow: %v", out)
	}
}

// A value no branch declares leaves the shared flow; the flow stays for the
// value that remains.
func TestSetCaseValues_DroppedValueLeavesTheOthersOnTheirFlow_3009(t *testing.T) {
	m, deps := newMutator(t, multiCaseUnit())
	values := [][]string{{"A", "B"}, {"C"}}
	if err := m.SetCaseValues(model.ID(uid("split")), paired(values, [][]string{{"A"}, {"C"}}), nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	out := splitOut(t, deps.saved)
	if got, ok := out[uid("fAB")]; !ok || len(got) != 1 || got[0] != "A" {
		t.Errorf("the shared flow carries %v (present %v), want A alone", got, ok)
	}
}
