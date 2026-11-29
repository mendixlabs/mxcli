// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2623: Call ML model described as a comment ("-- Unsupported
// action: Microflows$MLModelCallAction"), so describe → exec removed it. It
// now has a statement, builds the action and describes back to itself.
const mlModelHeader = "create microflow M.ACT_Predict ($inputObject: M.Input)\nbegin\n"

const mlModelStatements = `$outputObject = call ml model M.ML_model_mapping($inputObject);
call ml model M.ML_model_mapping($inputObject) on error continue;`

func TestMLModelCall_BuildAndDescribeRoundTrip_2623(t *testing.T) {
	src := mlModelHeader + "  " + strings.ReplaceAll(mlModelStatements, "\n", "\n  ") + "\n  return;\nend;"
	described, oc := describeFold(t, src)

	var got []*microflows.MLModelCallAction
	for _, obj := range oc.Objects {
		if aa, ok := obj.(*microflows.ActionActivity); ok {
			if m, ok := aa.Action.(*microflows.MLModelCallAction); ok {
				got = append(got, m)
			}
		}
	}
	if len(got) != 2 {
		t.Fatalf("got %d ML model calls, want 2:\n%s", len(got), described)
	}
	if m := got[0]; m.MappingDocument != "M.ML_model_mapping" || m.InputVariable != "inputObject" ||
		m.OutputVariable != "outputObject" || m.ErrorHandlingType != microflows.ErrorHandlingTypeRollback {
		t.Errorf("first call built %+v", m)
	}
	if m := got[1]; m.OutputVariable != "" || m.ErrorHandlingType != microflows.ErrorHandlingTypeContinue {
		t.Errorf("second call built %+v", m)
	}
	for _, line := range strings.Split(mlModelStatements, "\n") {
		if !strings.Contains(described, line) {
			t.Errorf("describe lost %q\n got:\n%s", line, described)
		}
	}
	if strings.Contains(described, "Unsupported") {
		t.Errorf("still described as unsupported:\n%s", described)
	}
	again, _ := describeFold(t, mlModelHeader+described+"\nend;")
	if again != described {
		t.Errorf("describe is not a fixed point\nfirst:\n%s\n\nsecond:\n%s", described, again)
	}
}

// check --references refuses a mapping that does not exist — mxbuild's CE1613
// "The selected ML model mapping … no longer exists" — and the builder types
// the output variable as the mapping's output entity.
func TestMLModelCall_ReferencesAndOutputType_2623(t *testing.T) {
	doc, err := bson.Marshal(bson.D{
		{Key: "$Type", Value: "MLMappings$MLMappingDocument"},
		{Key: "MlModelMappings", Value: bson.D{{Key: "Output", Value: bson.D{{Key: "Entity", Value: "M.Out"}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mod := &model.Module{BaseElement: model.BaseElement{ID: "m"}, Name: "M"}
	mb := &mock.MockBackend{
		IsConnectedFunc:     func() bool { return true },
		ListModulesFunc:     func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		GetModuleByNameFunc: func(string) (*model.Module, error) { return mod, nil },
		GetRawUnitByNameFunc: func(objectType, qn string) (*types.RawUnitInfo, error) {
			if objectType == "mlmapping" && qn == "M.Known" {
				return &types.RawUnitInfo{ID: "doc", Contents: doc}, nil
			}
			return nil, nil
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
	errs := func(call string) string {
		body := parsedFlowBody(t, "create microflow M.MF ($In: M.In)\nbegin\n  "+call+"\nend;")
		return strings.Join(validateFlowBodyReferences(ctx, body, newScriptContext()), "\n")
	}
	if got := errs(`$Out = call ml model M.Known($In);`); got != "" {
		t.Errorf("existing mapping: unexpected reference errors: %s", got)
	}
	if got := errs(`$Out = call ml model M.Missing($In);`); !strings.Contains(got, "ML model mapping not found: M.Missing") {
		t.Errorf("missing mapping: got %q", got)
	}

	fb := &flowBuilder{backend: mb}
	if got := fb.mlMappingOutputEntity("M.Known"); got != "M.Out" {
		t.Errorf("output entity = %q, want M.Out", got)
	}
}
