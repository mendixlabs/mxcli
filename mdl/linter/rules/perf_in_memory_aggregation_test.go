// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// PERF003 (ako/mxcli#1263): aggregation done in the microflow that the
// database should do. Each firing shape has a control in the push-down shape,
// a retrieve whose list only one aggregate reads, which stays silent.

func dbRetrieve(out, entity string, rng *microflows.Range) *microflows.ActionActivity {
	return act(&microflows.RetrieveAction{
		OutputVariable: out,
		Source:         &microflows.DatabaseRetrieveSource{EntityQualifiedName: entity, Range: rng},
	})
}

func aggregate(in, out string, fn microflows.AggregateFunction) *microflows.ActionActivity {
	return act(&microflows.AggregateListAction{InputVariable: in, OutputVariable: out, Function: fn})
}

func loopOver(list, iterator string, body ...microflows.MicroflowObject) *microflows.LoopedActivity {
	return &microflows.LoopedActivity{
		LoopSource:       &microflows.IterableList{ListVariableName: list, VariableName: iterator},
		ObjectCollection: &microflows.MicroflowObjectCollection{Objects: body},
	}
}

func declare(name, value string) *microflows.ActionActivity {
	return act(&microflows.CreateVariableAction{VariableName: name, DataType: &microflows.DecimalType{}, InitialValue: value})
}

func set(name, value string) *microflows.ActionActivity {
	return act(&microflows.ChangeVariableAction{VariableName: name, Value: value})
}

func lintAggregation(objects ...microflows.MicroflowObject) []linter.Violation {
	oc := &microflows.MicroflowObjectCollection{Objects: objects}
	return findInMemoryAggregations(oc, testMicroflow(), NewInMemoryAggregationRule())
}

func TestInMemoryAggregation_AggregatePerLoopItem(t *testing.T) {
	// For each customer, retrieve their orders and count them: one query per
	// customer.
	got := lintAggregation(
		&microflows.StartEvent{},
		loopOver("Customers", "Customer",
			dbRetrieve("Orders", "Shop.Order", nil),
			aggregate("Orders", "OrderCount", microflows.AggregateFunctionCount),
		),
	)
	if len(got) != 1 {
		t.Fatalf("want 1 violation, got %d: %+v", len(got), got)
	}
	if got[0].RuleID != "PERF003" || !strings.Contains(got[0].Message, "one query per item") ||
		!strings.Contains(got[0].Message, "$Orders") || !strings.Contains(got[0].Message, "$Customers") {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestInMemoryAggregation_PushDownShapeIsSilent(t *testing.T) {
	// Control: a retrieve whose list only one aggregate reads, outside a loop.
	// The runtime runs it as one aggregate query.
	got := lintAggregation(
		&microflows.StartEvent{},
		dbRetrieve("Orders", "Shop.Order", nil),
		aggregate("Orders", "OrderCount", microflows.AggregateFunctionCount),
	)
	if len(got) != 0 {
		t.Fatalf("want no violation, got %+v", got)
	}
}

func TestInMemoryAggregation_AggregateInLoopOverAListRetrievedBefore(t *testing.T) {
	// Control: the aggregated list is retrieved once, outside the loop. No
	// query per item.
	got := lintAggregation(
		dbRetrieve("Orders", "Shop.Order", nil),
		loopOver("Customers", "Customer",
			aggregate("Orders", "OrderCount", microflows.AggregateFunctionCount),
		),
	)
	if len(got) != 0 {
		t.Fatalf("want no violation, got %+v", got)
	}
}

func TestInMemoryAggregation_AccumulatingLoop(t *testing.T) {
	// retrieve every order, then sum the amounts in a loop.
	got := lintAggregation(
		&microflows.StartEvent{},
		dbRetrieve("Orders", "Shop.Order", nil),
		declare("Total", "0"),
		loopOver("Orders", "Order",
			&microflows.ExclusiveSplit{},
			set("Total", "$Total + $Order/Amount"),
			&microflows.ExclusiveMerge{},
		),
		&microflows.EndEvent{ReturnValue: "$Total"},
	)
	if len(got) != 1 {
		t.Fatalf("want 1 violation, got %d: %+v", len(got), got)
	}
	if !strings.Contains(got[0].Message, "add up $Total") || !strings.Contains(got[0].Suggestion, "Aggregate list") {
		t.Errorf("message = %q, suggestion = %q", got[0].Message, got[0].Suggestion)
	}
}

func TestInMemoryAggregation_LoopDoingOtherWorkIsSilent(t *testing.T) {
	// Control: the loop changes each order as well, so the rows are needed and
	// the running total costs nothing extra.
	got := lintAggregation(
		dbRetrieve("Orders", "Shop.Order", nil),
		declare("Total", "0"),
		loopOver("Orders", "Order",
			set("Total", "$Total + $Order/Amount"),
			act(&microflows.ChangeObjectAction{ChangeVariable: "Order"}),
		),
	)
	if len(got) != 0 {
		t.Fatalf("want no violation, got %+v", got)
	}
}

func TestInMemoryAggregation_LoopOverAParameterIsSilent(t *testing.T) {
	// Control: the list is not retrieved from the database here.
	got := lintAggregation(
		declare("Total", "0"),
		loopOver("Orders", "Order", set("Total", "$Total + $Order/Amount")),
	)
	if len(got) != 0 {
		t.Fatalf("want no violation, got %+v", got)
	}
}

func TestInMemoryAggregation_BoundedAndSingleRetrievesAreSilent(t *testing.T) {
	// Control: a retrieve of the first object, or of a fixed number of rows.
	for _, rng := range []*microflows.Range{
		{RangeType: microflows.RangeTypeFirst},
		{RangeType: microflows.RangeTypeCustom, Limit: "10"},
	} {
		got := lintAggregation(
			dbRetrieve("Orders", "Shop.Order", rng),
			declare("Total", "0"),
			loopOver("Orders", "Order", set("Total", "$Total + $Order/Amount")),
		)
		if len(got) != 0 {
			t.Fatalf("range %+v: want no violation, got %+v", rng, got)
		}
	}
}

func TestInMemoryAggregation_AssignmentWithoutSelfReferenceIsSilent(t *testing.T) {
	// Control: keeping the last order is not an aggregation, and `$TotalX` is
	// not a reference to `$Total`.
	got := lintAggregation(
		dbRetrieve("Orders", "Shop.Order", nil),
		declare("Total", "0"),
		loopOver("Orders", "Order", set("Total", "$TotalX + 1")),
	)
	if len(got) != 0 {
		t.Fatalf("want no violation, got %+v", got)
	}
}

func TestInMemoryAggregation_RetrieveInLoopWithoutAggregateIsSilent(t *testing.T) {
	// Control: a retrieve per item that is not aggregated is a query per item,
	// but not this rule's question; nothing here is computed in memory.
	got := lintAggregation(
		loopOver("Customers", "Customer",
			dbRetrieve("Orders", "Shop.Order", nil),
			act(&microflows.ChangeObjectAction{ChangeVariable: "Customer"}),
		),
	)
	if len(got) != 0 {
		t.Fatalf("want no violation, got %+v", got)
	}
}
