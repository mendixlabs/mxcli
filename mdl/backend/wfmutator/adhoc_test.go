// SPDX-License-Identifier: Apache-2.0

package wfmutator

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// makeWfAdHoc builds an ad-hoc sub-process (Mendix 11.18) as Studio Pro stores
// one: each flow sits in a container of FlowContainers, not in an outcome.
func makeWfAdHoc(name string, flows ...[]bson.D) bson.D {
	containers := bson.A{int32(2)}
	for _, acts := range flows {
		arr := bson.A{int32(3)}
		for _, a := range acts {
			arr = append(arr, a)
		}
		containers = append(containers, bson.D{
			{Key: "$Type", Value: "Workflows$FlowContainer"},
			{Key: "Flow", Value: bson.D{
				{Key: "$Type", Value: "Workflows$Flow"},
				{Key: "Activities", Value: arr},
			}},
		})
	}
	return append(makeWfActivity("Workflows$AdHocSubProcessActivity", "Ad-hoc sub-process", name),
		bson.E{Key: "FlowContainers", Value: containers})
}

func adHocFixture() *Mutator {
	return newMutator(makeWorkflowDoc(
		makeWfActivity("Workflows$CallMicroflowActivity", "Register", "register"),
		makeWfAdHoc("resolve",
			[]bson.D{makeWfActivityWithOutcomes("Photos", "photos",
				bson.D{
					{Key: "$Type", Value: "Workflows$BooleanConditionOutcome"},
					{Key: "Flow", Value: bson.D{
						{Key: "$Type", Value: "Workflows$Flow"},
						{Key: "Activities", Value: bson.A{int32(3),
							makeWfActivity("Workflows$CallMicroflowActivity", "Nested", "nested")}},
					}},
				})},
			[]bson.D{makeWfActivity("Workflows$CallMicroflowActivity", "Policy", "policy")},
		),
	))
}

// mainFlowNames lists the names of the main flow's activities in order.
func mainFlowNames(m *Mutator) string {
	var names []string
	for _, a := range bsonnav.DGetArrayElements(bsonnav.DGet(bsonnav.DGetDoc(m.rawData, "Flow"), "Activities")) {
		names = append(names, bsonnav.DGetString(a.(bson.D), "Name"))
	}
	return strings.Join(names, " ")
}

// A name used inside an ad-hoc sub-process is taken: an activity inserted
// under it was written with that name, and mx check 11.18.0 reported CE0495.
func TestAdHoc_InsertedNameIsDeduplicated(t *testing.T) {
	for _, name := range []string{"photos", "policy", "nested"} {
		m := adHocFixture()
		if err := m.InsertAfterActivity("register", 0, []workflows.WorkflowActivity{makeTestWorkflowActivity(name, "New")}); err != nil {
			t.Fatal(err)
		}
		if got, want := mainFlowNames(m), "register "+name+"_2 resolve"; got != want {
			t.Errorf("activities = %q, want %q", got, want)
		}
	}
}

// Everything inside a replaced activity goes with it, so its names are free:
// renaming the first activity of a flow would break the microflow action that
// activates it by name.
func TestAdHoc_ReplaceKeepsTheNamesInside(t *testing.T) {
	m := adHocFixture()
	in := &workflows.AdHocSubProcessActivity{Flows: []*workflows.Flow{
		{Activities: []workflows.WorkflowActivity{makeTestWorkflowActivity("photos", "Photos")}},
		{Activities: []workflows.WorkflowActivity{makeTestWorkflowActivity("policy", "Policy")}},
		{Activities: []workflows.WorkflowActivity{makeTestWorkflowActivity("nested", "Now a flow of its own")}},
		{Activities: []workflows.WorkflowActivity{makeTestWorkflowActivity("register", "Taken outside")}},
	}}
	in.Name = "resolve"
	if err := m.ReplaceActivity("resolve", 0, []workflows.WorkflowActivity{in}); err != nil {
		t.Fatal(err)
	}
	got := []string{in.Name}
	for _, f := range in.Flows {
		got = append(got, f.Activities[0].GetName())
	}
	if want := "resolve photos policy nested register_2"; strings.Join(got, " ") != want {
		t.Errorf("names = %q, want %q", strings.Join(got, " "), want)
	}
}

// ALTER WORKFLOW does not change the activities inside an ad-hoc sub-process,
// and says that rather than that the activity does not exist.
func TestAdHoc_TargetInsideIsExplained(t *testing.T) {
	check := func(op string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "inside ad-hoc sub-process 'resolve'") {
			t.Errorf("%s: err = %v, want it to name the ad-hoc sub-process", op, err)
		}
	}
	for _, ref := range []string{"policy", "Policy", "nested"} {
		m := adHocFixture()
		_, err := m.ResolveAlterTarget(backend.AlterTarget{Path: []string{ref}})
		check("resolve "+ref, err)
		check("drop "+ref, m.DropActivity(ref, 0))
		check("set "+ref, m.SetActivityProperty(ref, 0, "ANNOTATION", "x"))
	}

	m := adHocFixture()
	if _, err := m.ResolveAlterTarget(backend.AlterTarget{Path: []string{"nope"}}); err == nil || strings.Contains(err.Error(), "ad-hoc") {
		t.Errorf("a name used nowhere: err = %v, want a plain not found", err)
	}
	if err := m.DropActivity("resolve", 0); err != nil || mainFlowNames(m) != "register" {
		t.Errorf("dropping the ad-hoc sub-process itself: err = %v, activities = %q", err, mainFlowNames(m))
	}
}
