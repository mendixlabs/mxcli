// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#2798: ALTER's page builder must know the stored document's
// primitive parameters, so the mutator has to report them. ParamScope lists
// only the entity-typed ones.
func TestPrimitiveParameterNamesListsOnlyPrimitiveParameters(t *testing.T) {
	m := &Mutator{rawData: bson.D{
		{Key: "Parameters", Value: bson.A{
			int32(2),
			bson.D{
				{Key: "$ID", Value: makeBsonID(0x01)},
				{Key: "$Type", Value: "Forms$SnippetParameter"},
				{Key: "Name", Value: "Title"},
				{Key: "ParameterType", Value: bson.D{{Key: "$ID", Value: makeBsonID(0x02)}, {Key: "$Type", Value: "DataTypes$StringType"}}},
			},
			bson.D{
				{Key: "$ID", Value: makeBsonID(0x03)},
				{Key: "$Type", Value: "Forms$SnippetParameter"},
				{Key: "Name", Value: "Order"},
				{Key: "ParameterType", Value: bson.D{{Key: "$ID", Value: makeBsonID(0x04)}, {Key: "$Type", Value: "DataTypes$ObjectType"}, {Key: "Entity", Value: "Shop.Order"}}},
			},
		}},
	}}
	got := m.PrimitiveParameterNames()
	if len(got) != 1 || got[0] != "Title" {
		t.Errorf("PrimitiveParameterNames() = %v, want [Title]", got)
	}
}
