// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#2992: a rewrite of a Studio Pro-authored REST client kept nothing
// MDL cannot state. The end-to-end proof is the TestApp round trip
// (mdl/roundtrip, its Clients.OrdersRestClient allowlist entry removed); this
// pins the pairing rules.
func restCarryStored() bson.D {
	return bson.D{
		{Key: "$Type", Value: "Rest$ConsumedRestService"},
		{Key: "Name", Value: "Client"},
		{Key: "OpenApiFile", Value: bson.D{{Key: "$Type", Value: "Rest$OpenApiFile"}, {Key: "Content", Value: "{}"}}},
		{Key: "Operations", Value: bson.A{int32(3),
			bson.D{
				{Key: "$Type", Value: "Rest$RestOperation"},
				{Key: "Name", Value: "getOrder"},
				{Key: "Parameters", Value: bson.A{int32(3), bson.D{
					{Key: "Name", Value: "OrderId"},
					{Key: "TestValue", Value: bson.D{{Key: "$Type", Value: "Rest$StringValue"}, {Key: "Value", Value: "'2'"}}},
				}}},
				{Key: "ResponseHandling", Value: bson.D{{Key: "RootMappingElement", Value: bson.D{
					{Key: "ExposedName", Value: "Root"},
					{Key: "JsonPath", Value: "(Object)"},
					{Key: "Children", Value: bson.A{int32(2),
						bson.D{{Key: "ExposedName", Value: "Code"}, {Key: "JsonPath", Value: "(Object)|error|code"}, {Key: "OriginalValue", Value: `"404"`}},
					}},
				}}}},
				{Key: "Tags", Value: bson.A{int32(1), "order"}},
			},
		}},
	}
}

func restCarryFresh(opName, childPath string) bson.D {
	return bson.D{
		{Key: "$Type", Value: "Rest$ConsumedRestService"},
		{Key: "Name", Value: "Client"},
		{Key: "Operations", Value: bson.A{int32(3),
			bson.D{
				{Key: "$Type", Value: "Rest$RestOperation"},
				{Key: "Name", Value: opName},
				{Key: "Parameters", Value: bson.A{int32(3), bson.D{{Key: "Name", Value: "OrderId"}}}},
				{Key: "ResponseHandling", Value: bson.D{{Key: "RootMappingElement", Value: bson.D{
					{Key: "ExposedName", Value: ""},
					{Key: "JsonPath", Value: "(Object)"},
					{Key: "Children", Value: bson.A{int32(2),
						bson.D{{Key: "ExposedName", Value: "code"}, {Key: "JsonPath", Value: childPath}, {Key: "OriginalValue", Value: ""}},
					}},
				}}}},
				{Key: "Tags", Value: bson.A{int32(1)}},
			},
		}},
	}
}

func carryRest(t *testing.T, fresh bson.D) bson.D {
	t.Helper()
	s, _ := bson.Marshal(restCarryStored())
	f, _ := bson.Marshal(fresh)
	out, err := carryStoredConsumedRestService(s, f)
	if err != nil {
		t.Fatal(err)
	}
	var d bson.D
	if err := bson.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func firstOp(d bson.D) bson.D { return listElements(docValue(d, "Operations"))[0] }

func rootOf(op bson.D) bson.D {
	rh, _ := docValue(op, "ResponseHandling").(bson.D)
	r, _ := docValue(rh, "RootMappingElement").(bson.D)
	return r
}

func TestCarryStoredConsumedRestService_KeepsWhatMDLCannotState_2992(t *testing.T) {
	d := carryRest(t, restCarryFresh("getOrder", "(Object)|error|code"))
	if f, _ := docValue(d, "OpenApiFile").(bson.D); docString(f, "Content") != "{}" {
		t.Errorf("OpenApiFile = %v, want the stored one", docValue(d, "OpenApiFile"))
	}
	if keys := []string{}; true {
		for _, e := range d {
			keys = append(keys, e.Key)
		}
		if keys[2] != "OpenApiFile" {
			t.Errorf("OpenApiFile is not in Studio Pro's key order: %v", keys)
		}
	}
	op := firstOp(d)
	if listLen(docValue(op, "Tags")) != 1 {
		t.Errorf("Tags = %v, want the stored tag", docValue(op, "Tags"))
	}
	p := listElements(docValue(op, "Parameters"))[0]
	if tv, _ := docValue(p, "TestValue").(bson.D); docString(tv, "Value") != "'2'" {
		t.Errorf("TestValue = %v, want '2'", docValue(p, "TestValue"))
	}
	root := rootOf(op)
	child := listElements(docValue(root, "Children"))[0]
	if docString(root, "ExposedName") != "Root" || docString(child, "ExposedName") != "Code" || docString(child, "OriginalValue") != `"404"` {
		t.Errorf("mapping names = root %q, child %q / %q", docString(root, "ExposedName"), docString(child, "ExposedName"), docString(child, "OriginalValue"))
	}
}

// What the statement changes has nothing stored to keep: a renamed operation
// is a new one, and a mapping element on another path is a new element.
func TestCarryStoredConsumedRestService_ChangedElementsKeepNothing_2992(t *testing.T) {
	op := firstOp(carryRest(t, restCarryFresh("getOrderV2", "(Object)|error|code")))
	if listLen(docValue(op, "Tags")) != 0 {
		t.Errorf("a new operation took the stored operation's tags: %v", docValue(op, "Tags"))
	}
	child := listElements(docValue(rootOf(firstOp(carryRest(t, restCarryFresh("getOrder", "(Object)|error|status")))), "Children"))[0]
	if docString(child, "ExposedName") != "code" || docString(child, "OriginalValue") != "" {
		t.Errorf("an element on a new path took the stored names: %q / %q", docString(child, "ExposedName"), docString(child, "OriginalValue"))
	}
}
