// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// PERF002 (ako/mxcli#1263): a round trip per loop item.

func perIterationWhats(objects ...microflows.MicroflowObject) []string {
	var out []string
	for _, f := range findQueriesPerIteration(objects) {
		out = append(out, f.what+" @ "+f.loop)
	}
	return out
}

func TestQueryPerIteration_TheReportedRepro(t *testing.T) {
	// The upstream report: a retrieve, a call and a delete per guest, and
	// lint said nothing.
	got := perIterationWhats(
		dbRetrieve("Guests", "ModA.Guest", nil),
		loopOver("Guests", "G",
			dbRetrieve("Groups", "ModA.GuestGroup", nil),
			act(&microflows.MicroflowCallAction{}),
			act(&microflows.DeleteObjectAction{DeleteVariable: "G"}),
		),
	)
	want := []string{
		"retrieves ModA.GuestGroup from the database @ $Guests",
		"deletes $G @ $Guests",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestQueryPerIteration_ExternalCalls(t *testing.T) {
	got := perIterationWhats(loopOver("Orders", "O",
		act(&microflows.RestOperationCallAction{Operation: "Shop.Api.PostOrder"}),
		act(&microflows.RestCallAction{}),
		act(&microflows.WebServiceCallAction{}),
		act(&microflows.CallExternalAction{Name: "Approve"}),
		act(&microflows.SendExternalObjectAction{Variable: "O"}),
		act(&microflows.ExecuteDatabaseQueryAction{Query: "Shop.Db.Stock"}),
	))
	if len(got) != 6 {
		t.Fatalf("got %d findings, want 6: %v", len(got), got)
	}
}

func TestQueryPerIteration_SingleObjectRetrieveCounts(t *testing.T) {
	// One object per item is still a query per item.
	got := perIterationWhats(loopOver("Lines", "L",
		dbRetrieve("Product", "Shop.Product", &microflows.Range{RangeType: microflows.RangeTypeFirst}),
	))
	if len(got) != 1 {
		t.Fatalf("got %v, want one finding", got)
	}
}

func TestQueryPerIteration_NestedLoopReportsOnce(t *testing.T) {
	got := perIterationWhats(loopOver("Customers", "C",
		loopOver("Orders", "O", dbRetrieve("Lines", "Shop.Line", nil)),
	))
	if want := []string{"retrieves Shop.Line from the database @ $Orders"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestQueryPerIteration_Silent(t *testing.T) {
	for name, objs := range map[string][]microflows.MicroflowObject{
		"retrieve before the loop": {
			dbRetrieve("Orders", "Shop.Order", nil),
			loopOver("Orders", "O", set("X", "1")),
		},
		"association retrieve in the loop": {
			loopOver("Orders", "O", act(&microflows.RetrieveAction{
				OutputVariable: "Customer",
				Source:         &microflows.AssociationRetrieveSource{StartVariable: "O", AssociationQualifiedName: "Shop.Order_Customer"},
			})),
		},
		"aggregated in the loop (PERF003's)": {
			loopOver("Customers", "C", dbRetrieve("Orders", "Shop.Order", nil), aggregate("Orders", "N", microflows.AggregateFunctionCount)),
		},
		"commit in the loop (CONV011's)": {
			loopOver("Orders", "O", act(&microflows.CommitObjectsAction{})),
		},
		"delete after the loop": {
			loopOver("Orders", "O", set("X", "1")),
			act(&microflows.DeleteObjectAction{DeleteVariable: "Orders"}),
		},
	} {
		if got := perIterationWhats(objs...); len(got) != 0 {
			t.Errorf("%s: got %v, want silence", name, got)
		}
	}
}
