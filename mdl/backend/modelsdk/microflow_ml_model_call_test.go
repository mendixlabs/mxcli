// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"sort"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2623: Call ML model as Studio Pro 11.12.4 stores it (the issue's
// BSON): no ModelCall part — deleted in 9.18 — and the output variable under
// VariableName.
var studioProMLModelCallKeys = []string{"$ID", "$Type", "ErrorHandlingType", "InputVariableName", "MlMappingDocument", "VariableName"}

func TestMLModelCallActionWritesStudioProShape_2623(t *testing.T) {
	a := &microflows.MLModelCallAction{
		MappingDocument: "TestParsingModule.ML_model_mapping",
		InputVariable:   "inputObject",
		OutputVariable:  "outputObject",
	}
	a.ID = model.ID("aaaaaaaa-0000-0000-0000-000000000002")
	raw := encodeMeterAction(t, a)
	elems, _ := raw.Elements()
	var keys []string
	for _, e := range elems {
		keys = append(keys, e.Key())
	}
	sort.Strings(keys)
	if got, want := strings.Join(keys, ","), strings.Join(studioProMLModelCallKeys, ","); got != want {
		t.Errorf("keys = %s, want Studio Pro's %s", got, want)
	}
	for k, want := range map[string]string{
		"$Type":             "Microflows$MLModelCallAction",
		"ErrorHandlingType": "Rollback",
		"InputVariableName": "inputObject",
		"MlMappingDocument": "TestParsingModule.ML_model_mapping",
		"VariableName":      "outputObject",
	} {
		if got := raw.Lookup(k).StringValue(); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}

	// And it reads back as what was written.
	back := readActionFromRaw(t, raw)
	m, ok := back.(*microflows.MLModelCallAction)
	if !ok {
		t.Fatalf("read back %T, want *MLModelCallAction", back)
	}
	if m.MappingDocument != a.MappingDocument || m.InputVariable != a.InputVariable ||
		m.OutputVariable != a.OutputVariable || m.ErrorHandlingType != microflows.ErrorHandlingTypeRollback {
		t.Errorf("read back %+v, want %+v", m, a)
	}
}

func TestMLModelCallActionReadsStudioProBSON_2623(t *testing.T) {
	raw, err := bson.Marshal(bson.D{
		{Key: "$ID", Value: bson.Binary{Subtype: 3, Data: make([]byte, 16)}},
		{Key: "$Type", Value: "Microflows$MLModelCallAction"},
		{Key: "ErrorHandlingType", Value: "Continue"},
		{Key: "InputVariableName", Value: "inputObject"},
		{Key: "MlMappingDocument", Value: "TestParsingModule.ML_model_mapping"},
		{Key: "VariableName", Value: "outputObject"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m, ok := readActionFromRaw(t, raw).(*microflows.MLModelCallAction)
	if !ok || m.MappingDocument != "TestParsingModule.ML_model_mapping" || m.InputVariable != "inputObject" ||
		m.OutputVariable != "outputObject" || m.ErrorHandlingType != microflows.ErrorHandlingTypeContinue {
		t.Fatalf("read %+v", m)
	}
}

func readActionFromRaw(t *testing.T, raw bson.Raw) microflows.MicroflowAction {
	t.Helper()
	el, err := codec.NewDecoder(codec.DefaultRegistry).Decode(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	return actionFromGen(el)
}
