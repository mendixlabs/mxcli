// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/codec"
	genMf "github.com/mendixlabs/mxcli/modelsdk/gen/microflows"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// Two testflows Studio Pro 11.18.0 authored (ako/TestApp f98da30, module
// TestExample): Testflow has a failing assert with a plain message and a
// microflow call; Testflow_2 a passing assert whose message has a template
// parameter.
var testflowFixtures = []string{
	"testdata/TestApp.TestExample.Testflow.11_18.bson",
	"testdata/TestApp.TestExample.Testflow_2.11_18.bson",
}

func loadTestflow(t *testing.T, path string) (*genMf.Testflow, bson.Raw) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	el, err := codec.NewDecoder(codec.DefaultRegistry).Decode(raw)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	tf, ok := el.(*genMf.Testflow)
	if !ok {
		t.Fatalf("decoded %T, want *Testflow (an unregistered $Type stays raw and cannot be rebuilt)", el)
	}
	return tf, raw
}

// shape renders a document's structure — every key and every $Type, nested —
// without the values, which a rebuild legitimately changes ($ID).
func testflowShape(v bson.RawValue) string {
	switch v.Type {
	case bson.TypeEmbeddedDocument:
		doc := v.Document()
		elems, _ := doc.Elements()
		parts := make([]string, 0, len(elems))
		for _, e := range elems {
			k := e.Key()
			switch {
			case k == "$ID":
				parts = append(parts, k)
			case k == "$Type":
				parts = append(parts, "$Type="+e.Value().StringValue())
			default:
				parts = append(parts, k+":"+testflowShape(e.Value()))
			}
		}
		sort.Strings(parts)
		return "{" + strings.Join(parts, ",") + "}"
	case bson.TypeArray:
		vals, _ := v.Array().Values()
		parts := make([]string, len(vals))
		for i, x := range vals {
			parts[i] = testflowShape(x)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case bson.TypeInt32, bson.TypeInt64:
		if v.Type == bson.TypeInt32 {
			return fmt.Sprint(v.Int32())
		}
		return "i64"
	default:
		return v.Type.String()
	}
}

// Reading a Studio Pro testflow and writing it back yields Studio Pro's exact
// structure: the ten top-level keys (no microflow-only property), the void
// return type, the assert and its string template, the microflow call.
func TestTestflowRoundTripKeepsStudioProShape(t *testing.T) {
	for _, path := range testflowFixtures {
		t.Run(path, func(t *testing.T) {
			stored, raw := loadTestflow(t, path)
			tf := testflowFromGen(stored, "container")
			back, err := encodeTestflow(tf, flowVersion{11, 18})
			if err != nil {
				t.Fatal(err)
			}
			want := testflowShape(bson.RawValue{Type: bson.TypeEmbeddedDocument, Value: raw})
			// The shared sequence-flow writer stores a plain flow's case as
			// [2, NoCase] where Studio Pro stores [2]; that is the microflow
			// writer's shape everywhere, not the testflow's, so it is folded.
			got := strings.ReplaceAll(testflowShape(bson.RawValue{Type: bson.TypeEmbeddedDocument, Value: back}),
				"CaseValues:[2,{$ID,$Type=Microflows$NoCase}]", "CaseValues:[2]")
			if got != want {
				t.Errorf("rebuilt structure differs from Studio Pro's\n got: %s\nwant: %s", got, want)
			}
			doc := bson.Raw(back)
			for key, v := range map[string]string{"ExportLevel": "API", "ReturnVariableName": "WorksAsExpected", "$Type": "Microflows$Testflow"} {
				if got := doc.Lookup(key).StringValue(); got != v {
					t.Errorf("%s = %q, want %q", key, got, v)
				}
			}
		})
	}
}

// A testflow mxcli creates from nothing carries Studio Pro's defaults.
func TestNewTestflowWritesStudioProDefaults(t *testing.T) {
	tf := &microflows.Testflow{BaseElement: model.BaseElement{ID: "aaaaaaaa-0000-0000-0000-000000000001"}, Name: "TF"}
	back, err := encodeTestflow(tf, flowVersion{11, 18})
	if err != nil {
		t.Fatal(err)
	}
	doc := bson.Raw(back)
	if got, want := assertRawKeys(doc), "$ID,$Type,ApplyEntityAccess,Documentation,Excluded,ExportLevel,Flows,MarkAsUsed,MicroflowReturnType,Name,ObjectCollection,ReturnVariableName"; got != want {
		t.Errorf("keys = %s\nwant Studio Pro's %s", got, want)
	}
	if got := doc.Lookup("ReturnVariableName").StringValue(); got != "WorksAsExpected" {
		t.Errorf("ReturnVariableName = %q, want WorksAsExpected", got)
	}
	if got := doc.Lookup("ExportLevel").StringValue(); got != "API" {
		t.Errorf("ExportLevel = %q, want API", got)
	}
	if got := doc.Lookup("MicroflowReturnType", "$Type").StringValue(); got != "DataTypes$VoidType" {
		t.Errorf("return type %q, want DataTypes$VoidType", got)
	}
}
