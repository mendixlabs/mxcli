// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// The action is written with the keys Studio Pro 11.18.0 stores — the target a
// Workflows$AdHocSubProcessWorkflowActivityTarget holding the activity's
// qualified name — and reads back unchanged (ako/mxcli#3229).
func TestActivateAdHocActivity_WritesStudioProKeys(t *testing.T) {
	in := &microflows.ActivateAdHocSubProcessActivityAction{
		ErrorHandlingType:  "Rollback",
		OutputVariableName: "IsActivityActivated",
		WorkflowVariable:   "Workflow",
		TargetActivity:     "MyModule.WF_ResolveClaim.callMicroflow4",
	}
	raw, err := (&codec.Encoder{}).Encode(microflowActionToGen(in))
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	m := docMap(doc)
	if m["$Type"] != "Microflows$ActivateAdHocSubProcessActivityAction" || m["WorkflowVariable"] != "Workflow" ||
		m["OutputVariableName"] != "IsActivityActivated" || m["ErrorHandlingType"] != "Rollback" {
		t.Errorf("stored %v", doc)
	}
	target, ok := m["TargetActivity"].(bson.D)
	if !ok {
		t.Fatalf("TargetActivity = %#v", m["TargetActivity"])
	}
	tm := docMap(target)
	if tm["$Type"] != "Workflows$AdHocSubProcessWorkflowActivityTarget" || tm["Activity"] != in.TargetActivity {
		t.Errorf("target = %v", target)
	}

	el, err := codec.NewDecoder(codec.DefaultRegistry).Decode(bson.Raw(raw))
	if err != nil {
		t.Fatal(err)
	}
	out, ok := actionFromGen(el).(*microflows.ActivateAdHocSubProcessActivityAction)
	if !ok {
		t.Fatalf("read back as %T", actionFromGen(el))
	}
	in.ID = out.ID
	if *out != *in {
		t.Errorf("read back %+v, want %+v", out, in)
	}
}

func docMap(d bson.D) map[string]any {
	m := map[string]any{}
	for _, e := range d {
		m[e.Key] = e.Value
	}
	return m
}
