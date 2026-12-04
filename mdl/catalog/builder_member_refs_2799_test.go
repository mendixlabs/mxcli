// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"reflect"
	"sort"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#2799 (mendixlabs/mxcli#2048), rows 4 and 6: an import mapping's
// find-by microflow and a value converter had no edge from the mapping, and no
// refs row targeted a CONSTANT outside the agent documents — `@Mod.Const` in an
// expression, a REST client's constant value, a task queue's thread count.

func refs2799Index() *memberRefIndex {
	idx := entityTypeRefsIndex()
	idx.microflows = map[string]bool{"Shop.FindOrder": true, "Shop.ToUpper": true}
	idx.constants = map[string]bool{"Shop.ApiUrl": true, "Shop.Threads": true, "Shop.Token": true}
	return idx
}

func edges2799(t *testing.T, doc bson.D, sourceType string) []string {
	t.Helper()
	raw, err := bson.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, e := range memberRefsInUnit(raw, sourceType, refs2799Index()) {
		got = append(got, e.RefKind+" "+e.TargetType+" "+e.TargetName)
	}
	sort.Strings(got)
	return got
}

func TestMappingMicroflowCallEdges_Issue2799(t *testing.T) {
	mapping := bson.D{
		{Key: "$Type", Value: "ImportMappings$ImportMapping"},
		{Key: "Name", Value: "IMM_Order"},
		{Key: "Elements", Value: objs(bson.D{
			{Key: "$Type", Value: "ImportMappings$ObjectMappingElement"},
			{Key: "Entity", Value: "Shop.Order"},
			{Key: "ObjectHandling", Value: "Find"},
			{Key: "MappingMicroflowCall", Value: bson.D{
				{Key: "$Type", Value: "ImportMappings$MappingMicroflowCall"},
				{Key: "Microflow", Value: "Shop.FindOrder"},
				{Key: "ParameterMappings", Value: objs(bson.D{
					{Key: "$Type", Value: "ImportMappings$MappingMicroflowParameter"},
					{Key: "Parameter", Value: "Shop.FindOrder.Id"},
				})},
			}},
			{Key: "Children", Value: objs(bson.D{
				{Key: "$Type", Value: "ImportMappings$ValueMappingElement"},
				{Key: "Attribute", Value: "Shop.Order.Total"},
				{Key: "Converter", Value: "Shop.ToUpper"},
			})},
		})},
	}
	got := edges2799(t, mapping, RefObjectImportMapping)
	want := []string{
		"call MICROFLOW Shop.FindOrder",
		"call MICROFLOW Shop.ToUpper",
		"mapping ENTITY Shop.Order",
		"member ATTRIBUTE Shop.Order.Total",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("edges = %v\nwant    %v", got, want)
	}

	// Control: a microflow name in a page is the typed passes' to emit (an
	// action, a datasource); the raw walk must not add a second `call` edge.
	page := bson.D{
		{Key: "$Type", Value: "Forms$Page"},
		{Key: "Name", Value: "P"},
		{Key: "Widget", Value: bson.D{{Key: "$Type", Value: "Forms$MicroflowSettings"}, {Key: "Microflow", Value: "Shop.FindOrder"}}},
	}
	if got := edges2799(t, page, RefObjectPage); len(got) != 0 {
		t.Errorf("page edges = %v, want none from the raw walk", got)
	}
}

func TestConstantReadEdges_Issue2799(t *testing.T) {
	flow := bson.D{
		{Key: "$Type", Value: "Microflows$Microflow"},
		{Key: "Name", Value: "Flow"},
		{Key: "ObjectCollection", Value: bson.D{{Key: "Objects", Value: objs(
			bson.D{{Key: "$Type", Value: "Microflows$ActionActivity"}, {Key: "Action", Value: bson.D{
				{Key: "$Type", Value: "Microflows$CreateVariableAction"},
				// read in an expression, next to a name that is no constant
				{Key: "InitialValue", Value: "@Shop.ApiUrl + '/orders' + @Shop.Missing"},
			}}},
			bson.D{{Key: "$Type", Value: "Microflows$ActionActivity"}, {Key: "Action", Value: bson.D{
				{Key: "$Type", Value: "Microflows$RestCallAction"},
				// a form-data part whose value is a constant, stored by name
				{Key: "Value", Value: bson.D{{Key: "$Type", Value: "Rest$ConstantValue"}, {Key: "Value", Value: "Shop.Token"}}},
			}}},
		)}}},
		// prose that mentions a constant is not a read of it
		{Key: "Documentation", Value: "Reads @Shop.Threads at startup"},
	}
	want := []string{"read CONSTANT Shop.ApiUrl", "read CONSTANT Shop.Token"}
	if got := edges2799(t, flow, RefObjectMicroflow); !reflect.DeepEqual(got, want) {
		t.Errorf("microflow edges = %v\nwant              %v", got, want)
	}

	queue := bson.D{
		{Key: "$Type", Value: "Queues$Queue"},
		{Key: "Name", Value: "Q"},
		{Key: "Config", Value: bson.D{{Key: "$Type", Value: "Queues$BasicQueueConfig"}, {Key: "ParallelismExpression", Value: "@Shop.Threads"}}},
	}
	if got := edges2799(t, queue, RefObjectTaskQueue); !reflect.DeepEqual(got, []string{"read CONSTANT Shop.Threads"}) {
		t.Errorf("task queue edges = %v, want the thread-count constant", got)
	}
}
