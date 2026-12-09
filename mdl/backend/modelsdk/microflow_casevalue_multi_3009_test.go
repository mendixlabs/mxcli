// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	genMf "github.com/mendixlabs/mxcli/modelsdk/gen/microflows"
	"github.com/mendixlabs/mxcli/sdk/microflows"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#3009: Studio Pro stores an enumeration split's flow with several
// values selected as one flow whose CaseValues list holds a case per value.
// The reader kept only the first, so describe printed one value per flow and
// a rebuild dropped the rest.
func TestCaseValues_StudioProMultiValueFlowReadsEveryValue_3009(t *testing.T) {
	enumCase := func(id, v string) bson.D {
		return bson.D{{Key: "$ID", Value: id}, {Key: "$Type", Value: "Microflows$EnumerationCase"}, {Key: "Value", Value: v}}
	}
	raw := mustMarshalFlow(bson.D{
		{Key: "$ID", Value: "flow-1"},
		{Key: "$Type", Value: "Microflows$SequenceFlow"},
		{Key: "CaseValues", Value: bson.A{int32(2),
			enumCase("c1", "TEXT"), enumCase("c2", "DATE"), enumCase("c3", "ENUMERATION"), enumCase("c4", "")}},
	})
	flow := decodeSequenceFlow(t, raw)
	var got []string
	if ec, ok := caseValueFromGen(flow).(*microflows.EnumerationCase); ok {
		got = append(got, ec.Value)
	}
	for _, cv := range extraCaseValuesFromGen(flow) {
		if ec, ok := cv.(*microflows.EnumerationCase); ok {
			got = append(got, ec.Value)
		}
	}
	want := []string{"TEXT", "DATE", "ENUMERATION", ""}
	if len(got) != len(want) {
		t.Fatalf("read values %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("value %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// The writer puts every value back on the flow's CaseValues list.
func TestCaseValues_MultiValueFlowWritesEveryValue_3009(t *testing.T) {
	f := &microflows.SequenceFlow{
		CaseValue:       &microflows.EnumerationCase{Value: "WHOLE_NUMBER"},
		ExtraCaseValues: []microflows.CaseValue{&microflows.EnumerationCase{Value: "DECIMAL_NUMBER"}},
	}
	g := sequenceFlowToGen(f, newestFlowVersion).(*genMf.SequenceFlow)
	var got []string
	for _, el := range g.CaseValuesItems() {
		if ec, ok := el.(*genMf.EnumerationCase); ok {
			got = append(got, ec.Value())
		}
	}
	if len(got) != 2 || got[0] != "WHOLE_NUMBER" || got[1] != "DECIMAL_NUMBER" {
		t.Errorf("wrote %q, want WHOLE_NUMBER and DECIMAL_NUMBER", got)
	}
}
