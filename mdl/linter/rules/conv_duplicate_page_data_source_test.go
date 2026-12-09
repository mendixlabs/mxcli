// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"reflect"
	"testing"
)

// Synthesized stored pages for CONV028 (ako/mxcli#2952). Each widget carries
// its own $ID, as stored ones do, so a fingerprint that kept IDs would never
// find a duplicate.

func dbSource(id, entity, xpath string) map[string]any {
	return map[string]any{
		"$ID":   id,
		"$Type": "Forms$ListViewXPathSource",
		"EntityRef": map[string]any{
			"$ID":    id + "-ref",
			"$Type":  "DomainModels$DirectEntityRef",
			"Entity": entity,
		},
		"XPathConstraint": xpath,
		"SortBar": map[string]any{
			"$ID":       id + "-sort",
			"$Type":     "Forms$GridSortBar",
			"SortItems": []any{float64(2)},
		},
	}
}

func mfSource(id, mf, arg string) map[string]any {
	return map[string]any{
		"$ID":   id,
		"$Type": "Forms$MicroflowSource",
		"MicroflowSettings": map[string]any{
			"$ID":       id + "-settings",
			"$Type":     "Forms$MicroflowSettings",
			"Microflow": mf,
			"ParameterMappings": []any{float64(2), map[string]any{
				"$ID":        id + "-pm",
				"$Type":      "Forms$MicroflowParameterMapping",
				"Parameter":  mf + ".Customer",
				"Expression": arg,
			}},
		},
	}
}

func dsListView(name string, ds map[string]any, children ...any) map[string]any {
	return map[string]any{
		"$ID":        name + "-id",
		"$Type":      "Forms$ListView",
		"Name":       name,
		"DataSource": ds,
		"Widgets":    append([]any{float64(2)}, children...),
	}
}

func dsDataView(name string, ds map[string]any, children ...any) map[string]any {
	w := dsListView(name, ds, children...)
	w["$Type"] = "Forms$DataView"
	return w
}

// dataGrid2 is a pluggable widget whose datasource is a property value.
func dsDataGrid2(name string, ds map[string]any) map[string]any {
	return map[string]any{
		"$ID":   name + "-id",
		"$Type": "CustomWidgets$CustomWidget",
		"Name":  name,
		"Object": map[string]any{
			"$Type": "CustomWidgets$WidgetObject",
			"Properties": []any{float64(2), map[string]any{
				"$Type": "CustomWidgets$WidgetProperty",
				"Value": map[string]any{"$Type": "CustomWidgets$WidgetValue", "DataSource": ds},
			}},
		},
	}
}

func dsPage(widgets ...any) map[string]any {
	return map[string]any{
		"$Type": "Forms$Page",
		"FormCall": map[string]any{
			"Arguments": []any{float64(2), map[string]any{
				"$Type":   "Forms$FormCallArgument",
				"Widgets": append([]any{float64(2)}, widgets...),
			}},
		},
	}
}

func groupWidgets(groups []dataSourceGroup) [][]string {
	var out [][]string
	for _, g := range groups {
		out = append(out, g.Members)
	}
	return out
}

func TestDuplicateDataSources_SameDatabaseSource(t *testing.T) {
	// Shape 1: the same entity and XPath, written with different spacing.
	raw := dsPage(
		dsListView("openOrders", dbSource("a", "Shop.Order", "[Status = 'Open']")),
		dsDataGrid2("ordersGrid", dbSource("b", "Shop.Order", "[Status='Open']")),
	)
	got := duplicateDataSources(raw)
	if want := [][]string{{"openOrders", "ordersGrid"}}; !reflect.DeepEqual(groupWidgets(got), want) {
		t.Fatalf("groups = %v, want %v", groupWidgets(got), want)
	}
	if got[0].Kind != "database" {
		t.Errorf("kind = %q, want database", got[0].Kind)
	}
}

func TestDuplicateDataSources_DifferentXPathIsNotADuplicate(t *testing.T) {
	// Control: the same entity, a different constraint. A space inside a
	// string literal is part of the value, so it differs too.
	raw := dsPage(
		dsListView("openOrders", dbSource("a", "Shop.Order", "[Status = 'Open']")),
		dsListView("closedOrders", dbSource("b", "Shop.Order", "[Status = 'Closed']")),
		dsListView("openSpace", dbSource("c", "Shop.Order", "[Status = 'Open ']")),
	)
	if got := duplicateDataSources(raw); len(got) != 0 {
		t.Fatalf("expected no duplicates, got %v", groupWidgets(got))
	}
}

func TestDuplicateDataSources_DifferentSortIsNotADuplicate(t *testing.T) {
	a := dbSource("a", "Shop.Order", "")
	b := dbSource("b", "Shop.Order", "")
	b["SortBar"].(map[string]any)["SortItems"] = []any{float64(2), map[string]any{
		"$Type":         "Forms$GridSortItem",
		"AttributeRef":  map[string]any{"$Type": "DomainModels$AttributeRef", "Attribute": "Shop.Order.Date"},
		"SortDirection": "Descending",
	}}
	if got := duplicateDataSources(dsPage(dsListView("x", a), dsListView("y", b))); len(got) != 0 {
		t.Fatalf("expected no duplicates, got %v", groupWidgets(got))
	}
}

func TestDuplicateDataSources_SameMicroflowCall(t *testing.T) {
	// Shape 2: the same data-source microflow with the same argument.
	raw := dsPage(
		dsDataView("summary", mfSource("a", "Shop.DS_Summary", "$Customer")),
		dsDataView("summaryAgain", mfSource("b", "Shop.DS_Summary", " $Customer ")),
	)
	got := duplicateDataSources(raw)
	if want := [][]string{{"summary", "summaryAgain"}}; !reflect.DeepEqual(groupWidgets(got), want) {
		t.Fatalf("groups = %v, want %v", groupWidgets(got), want)
	}
	if got[0].Kind != "microflow" {
		t.Errorf("kind = %q, want microflow", got[0].Kind)
	}
}

func TestDuplicateDataSources_DifferentMicroflowArgumentIsNotADuplicate(t *testing.T) {
	raw := dsPage(
		dsDataView("mine", mfSource("a", "Shop.DS_Summary", "$Customer")),
		dsDataView("theirs", mfSource("b", "Shop.DS_Summary", "$OtherCustomer")),
	)
	if got := duplicateDataSources(raw); len(got) != 0 {
		t.Fatalf("expected no duplicates, got %v", groupWidgets(got))
	}
}

func TestDuplicateDataSources_DifferentDataContextIsNotADuplicate(t *testing.T) {
	// The same text inside two different data views: `[%CurrentObject%]` means
	// each one's own object, so these are different retrieves.
	inner := "[Shop.Line_Order = '[%CurrentObject%]']"
	raw := dsPage(
		dsDataView("orderA", mfSource("a", "Shop.DS_OrderA", "empty"),
			dsListView("linesA", dbSource("la", "Shop.Line", inner))),
		dsDataView("orderB", mfSource("b", "Shop.DS_OrderB", "empty"),
			dsListView("linesB", dbSource("lb", "Shop.Line", inner))),
	)
	if got := duplicateDataSources(raw); len(got) != 0 {
		t.Fatalf("expected no duplicates, got %v", groupWidgets(got))
	}
}

func TestDuplicateDataSources_SameContextInsideOneDataView(t *testing.T) {
	// Two lists side by side in one data view share its context, so the same
	// source there is the same retrieve twice.
	inner := "[Shop.Line_Order = '[%CurrentObject%]']"
	raw := dsPage(
		dsDataView("order", mfSource("a", "Shop.DS_Order", "empty"),
			dsListView("lines", dbSource("la", "Shop.Line", inner)),
			dsListView("linesAgain", dbSource("lb", "Shop.Line", inner))),
	)
	got := duplicateDataSources(raw)
	if want := [][]string{{"lines", "linesAgain"}}; !reflect.DeepEqual(groupWidgets(got), want) {
		t.Fatalf("groups = %v, want %v", groupWidgets(got), want)
	}
}

func TestDuplicateDataSources_UncomparedSourceKinds(t *testing.T) {
	// Association, selection and nanoflow sources are not compared.
	assoc := map[string]any{"$Type": "Forms$AssociationSource"}
	listen := map[string]any{"$Type": "Forms$ListenTargetSource", "ListenTarget": "orders"}
	nano := map[string]any{"$Type": "Forms$NanoflowSource", "NanoflowSettings": map[string]any{"Nanoflow": "Shop.NF"}}
	raw := dsPage(
		dsListView("a1", assoc), dsListView("a2", assoc),
		dsDataView("s1", listen), dsDataView("s2", listen),
		dsListView("n1", nano), dsListView("n2", nano),
	)
	if got := duplicateDataSources(raw); len(got) != 0 {
		t.Fatalf("expected no duplicates, got %v", groupWidgets(got))
	}
}

func TestDuplicateDataSources_Snippet(t *testing.T) {
	raw := map[string]any{
		"$Type": "Forms$Snippet",
		"Widgets": []any{float64(2),
			dsListView("x", dbSource("a", "Shop.Order", "")),
			dsListView("y", dbSource("b", "Shop.Order", "")),
		},
	}
	if got := duplicateDataSources(raw); len(got) != 1 {
		t.Fatalf("expected one group, got %v", groupWidgets(got))
	}
}
