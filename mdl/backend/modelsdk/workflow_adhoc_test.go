// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	genWf "github.com/mendixlabs/mxcli/modelsdk/gen/workflows"
	"github.com/mendixlabs/mxcli/sdk/workflows"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// The ad-hoc sub-process as Studio Pro 11.18.0 stores it. gen has no type for it
// or for its flow containers, so its flows are read off the raw document.
func TestReadAdHocSubProcess(t *testing.T) {
	container := func(id, activity string) bson.D {
		return bson.D{
			{Key: "$ID", Value: id},
			{Key: "$Type", Value: "Workflows$FlowContainer"},
			{Key: "Flow", Value: bson.D{
				{Key: "$ID", Value: id + "-flow"},
				{Key: "$Type", Value: "Workflows$Flow"},
				{Key: "Activities", Value: bson.A{int32(3), bson.D{
					{Key: "$ID", Value: id + "-act"},
					{Key: "$Type", Value: "Workflows$CallMicroflowTask"},
					{Key: "Name", Value: activity},
					{Key: "Microflow", Value: "M.ACT_" + activity},
				}}},
			}},
			{Key: "PersistentId", Value: id + "-persistent"},
		}
	}
	raw, err := bson.Marshal(bson.D{
		{Key: "$ID", Value: "wf"},
		{Key: "$Type", Value: "Workflows$Workflow"},
		{Key: "Name", Value: "WF"},
		{Key: "Flow", Value: bson.D{
			{Key: "$ID", Value: "flow"},
			{Key: "$Type", Value: "Workflows$Flow"},
			{Key: "Activities", Value: bson.A{int32(3), bson.D{
				{Key: "$ID", Value: "adhoc"},
				{Key: "$Type", Value: "Workflows$AdHocSubProcessActivity"},
				{Key: "Name", Value: "adHocSubProcess1"},
				{Key: "Caption", Value: "Collect"},
				{Key: "Annotation", Value: bson.D{
					{Key: "$ID", Value: "note"},
					{Key: "$Type", Value: "Workflows$Annotation"},
					{Key: "Description", Value: "any order"},
				}},
				{Key: "CompletionCondition", Value: "$WorkflowContext/Done\n"},
				{Key: "FlowContainers", Value: bson.A{int32(2), container("c1", "First"), container("c2", "Second")}},
			}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g := genWf.NewWorkflow()
	g.InitFromRaw(bson.Raw(raw))
	wf := workflowFromGen(g, "")

	if wf.Flow == nil || len(wf.Flow.Activities) != 1 {
		t.Fatalf("flow = %+v", wf.Flow)
	}
	a, ok := wf.Flow.Activities[0].(*workflows.AdHocSubProcessActivity)
	if !ok {
		t.Fatalf("read as %T", wf.Flow.Activities[0])
	}
	if a.Name != "adHocSubProcess1" || a.Caption != "Collect" || a.Annotation != "any order" {
		t.Errorf("base fields = %q %q %q", a.Name, a.Caption, a.Annotation)
	}
	if a.CompletionCondition != "$WorkflowContext/Done" {
		t.Errorf("completion condition = %q", a.CompletionCondition)
	}
	if len(a.Flows) != 2 {
		t.Fatalf("read %d flows, want 2", len(a.Flows))
	}
	for i, want := range []string{"M.ACT_First", "M.ACT_Second"} {
		call, ok := a.Flows[i].Activities[0].(*workflows.CallMicroflowTask)
		if !ok || call.Microflow != want {
			t.Errorf("flow %d = %#v, want a call to %s", i, a.Flows[i].Activities[0], want)
		}
	}
}
