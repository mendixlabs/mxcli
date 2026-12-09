// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// PERF004 (ako/mxcli#1263): two lists matched with nested loops.

func ifSplit(expr string) *microflows.ExclusiveSplit {
	return &microflows.ExclusiveSplit{SplitCondition: &microflows.ExpressionSplitCondition{Expression: expr}}
}

func joins(objs ...microflows.MicroflowObject) []nestedLoopJoin {
	return findNestedLoopJoins(objs)
}

func TestNestedLoopJoin_MatchingTwoLists(t *testing.T) {
	// For every imported row, walk every existing customer to find its match.
	got := joins(
		dbRetrieve("Customers", "Shop.Customer", nil),
		loopOver("Imported", "Row",
			loopOver("Customers", "Customer",
				ifSplit("$Customer/Code = $Row/Code"),
				set("Found", "$Customer"),
			),
		),
	)
	want := []nestedLoopJoin{{outer: "Imported", outerItem: "Row", inner: "Customers", innerItem: "Customer"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestNestedLoopJoin_DeeperInnerLoopCounts(t *testing.T) {
	got := joins(loopOver("A", "a",
		ifSplit("$a/Active"),
		loopOver("B", "b", ifSplit("$b/Key = $a/Key")),
	))
	if len(got) != 1 {
		t.Fatalf("got %+v, want one join", got)
	}
}

func TestNestedLoopJoin_Silent(t *testing.T) {
	for name, objs := range map[string][]microflows.MicroflowObject{
		"children retrieved per item": {
			loopOver("Orders", "Order",
				act(&microflows.RetrieveAction{OutputVariable: "Lines", Source: &microflows.AssociationRetrieveSource{StartVariable: "Order", AssociationQualifiedName: "Shop.Line_Order"}}),
				loopOver("Lines", "Line", ifSplit("$Line/Qty > $Order/MinQty")),
			),
		},
		"list built per item": {
			loopOver("Orders", "Order",
				act(&microflows.CreateListAction{OutputVariable: "Tmp"}),
				loopOver("Tmp", "T", ifSplit("$T/Key = $Order/Key")),
			),
		},
		"no decision comparing the two": {
			loopOver("A", "a", loopOver("B", "b", ifSplit("$b/Active"), set("X", "$a/Name"))),
		},
		"decision on the outer item only": {
			loopOver("A", "a", loopOver("B", "b", ifSplit("$a/Active"))),
		},
		"a single loop": {
			loopOver("A", "a", ifSplit("$a/Key = $Other/Key")),
		},
		"a variable whose name starts like the item": {
			loopOver("A", "a", loopOver("B", "b", ifSplit("$b/Key = $ab/Key"))),
		},
	} {
		if got := joins(objs...); len(got) != 0 {
			t.Errorf("%s: got %+v, want silence", name, got)
		}
	}
}

func TestProducedVariables(t *testing.T) {
	for name, tc := range map[string]struct {
		action microflows.MicroflowAction
		want   []string
	}{
		"retrieve":       {&microflows.RetrieveAction{OutputVariable: "L"}, []string{"L"}},
		"microflow call": {&microflows.MicroflowCallAction{ResultVariableName: "R"}, []string{"R"}},
		"change list":    {&microflows.ChangeListAction{ChangeVariable: "L"}, []string{"L"}},
		"rest operation": {&microflows.RestOperationCallAction{OutputVariable: &microflows.RestOutputVar{VariableName: "Resp"}}, []string{"Resp"}},
		"nothing":        {&microflows.LogMessageAction{}, nil},
	} {
		if got := producedVariables(tc.action); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}
