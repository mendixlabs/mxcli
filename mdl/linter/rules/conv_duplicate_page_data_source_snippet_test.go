// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"reflect"
	"testing"
)

// CONV028 across the snippets a page places (ako/mxcli#2952).

func dsSnippetCall(name, snippet string, args ...map[string]any) map[string]any {
	mappings := []any{float64(2)}
	for _, a := range args {
		mappings = append(mappings, a)
	}
	return map[string]any{
		"$ID":   name + "-id",
		"$Type": "Forms$SnippetCallWidget",
		"Name":  name,
		"FormCall": map[string]any{
			"$Type":             "Forms$SnippetCall",
			"Form":              snippet,
			"ParameterMappings": mappings,
		},
	}
}

func dsSnippet(widgets ...any) map[string]any {
	return map[string]any{"$Type": "Forms$Snippet", "Widgets": append([]any{float64(2)}, widgets...)}
}

func snippetArg(param, widget string) map[string]any {
	return map[string]any{
		"$Type":     "Forms$SnippetParameterMapping",
		"Parameter": "Shop.Snip." + param,
		"Variable":  map[string]any{"$Type": "Forms$PageVariable", "Widget": widget},
	}
}

func snippets(m map[string]map[string]any) func(string) map[string]any {
	return func(qn string) map[string]any { return m[qn] }
}

func TestDuplicateDataSources_PageAndSnippet(t *testing.T) {
	read := snippets(map[string]map[string]any{
		"Shop.Snip_Open": dsSnippet(dsListView("openInSnippet", dbSource("s", "Shop.Order", "[Status = 'Open']"))),
	})
	raw := dsPage(
		dsListView("openOrders", dbSource("a", "Shop.Order", "[Status = 'Open']")),
		dsSnippetCall("snippetCall1", "Shop.Snip_Open"),
	)
	got := duplicateDataSourcesWith(raw, read)
	if want := [][]string{{"openOrders", "Snip_Open.openInSnippet"}}; !reflect.DeepEqual(groupWidgets(got), want) {
		t.Fatalf("groups = %v, want %v", groupWidgets(got), want)
	}
	// Control: without the snippets read, the page alone has one source.
	if got := duplicateDataSources(raw); len(got) != 0 {
		t.Fatalf("without snippets: %v", groupWidgets(got))
	}
}

func TestDuplicateDataSources_SameSnippetPlacedTwice(t *testing.T) {
	read := snippets(map[string]map[string]any{
		"Shop.Snip_Open": dsSnippet(dsListView("open", dbSource("s", "Shop.Order", "[Status = 'Open']"))),
	})
	raw := dsPage(dsSnippetCall("top", "Shop.Snip_Open"), dsSnippetCall("bottom", "Shop.Snip_Open"))
	if got := groupWidgets(duplicateDataSourcesWith(raw, read)); !reflect.DeepEqual(got, [][]string{{"Snip_Open.open", "Snip_Open.open"}}) {
		t.Fatalf("groups = %v", got)
	}
}

// A duplicate wholly inside one snippet is the snippet's finding, reported on
// the snippet itself, not again on every page that places it.
func TestDuplicateDataSources_DuplicateInsideOneSnippetIsNotRepeated(t *testing.T) {
	read := snippets(map[string]map[string]any{
		"Shop.Snip_Twice": dsSnippet(
			dsListView("a", dbSource("a", "Shop.Order", "")),
			dsListView("b", dbSource("b", "Shop.Order", "")),
		),
	})
	if got := duplicateDataSourcesWith(dsPage(dsSnippetCall("c", "Shop.Snip_Twice")), read); len(got) != 0 {
		t.Fatalf("groups = %v", groupWidgets(got))
	}
}

// A snippet given different objects loads different data, even with the same
// source text; given the same object, it loads the same.
func TestDuplicateDataSources_SnippetArguments(t *testing.T) {
	read := snippets(map[string]map[string]any{
		"Shop.Snip_Lines": dsSnippet(dsListView("lines", dbSource("s", "Shop.Line", "[Shop.Line_Order = $Order]"))),
	})
	different := dsPage(
		dsSnippetCall("first", "Shop.Snip_Lines", snippetArg("Order", "orderA")),
		dsSnippetCall("second", "Shop.Snip_Lines", snippetArg("Order", "orderB")),
	)
	if got := duplicateDataSourcesWith(different, read); len(got) != 0 {
		t.Fatalf("different arguments grouped: %v", groupWidgets(got))
	}
	same := dsPage(
		dsSnippetCall("first", "Shop.Snip_Lines", snippetArg("Order", "orderA")),
		dsSnippetCall("second", "Shop.Snip_Lines", snippetArg("Order", "orderA")),
	)
	if got := duplicateDataSourcesWith(same, read); len(got) != 1 {
		t.Fatalf("same arguments: got %v, want one group", groupWidgets(got))
	}
}

// A snippet placed inside a data view runs in that data view's context.
func TestDuplicateDataSources_SnippetInsideADataView(t *testing.T) {
	read := snippets(map[string]map[string]any{
		"Shop.Snip_Open": dsSnippet(dsListView("open", dbSource("s", "Shop.Order", ""))),
	})
	raw := dsPage(
		dsListView("top", dbSource("a", "Shop.Order", "")),
		dsDataView("dv", pageParamSource("Customer"), dsSnippetCall("inDv", "Shop.Snip_Open")),
	)
	if got := duplicateDataSourcesWith(raw, read); len(got) != 0 {
		t.Fatalf("different contexts grouped: %v", groupWidgets(got))
	}
}

func TestDuplicateDataSources_SnippetCycleEnds(t *testing.T) {
	all := snippets(map[string]map[string]any{
		"Shop.Snip_A": dsSnippet(dsSnippetCall("toB", "Shop.Snip_B")),
		"Shop.Snip_B": dsSnippet(dsSnippetCall("toA", "Shop.Snip_A")),
	})
	reads := 0
	read := func(qn string) map[string]any {
		if reads++; reads > 100 {
			panic("snippet cycle not cut: more than 100 snippet reads")
		}
		return all(qn)
	}
	_ = duplicateDataSourcesWith(dsPage(dsSnippetCall("c", "Shop.Snip_A")), read)
	if reads > 2 {
		t.Errorf("read %d snippets for a two-snippet cycle, want 2", reads)
	}
}
