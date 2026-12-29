// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"slices"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/types"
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
	if a.CompletionCondition != "$WorkflowContext/Done\n" {
		t.Errorf("completion condition = %q, want it as stored", a.CompletionCondition)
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

// The writer stores an ad-hoc sub-process with the property set of mxbuild
// 11.18.0's metamodel — each flow in a FlowContainer, an empty boundary-event
// list — and the reader gives back what was written (ako/mxcli#3229).
func TestWriteAdHocSubProcess(t *testing.T) {
	call := func(name string) *workflows.Flow {
		c := &workflows.CallMicroflowTask{Microflow: "M.ACT_" + name}
		c.Name = name
		return &workflows.Flow{Activities: []workflows.WorkflowActivity{c}}
	}
	adhoc := &workflows.AdHocSubProcessActivity{
		CompletionCondition: "$WorkflowContext/Done",
		Flows:               []*workflows.Flow{call("First"), call("Second")},
	}
	adhoc.Name, adhoc.Caption, adhoc.Annotation = "resolve", "Resolve claim", "any order"
	wf := &workflows.Workflow{Name: "WF", Flow: &workflows.Flow{Activities: []workflows.WorkflowActivity{adhoc}}}

	raw, err := encodeWorkflow(wf, &types.ProjectVersion{MajorVersion: 11, MinorVersion: 18})
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	stored := findTyped(doc, "Workflows$AdHocSubProcessActivity")
	if stored == nil {
		t.Fatalf("no Workflows$AdHocSubProcessActivity in %v", doc)
	}
	var keys []string
	for _, e := range stored {
		keys = append(keys, e.Key)
	}
	want := []string{"$ID", "$Type", "Annotation", "BoundaryEvents", "Caption", "CompletionCondition", "FlowContainers", "Name", "PersistentId", "RelativeMiddlePoint", "Size"}
	// The empty mandatory list is appended last, as on every activity; the
	// property set is what counts.
	slices.Sort(keys)
	slices.Sort(want)
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Errorf("keys = %v\nwant   %v", keys, want)
	}
	for _, e := range stored {
		switch e.Key {
		case "BoundaryEvents":
			if a, ok := e.Value.(bson.A); !ok || len(a) != 1 || a[0] != int32(2) {
				t.Errorf("BoundaryEvents = %v, want [2]", e.Value)
			}
		case "FlowContainers":
			a, ok := e.Value.(bson.A)
			if !ok || len(a) != 3 || a[0] != int32(2) {
				t.Fatalf("FlowContainers = %v, want [2, c, c]", e.Value)
			}
			c := a[1].(bson.D)
			var ck []string
			for _, ce := range c {
				ck = append(ck, ce.Key)
			}
			if strings.Join(ck, ",") != "$ID,$Type,Flow,PersistentId" {
				t.Errorf("container keys = %v", ck)
			}
		}
	}

	g := genWf.NewWorkflow()
	g.InitFromRaw(bson.Raw(raw))
	back := workflowFromGen(g, "")
	a, ok := back.Flow.Activities[0].(*workflows.AdHocSubProcessActivity)
	if !ok {
		t.Fatalf("read back as %T", back.Flow.Activities[0])
	}
	if a.Name != "resolve" || a.Caption != "Resolve claim" || a.Annotation != "any order" || a.CompletionCondition != "$WorkflowContext/Done" || len(a.Flows) != 2 {
		t.Errorf("read back %+v", a)
	}
}

// findTyped returns the first document below v whose $Type is typ.
func findTyped(v any, typ string) bson.D {
	switch n := v.(type) {
	case bson.D:
		for _, e := range n {
			if e.Key == "$Type" && e.Value == typ {
				return n
			}
		}
		for _, e := range n {
			if r := findTyped(e.Value, typ); r != nil {
				return r
			}
		}
	case bson.A:
		for _, e := range n {
			if r := findTyped(e, typ); r != nil {
				return r
			}
		}
	}
	return nil
}
