// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"bytes"
	"os"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/version"
)

// ako/mxcli#2928: on Mendix 9.24.46, any Data grid 2 page made `mx check` (and
// `mx update-widgets`) stop with a NullReferenceException in
// WidgetValue.IsDefault. The grid's columns hold a text-template value with no
// template — `TextTemplate: null` — which 10.24 and 11.x accept (Studio Pro
// 11.13 writes it) and 9.24 cannot read. With an empty Forms$ClientTemplate in
// that slot the same page checks with 0 errors.
//
// The subject is a Studio Pro 11.13-authored grid page (PedApp's
// Administration.Account_Overview), whose grid holds 21 such values, so the
// lowering is tested on the shape the writers copy, not on a hand-made one. The
// subject is its grid, without Appearance: the page's compound design
// properties have no 9.24 form, and their refusal is not this test's.
const accountOverviewUnit = "../../testdata/pedapp/mprcontents/d9/7b/d97b8d49-10b3-48d1-996d-e618fe197095.mxunit"

func TestLowerToProjectShape_FillsNullTextTemplatesBefore10(t *testing.T) {
	raw := gridSubject(t)
	before := nullTextTemplateValues(t, raw)
	if before == 0 {
		t.Fatal("the subject holds no null text-template value; the test proves nothing")
	}

	v924 := version.Version{Major: 9, Minor: 24, Patch: 46}
	lowered, err := LowerToProjectShape(raw, &v924)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if n := nullTextTemplateValues(t, lowered); n != 0 {
		t.Errorf("9.24: %d of %d text-template values still hold no template (mx check: NullReferenceException)", n, before)
	}
	if got, want := nullTemplateFields(t, lowered), nullTemplateFields(t, raw)-before; got != want {
		t.Errorf("9.24: %d values of other types have a null TextTemplate, want %d: only text-template values are filled", got, want)
	}

	// The same unit lowers to the same bytes every time, so a re-run writes
	// nothing.
	again, err := LowerToProjectShape(raw, &v924)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(lowered, again) {
		t.Error("lowering the same unit twice gave different documents: the added $IDs are not derived")
	}

	// Control: 10.24 reads the null, and keeps the shape the writers build.
	for _, pv := range []version.Version{{Major: 10, Minor: 24, Patch: 24}, {Major: 11, Minor: 12, Patch: 6}} {
		out, err := LowerToProjectShape(raw, &pv)
		if err != nil {
			t.Fatalf("%s: lower: %v", pv, err)
		}
		if n := nullTextTemplateValues(t, out); n != before {
			t.Errorf("%s: %d null text-template values, want the %d stored", pv, n, before)
		}
	}
}

// gridSubject is the first Data grid 2 of the Account_Overview unit, with every
// Appearance removed.
func gridSubject(t *testing.T) []byte {
	t.Helper()
	page, err := os.ReadFile(accountOverviewUnit)
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.D
	if err := bson.Unmarshal(page, &doc); err != nil {
		t.Fatal(err)
	}
	var grid bson.D
	var find func(v any)
	find = func(v any) {
		switch x := v.(type) {
		case bson.D:
			if typ, _ := shapeString(x, "$Type"); typ == "CustomWidgets$CustomWidget" && grid == nil {
				if wt, ok := shapeValue(x, "Type"); ok {
					if id, _ := shapeString(wt.(bson.D), "WidgetId"); id == "com.mendix.widget.web.datagrid.Datagrid" {
						grid = x
						return
					}
				}
			}
			for _, e := range x {
				find(e.Value)
			}
		case bson.A:
			for _, el := range x {
				find(el)
			}
		}
	}
	find(doc)
	if grid == nil {
		t.Fatal("no Data grid 2 in the subject page")
	}
	var strip func(v any) any
	strip = func(v any) any {
		switch x := v.(type) {
		case bson.D:
			out := bson.D{}
			for _, e := range x {
				if e.Key != "Appearance" {
					out = append(out, bson.E{Key: e.Key, Value: strip(e.Value)})
				}
			}
			return out
		case bson.A:
			out := bson.A{}
			for _, el := range x {
				out = append(out, strip(el))
			}
			return out
		}
		return v
	}
	raw, err := bson.Marshal(strip(grid))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// nullTextTemplateValues counts the text-template widget values that hold no
// template.
func nullTextTemplateValues(t *testing.T, raw []byte) int {
	t.Helper()
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	n := 0
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case bson.D:
			if typ, _ := shapeString(x, "$Type"); typ == "CustomWidgets$CustomWidget" {
				widgetType, _ := shapeValue(x, "Type")
				textTypes := textTemplateValueTypes(widgetType)
				object, _ := shapeValue(x, "Object")
				eachWidgetProperty(object, func(p bson.D) {
					ptr, _ := shapeValue(p, "TypePointer")
					value, _ := shapeValue(p, "Value")
					if vd, ok := value.(bson.D); ok && textTypes[idKey(ptr)] {
						if tt, _ := shapeValue(vd, "TextTemplate"); tt == nil {
							n++
						}
					}
				})
			}
			for _, e := range x {
				walk(e.Value)
			}
		case bson.A:
			for _, el := range x {
				walk(el)
			}
		}
	}
	walk(doc)
	return n
}

// nullTemplateFields counts every widget value whose TextTemplate is null,
// whatever its type.
func nullTemplateFields(t *testing.T, raw []byte) int {
	t.Helper()
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	n := 0
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case bson.D:
			if typ, _ := shapeString(x, "$Type"); typ == "CustomWidgets$WidgetValue" {
				if i := shapeIndex(x, "TextTemplate"); i >= 0 && x[i].Value == nil {
					n++
				}
			}
			for _, e := range x {
				walk(e.Value)
			}
		case bson.A:
			for _, el := range x {
				walk(el)
			}
		}
	}
	walk(doc)
	return n
}

func eachWidgetProperty(v any, fn func(bson.D)) {
	switch x := v.(type) {
	case bson.D:
		if typ, _ := shapeString(x, "$Type"); typ == "CustomWidgets$WidgetProperty" {
			fn(x)
		}
		for _, e := range x {
			eachWidgetProperty(e.Value, fn)
		}
	case bson.A:
		for _, el := range x {
			eachWidgetProperty(el, fn)
		}
	}
}
