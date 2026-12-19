// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Mendix 11.18 gives every pluggable widget a LabelOrientation and LabelWidth
// (measured: mx convert 11.17.0 -> 11.18.0 wrote "Inherit" and int64 3 on every
// CustomWidgets$CustomWidget). MDL has no spelling for either, so a rewrite of
// a stored page must keep what the author set in Studio Pro rather than reset
// it to the default canon.CompletePropertySets fills.
func customWidget(name, widgetID string, extra ...bson.E) bson.D {
	d := bson.D{
		{Key: "$Type", Value: "CustomWidgets$CustomWidget"},
		{Key: "Name", Value: name},
		{Key: "Type", Value: bson.D{
			{Key: "$Type", Value: "CustomWidgets$CustomWidgetType"},
			{Key: "WidgetId", Value: widgetID},
		}},
	}
	return append(d, extra...)
}

func pageWith(widgets ...any) bson.D {
	return bson.D{
		{Key: "$Type", Value: "Forms$Page"},
		{Key: "Name", Value: "Customer_Edit"},
		{Key: "FormCall", Value: bson.D{
			{Key: "$Type", Value: "Forms$LayoutCall"},
			{Key: "Arguments", Value: bson.A{int32(2), bson.D{
				{Key: "$Type", Value: "Forms$FormCallArgument"},
				{Key: "Widgets", Value: append(bson.A{int32(2)}, widgets...)},
			}}},
		}},
	}
}

func findWidget(t *testing.T, raw []byte, name string) bson.Raw {
	t.Helper()
	var hit bson.Raw
	var walk func(v bson.RawValue)
	walk = func(v bson.RawValue) {
		switch v.Type {
		case bson.TypeEmbeddedDocument:
			d := v.Document()
			if n, ok := d.Lookup("Name").StringValueOK(); ok && n == name {
				hit = d
			}
			els, _ := d.Elements()
			for _, e := range els {
				walk(e.Value())
			}
		case bson.TypeArray:
			vals, _ := v.Array().Values()
			for _, x := range vals {
				walk(x)
			}
		}
	}
	walk(bson.RawValue{Type: bson.TypeEmbeddedDocument, Value: raw})
	if hit == nil {
		t.Fatalf("widget %q not found", name)
	}
	return hit
}

func TestCarryStoredWidgetLabels_1118(t *testing.T) {
	const combo = "com.mendix.widget.web.combobox.Combobox"
	stored := mustMarshal(t, pageWith(
		customWidget("cbStatus", combo,
			bson.E{Key: "LabelOrientation", Value: "Vertical"},
			bson.E{Key: "LabelWidth", Value: int64(5)}),
	))
	rebuilt := mustMarshal(t, pageWith(customWidget("cbStatus", combo)))

	got := findWidget(t, carryStoredWidgetLabels(rebuilt, stored), "cbStatus")
	if v, ok := got.Lookup("LabelOrientation").StringValueOK(); !ok || v != "Vertical" {
		t.Errorf("LabelOrientation = %v, want the stored Vertical", got.Lookup("LabelOrientation"))
	}
	// Int64, as Mendix stores it: an int32 would be a different value to the
	// merge engine and to canon's write elision.
	if v, ok := got.Lookup("LabelWidth").Int64OK(); !ok || v != 5 {
		t.Errorf("LabelWidth = %v, want the stored int64 5", got.Lookup("LabelWidth"))
	}

	// The control: a page stored before 11.18 has neither key, and the rebuild
	// is passed through byte for byte — below 11.18 they are not in the metamodel.
	old := mustMarshal(t, pageWith(customWidget("cbStatus", combo)))
	if out := carryStoredWidgetLabels(rebuilt, old); string(out) != string(rebuilt) {
		t.Errorf("a pre-11.18 page gained keys: %s", bson.Raw(out))
	}

	// A rebuild that states a key itself keeps its own value.
	own := mustMarshal(t, pageWith(customWidget("cbStatus", combo, bson.E{Key: "LabelWidth", Value: int64(2)})))
	if v := findWidget(t, carryStoredWidgetLabels(own, stored), "cbStatus").Lookup("LabelWidth").Int64(); v != 2 {
		t.Errorf("LabelWidth = %d: a value the rebuild wrote was overwritten by the stored one", v)
	}

	// A different widget under the stored name is not the same widget: the
	// author's settings were for the widget that was replaced.
	other := mustMarshal(t, pageWith(customWidget("cbStatus", "com.mendix.widget.web.datagrid.Datagrid")))
	if out := carryStoredWidgetLabels(other, stored); string(out) != string(other) {
		t.Errorf("settings carried onto a different widget type: %s", bson.Raw(out))
	}

	// Two stored widgets with one name cannot be told apart: carry nothing.
	dup := mustMarshal(t, pageWith(
		customWidget("cbStatus", combo, bson.E{Key: "LabelWidth", Value: int64(5)}),
		customWidget("cbStatus", combo, bson.E{Key: "LabelWidth", Value: int64(7)}),
	))
	if out := carryStoredWidgetLabels(rebuilt, dup); string(out) != string(rebuilt) {
		t.Errorf("carried from an ambiguous stored name: %s", bson.Raw(out))
	}
}
