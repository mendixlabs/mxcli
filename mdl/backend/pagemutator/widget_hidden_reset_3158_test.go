// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3158 (mendixlabs/mxcli#2193): `set (filterType: 'none')` on a
// combo box created with filterType 'contains' passed check and exec, and
// mx check answered CE0463 at the combo box (11.12.8): the widget hides
// noOptionsText when filterType is "none", and its template stayed filled.
// The column and object-list item SETs already brought hidden properties in
// line; the widget's own properties did not.

var (
	tpCBFilter   = idBin(0x50)
	tpCBNoOpts   = idBin(0x51)
	tpCBDebounce = idBin(0x52)
	comboRules   = []types.WidgetVisibilityRule{
		{PropertyKey: "noOptionsText", HiddenWhen: &types.WidgetVisibilityCondition{PropertyKey: "filterType", Operator: "eq", Value: "none"}},
		{PropertyKey: "filterInputDebounceInterval", HiddenWhen: &types.WidgetVisibilityCondition{PropertyKey: "filterType", Operator: "eq", Value: "none"}},
	}
)

// comboBox is combo box cb with filterType filter, noOptionsText filled or
// null, and the debounce interval at debounce (default 200).
func comboBox(filter string, filled bool, debounce string) bson.D {
	var tmpl any
	if filled {
		tmpl = textTemplate("No options")
	}
	pt := func(id bson.Binary, key, kind, def string) bson.D {
		return bson.D{{Key: "$ID", Value: id}, {Key: "PropertyKey", Value: key},
			{Key: "ValueType", Value: bson.D{{Key: "Type", Value: kind}, {Key: "DefaultValue", Value: def}}}}
	}
	prop := func(id bson.Binary, value bson.D) bson.D {
		return bson.D{{Key: "TypePointer", Value: id}, {Key: "Value", Value: value}}
	}
	return bson.D{
		{Key: "$Type", Value: "CustomWidgets$CustomWidget"},
		{Key: "Name", Value: "cb"},
		{Key: "Type", Value: bson.D{
			{Key: "WidgetId", Value: "com.mendix.widget.web.combobox.Combobox"},
			{Key: "ObjectType", Value: bson.D{{Key: "PropertyTypes", Value: bson.A{int32(2),
				pt(tpCBFilter, "filterType", "Enumeration", "contains"),
				pt(tpCBNoOpts, "noOptionsText", "TextTemplate", ""),
				pt(tpCBDebounce, "filterInputDebounceInterval", "Integer", "200"),
			}}}},
		}},
		{Key: "Object", Value: bson.D{{Key: "Properties", Value: bson.A{int32(2),
			prop(tpCBFilter, bson.D{{Key: "PrimitiveValue", Value: filter}}),
			prop(tpCBNoOpts, bson.D{{Key: "TextTemplate", Value: tmpl}}),
			prop(tpCBDebounce, bson.D{{Key: "PrimitiveValue", Value: debounce}}),
		}}}},
	}
}

func comboValue(t *testing.T, m *Mutator, key string) bson.D {
	t.Helper()
	w := m.widgetFinder(m.rawData, "cb")
	if w == nil {
		t.Fatal("cb not found")
	}
	obj := bsonnav.DGetDoc(w.widget, "Object")
	return itemPropValue(obj, buildPropKeyMap(w.widget), key)
}

func TestWidgetSetResetsWhatItHides_Issue3158(t *testing.T) {
	m := New(makeRawPage(comboBox("contains", true, "500")), model.ID("u"), &templateDeps{})
	if err := m.SetWidgetProperty("cb", "filterType", "none"); err != nil {
		t.Fatal(err)
	}
	reset, err := m.ResetHiddenWidgetProperties("cb", comboRules, []string{"filterType"})
	if err != nil {
		t.Fatalf("ResetHiddenWidgetProperties: %v", err)
	}
	if got := bsonnav.DGet(comboValue(t, m, "noOptionsText"), "TextTemplate"); got != nil {
		t.Errorf("noOptionsText is hidden when filterType is none and must be null, got %v", got)
	}
	if got := bsonnav.DGetString(comboValue(t, m, "filterInputDebounceInterval"), "PrimitiveValue"); got != "200" {
		t.Errorf("hidden debounce interval must go back to its default 200, got %q", got)
	}
	if strings.Join(reset, ",") != "filterInputDebounceInterval,noOptionsText" {
		t.Errorf("reset = %v", reset)
	}
}

// A shown property is left alone — and a shown template stored null is not
// filled in: an optional text with no value is stored that way.
func TestWidgetSetKeepsWhatItShows_Issue3158(t *testing.T) {
	m := New(makeRawPage(comboBox("none", false, "200")), model.ID("u"), &templateDeps{})
	if err := m.SetWidgetProperty("cb", "filterType", "contains"); err != nil {
		t.Fatal(err)
	}
	reset, err := m.ResetHiddenWidgetProperties("cb", comboRules, []string{"filterType"})
	if err != nil {
		t.Fatalf("a revealed null template must not be refused on a widget: %v", err)
	}
	if len(reset) != 0 {
		t.Errorf("nothing is hidden, nothing should be reset: %v", reset)
	}
}

// Setting a property the same statement hides is refused, as on create.
func TestWidgetSetRefusesANamedHiddenProperty_Issue3158(t *testing.T) {
	m := New(makeRawPage(comboBox("none", false, "200")), model.ID("u"), &templateDeps{})
	if err := m.SetWidgetProperty("cb", "filterInputDebounceInterval", "900"); err != nil {
		t.Fatal(err)
	}
	_, err := m.ResetHiddenWidgetProperties("cb", comboRules, []string{"FilterInputDebounceInterval"})
	if err == nil || !strings.Contains(err.Error(), "CE0463") {
		t.Fatalf("want a refusal naming CE0463, got %v", err)
	}
}
