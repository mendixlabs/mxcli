// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2703: the two microflow actions behind the workflow "jump to"
// feature (Marketplace WorkflowCommons' ACT_Workflow_JumpTo and
// ACT_WorkflowJumpToDetails_Apply) had no reader and no writer, so describe
// printed `-- Unsupported action` and the flow could not be rebuilt from MDL.
//
// Each is written with exactly the keys Studio Pro stores in Marketplace
// WorkflowCommons 4.12.0 (ErrorHandlingType, OutputVariableName and the input
// variable) and reads back unchanged. gen binds Apply's output as
// "VariableName", which the model does not use: under that key mxbuild 11.17
// does not see the output variable.
func TestJumpToOptionActions_WriteStoredKeysAndRoundTrip(t *testing.T) {
	for _, c := range []struct {
		name     string
		action   microflows.MicroflowAction
		wantKeys []string
		wantVals map[string]string
	}{
		{
			name: "generate jump to options",
			action: &microflows.GenerateJumpToOptionsAction{
				ErrorHandlingType:  microflows.ErrorHandlingTypeRollback,
				OutputVariableName: "WorkflowJumpToDetails",
				WorkflowVariable:   "Workflow",
			},
			wantKeys: []string{"$ID", "$Type", "ErrorHandlingType", "OutputVariableName", "WorkflowVariable"},
			wantVals: map[string]string{
				"$Type":              "Microflows$GenerateJumpToOptionsAction",
				"ErrorHandlingType":  "Rollback",
				"OutputVariableName": "WorkflowJumpToDetails",
				"WorkflowVariable":   "Workflow",
			},
		},
		{
			name: "apply jump to option",
			action: &microflows.ApplyJumpToOptionAction{
				ErrorHandlingType:             microflows.ErrorHandlingTypeCustomWithoutRollback,
				OutputVariableName:            "Result",
				WorkflowJumpToDetailsVariable: "WorkflowJumpToDetails",
			},
			wantKeys: []string{"$ID", "$Type", "ErrorHandlingType", "OutputVariableName", "WorkflowJumpToDetailsVariable"},
			wantVals: map[string]string{
				"$Type":                         "Microflows$ApplyJumpToOptionAction",
				"ErrorHandlingType":             "CustomWithoutRollBack",
				"OutputVariableName":            "Result",
				"WorkflowJumpToDetailsVariable": "WorkflowJumpToDetails",
			},
		},
		{
			// WorkflowCommons 4.12.0 ACT_WorkflowJumpToDetails_Apply: Studio Pro
			// stores the unused output as an empty OutputVariableName.
			name: "apply jump to option, no output",
			action: &microflows.ApplyJumpToOptionAction{
				ErrorHandlingType:             microflows.ErrorHandlingTypeRollback,
				WorkflowJumpToDetailsVariable: "WorkflowJumpToDetails",
			},
			wantKeys: []string{"$ID", "$Type", "ErrorHandlingType", "OutputVariableName", "WorkflowJumpToDetailsVariable"},
			wantVals: map[string]string{
				"OutputVariableName":            "",
				"WorkflowJumpToDetailsVariable": "WorkflowJumpToDetails",
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := microflowActionToGen(c.action)
			if g == nil {
				t.Fatalf("%T is not written: the activity would be saved with no action", c.action)
			}
			enc, err := (&codec.Encoder{}).Encode(g)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			raw := bson.Raw(enc)
			elems, err := raw.Elements()
			if err != nil {
				t.Fatal(err)
			}
			var keys []string
			for _, e := range elems {
				keys = append(keys, e.Key())
			}
			if !reflect.DeepEqual(keys, c.wantKeys) {
				t.Errorf("keys = %v, want %v", keys, c.wantKeys)
			}
			for k, want := range c.wantVals {
				if got, _ := raw.Lookup(k).StringValueOK(); got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}

			activity := &microflows.ActionActivity{Action: c.action}
			activity.ID = model.ID("act-1")
			mf := &microflows.Microflow{
				Name:             "ACT_Workflow_JumpTo",
				ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{activity}},
			}
			mf.ID = model.ID("mf-1")
			got := roundTripMicroflow(t, mf)
			var back microflows.MicroflowAction
			for _, obj := range got.ObjectCollection.Objects {
				if aa, ok := obj.(*microflows.ActionActivity); ok {
					back = aa.Action
				}
			}
			want := reflect.ValueOf(c.action).Elem().Interface()
			if back == nil || reflect.TypeOf(back) != reflect.TypeOf(c.action) {
				t.Fatalf("read back %T, want %T", back, c.action)
			}
			gotV := reflect.ValueOf(back).Elem()
			gotV.FieldByName("BaseElement").Set(reflect.ValueOf(model.BaseElement{}))
			if !reflect.DeepEqual(gotV.Interface(), want) {
				t.Errorf("read back %+v, want %+v", gotV.Interface(), want)
			}
		})
	}
}
