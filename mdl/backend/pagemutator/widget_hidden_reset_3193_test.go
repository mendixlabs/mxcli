// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3193 (mendixlabs/mxcli#2222): `set ('adjustable': false) on nf1`,
// nf1 a number filter in a Data grid 2 column, left screenReaderButtonCaption
// filled. The filter's editorConfig hides it when adjustable is off
// (`e.adjustable||hidePropertyIn(t,e,"screenReaderButtonCaption")`), so
// mx check answered CE0463 at the filter. #3158's reset covers it — the
// filter is a pluggable widget of its own, addressed by name — and this pins
// the column-nested address the report used, which the combo box tests do not
// reach. Measured with the reporter's script on the 2026-12-17 nightly (before
// #3158) the template stays filled; on this branch it is stored null.

var (
	tpGridColumns     = idBin(0x60)
	tpColFilter       = idBin(0x61)
	tpNFAdjustable    = idBin(0x62)
	tpNFSRButton      = idBin(0x63)
	tpNFSRInput       = idBin(0x64)
	numberFilterRules = []types.WidgetVisibilityRule{
		{PropertyKey: "screenReaderButtonCaption", HiddenWhen: &types.WidgetVisibilityCondition{PropertyKey: "adjustable", Operator: "falsy"}},
	}
)

func numberFilter(adjustable string) bson.D {
	pt := func(id bson.Binary, key, kind, def string) bson.D {
		return bson.D{{Key: "$ID", Value: id}, {Key: "PropertyKey", Value: key},
			{Key: "ValueType", Value: bson.D{{Key: "Type", Value: kind}, {Key: "DefaultValue", Value: def}}}}
	}
	prop := func(id bson.Binary, value bson.D) bson.D {
		return bson.D{{Key: "TypePointer", Value: id}, {Key: "Value", Value: value}}
	}
	return bson.D{
		{Key: "$Type", Value: "CustomWidgets$CustomWidget"},
		{Key: "Name", Value: "nf1"},
		{Key: "Type", Value: bson.D{
			{Key: "WidgetId", Value: "com.mendix.widget.web.datagridnumberfilter.DatagridNumberFilter"},
			{Key: "ObjectType", Value: bson.D{{Key: "PropertyTypes", Value: bson.A{int32(2),
				pt(tpNFAdjustable, "adjustable", "Boolean", "true"),
				pt(tpNFSRButton, "screenReaderButtonCaption", "TextTemplate", ""),
				pt(tpNFSRInput, "screenReaderInputCaption", "TextTemplate", ""),
			}}}},
		}},
		{Key: "Object", Value: bson.D{{Key: "Properties", Value: bson.A{int32(2),
			prop(tpNFAdjustable, bson.D{{Key: "PrimitiveValue", Value: adjustable}}),
			prop(tpNFSRButton, bson.D{{Key: "TextTemplate", Value: textTemplate("Comparison button")}}),
			prop(tpNFSRInput, bson.D{{Key: "TextTemplate", Value: textTemplate("Number")}}),
		}}}},
	}
}

// gridWithFilter is Data grid 2 dg1 with one column whose filter slot holds f.
func gridWithFilter(f bson.D) bson.D {
	return bson.D{
		{Key: "$Type", Value: "CustomWidgets$CustomWidget"},
		{Key: "Name", Value: "dg1"},
		{Key: "Type", Value: bson.D{
			{Key: "WidgetId", Value: "com.mendix.widget.web.datagrid.Datagrid"},
			{Key: "ObjectType", Value: bson.D{{Key: "PropertyTypes", Value: bson.A{int32(2),
				bson.D{{Key: "$ID", Value: tpGridColumns}, {Key: "PropertyKey", Value: "columns"},
					{Key: "ValueType", Value: bson.D{{Key: "Type", Value: "Object"},
						{Key: "ObjectType", Value: bson.D{{Key: "PropertyTypes", Value: bson.A{int32(2),
							bson.D{{Key: "$ID", Value: tpColFilter}, {Key: "PropertyKey", Value: "filter"},
								{Key: "ValueType", Value: bson.D{{Key: "Type", Value: "Widgets"}}}},
						}}}},
					}}},
			}}}},
		}},
		{Key: "Object", Value: bson.D{{Key: "Properties", Value: bson.A{int32(2),
			bson.D{{Key: "TypePointer", Value: tpGridColumns}, {Key: "Value", Value: bson.D{
				{Key: "Objects", Value: bson.A{int32(2), bson.D{
					{Key: "Properties", Value: bson.A{int32(2), bson.D{
						{Key: "TypePointer", Value: tpColFilter},
						{Key: "Value", Value: bson.D{{Key: "Widgets", Value: bson.A{int32(2), f}}}},
					}}},
				}}},
			}}},
		}}}},
	}
}

func nfValue(t *testing.T, m *Mutator, key string) bson.D {
	t.Helper()
	w := m.widgetFinder(m.rawData, "nf1")
	if w == nil {
		t.Fatal("nf1 not found inside the grid column")
	}
	return itemPropValue(bsonnav.DGetDoc(w.widget, "Object"), buildPropKeyMap(w.widget), key)
}

func TestColumnFilterSetAdjustableFalseNullsHiddenCaption_Issue3193(t *testing.T) {
	m := New(makeRawPage(gridWithFilter(numberFilter("true"))), model.ID("u"), &templateDeps{})
	if err := m.SetWidgetProperty("nf1", "adjustable", false); err != nil {
		t.Fatal(err)
	}
	st, ok := m.PluggableWidgetState("nf1")
	if !ok {
		t.Fatal("a filter in a column must resolve as a pluggable widget, or ALTER never resets it")
	}
	if st.Values["adjustable"] != "false" {
		t.Fatalf("adjustable stored %q, want false", st.Values["adjustable"])
	}
	if _, err := m.ResetHiddenWidgetProperties("nf1", numberFilterRules, []string{"adjustable"}); err != nil {
		t.Fatal(err)
	}
	if got := bsonnav.DGet(nfValue(t, m, "screenReaderButtonCaption"), "TextTemplate"); got != nil {
		t.Errorf("screenReaderButtonCaption is hidden when adjustable is off and must be null (CE0463), got %v", got)
	}
	// Control: the caption the configuration still shows keeps its text.
	if got := bsonnav.DGet(nfValue(t, m, "screenReaderInputCaption"), "TextTemplate"); got == nil {
		t.Error("screenReaderInputCaption is shown and must keep its template")
	}
}

// Control: with adjustable left on nothing is hidden, so nothing is reset.
func TestColumnFilterAdjustableTrueKeepsCaption_Issue3193(t *testing.T) {
	m := New(makeRawPage(gridWithFilter(numberFilter("true"))), model.ID("u"), &templateDeps{})
	reset, err := m.ResetHiddenWidgetProperties("nf1", numberFilterRules, []string{"adjustable"})
	if err != nil {
		t.Fatal(err)
	}
	if len(reset) != 0 {
		t.Errorf("nothing is hidden, nothing should be reset: %v", reset)
	}
	if got := bsonnav.DGet(nfValue(t, m, "screenReaderButtonCaption"), "TextTemplate"); got == nil {
		t.Error("screenReaderButtonCaption is shown and must keep its template")
	}
}
