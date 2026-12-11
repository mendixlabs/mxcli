// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// CONV028 shape 3 (ako/mxcli#2952): a nested data view whose microflow only
// fetches what the enclosing object already reaches.

// mfSourceVar is a microflow source passing a page variable (the stored form
// Studio Pro writes for "the object of widget X" or a page parameter).
func mfSourceVar(id, mf, param string, variable map[string]any) map[string]any {
	ds := mfSource(id, mf, "")
	pm := ds["MicroflowSettings"].(map[string]any)["ParameterMappings"].([]any)[1].(map[string]any)
	pm["Parameter"] = mf + "." + param
	pm["Variable"] = variable
	return ds
}

func widgetVar(name string) map[string]any {
	return map[string]any{"$Type": "Forms$PageVariable", "Widget": name}
}

func pageParamSource(param string) map[string]any {
	return map[string]any{
		"$Type":          "Forms$DataViewSource",
		"SourceVariable": map[string]any{"$Type": "Forms$PageVariable", "PageParameter": param},
	}
}

func TestNestedMicroflowSources_PassingTheEnclosingObject(t *testing.T) {
	raw := dsPage(
		dsDataView("orderView", pageParamSource("Order"),
			// by widget name, as Studio Pro stores it
			dsDataView("customerView", mfSourceVar("a", "Shop.DS_Customer", "Order", widgetVar("orderView"))),
			// by the page parameter the enclosing data view shows
			dsDataView("addressView", mfSourceVar("b", "Shop.DS_Address", "Order", map[string]any{"$Type": "Forms$PageVariable", "PageParameter": "Order"})),
			// as an expression
			dsDataView("noteView", mfSource("c", "Shop.DS_Note", "$currentObject")),
		),
	)
	want := []nestedMicroflowSource{
		{Widget: "customerView", Enclosing: "orderView", Microflow: "Shop.DS_Customer", Parameter: "Order"},
		{Widget: "addressView", Enclosing: "orderView", Microflow: "Shop.DS_Address", Parameter: "Order"},
		{Widget: "noteView", Enclosing: "orderView", Microflow: "Shop.DS_Note", Parameter: "Customer"},
	}
	if got := nestedMicroflowSources(raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestNestedMicroflowSources_Controls(t *testing.T) {
	raw := dsPage(
		// top level: there is no enclosing object to reach anything from
		dsDataView("top", mfSource("a", "Shop.DS_Top", "$currentObject")),
		dsDataView("orderView", pageParamSource("Order"),
			// another page parameter, not the enclosing object
			dsDataView("other", mfSourceVar("b", "Shop.DS_Other", "Settings", map[string]any{"$Type": "Forms$PageVariable", "PageParameter": "Settings"})),
			// a list, not a data view: a list's source is a different rule's business
			dsListView("lines", mfSourceVar("c", "Shop.DS_Lines", "Order", widgetVar("orderView"))),
		),
	)
	if got := nestedMicroflowSources(raw); len(got) != 0 {
		t.Fatalf("expected none, got %+v", got)
	}
}

func startEnd(ret string, middle ...microflows.MicroflowObject) *microflows.Microflow {
	objs := append([]microflows.MicroflowObject{&microflows.StartEvent{}}, middle...)
	objs = append(objs, &microflows.EndEvent{ReturnValue: ret})
	return &microflows.Microflow{ObjectCollection: &microflows.MicroflowObjectCollection{Objects: objs}}
}

func assocRetrieve(out, from, assoc string) *microflows.ActionActivity {
	return act(&microflows.RetrieveAction{
		OutputVariable: out,
		Source:         &microflows.AssociationRetrieveSource{StartVariable: from, AssociationQualifiedName: assoc},
	})
}

func xpathFirst(out, entity, xpath string, rng microflows.RangeType) *microflows.ActionActivity {
	return act(&microflows.RetrieveAction{
		OutputVariable: out,
		Source: &microflows.DatabaseRetrieveSource{
			EntityQualifiedName: entity, XPathConstraint: xpath,
			Range: &microflows.Range{RangeType: rng},
		},
	})
}

func TestMicroflowRefetch_Fires(t *testing.T) {
	for name, tc := range map[string]struct {
		mf   *microflows.Microflow
		want string
	}{
		"association retrieve": {startEnd("$Customer", assocRetrieve("Customer", "Order", "Shop.Order_Customer")), "Shop.Order_Customer"},
		"xpath back to the parameter": {startEnd("$Customer",
			xpathFirst("Customer", "Shop.Customer", "[Shop.Order_Customer/Shop.Order = $Order]", microflows.RangeTypeFirst)), "Shop.Order_Customer/Shop.Order"},
		"returns the parameter": {startEnd("$Order"), "itself"},
		"with an annotation":    {startEnd("$Customer", &microflows.Annotation{Caption: "x"}, assocRetrieve("Customer", "Order", "Shop.Order_Customer")), "Shop.Order_Customer"},
	} {
		if got := microflowRefetch(tc.mf, "Order"); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestMicroflowRefetch_DoingMoreIsSilent(t *testing.T) {
	for name, mf := range map[string]*microflows.Microflow{
		"also changes something":          startEnd("$Customer", assocRetrieve("Customer", "Order", "Shop.Order_Customer"), set("X", "1")),
		"retrieves from another variable": startEnd("$Customer", assocRetrieve("Customer", "Other", "Shop.Order_Customer")),
		"returns something else":          startEnd("$Other", assocRetrieve("Customer", "Order", "Shop.Order_Customer")),
		"xpath with a further condition": startEnd("$Customer",
			xpathFirst("Customer", "Shop.Customer", "[Shop.Order_Customer = $Order][Active = true()]", microflows.RangeTypeFirst)),
		"xpath on an attribute": startEnd("$Customer",
			xpathFirst("Customer", "Shop.Customer", "[Name = $Order]", microflows.RangeTypeFirst)),
		"a list, not the first object": startEnd("$Customer",
			xpathFirst("Customer", "Shop.Customer", "[Shop.Order_Customer = $Order]", microflows.RangeTypeAll)),
		"two retrieves": startEnd("$Customer", assocRetrieve("A", "Order", "Shop.A"), assocRetrieve("Customer", "Order", "Shop.Order_Customer")),
		"a decision":    startEnd("$Customer", &microflows.ExclusiveSplit{}, assocRetrieve("Customer", "Order", "Shop.Order_Customer")),
	} {
		if got := microflowRefetch(mf, "Order"); got != "" {
			t.Errorf("%s: got %q, want silence", name, got)
		}
	}
}
