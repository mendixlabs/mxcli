// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

func iconButtonPage(icon any) bson.D {
	return makeRawPage(bson.D{
		{Key: "$Type", Value: "Forms$ActionButton"},
		{Key: "Name", Value: "btn"},
		{Key: "Appearance", Value: bson.D{{Key: "$Type", Value: "Forms$Appearance"}}},
		{Key: "Icon", Value: icon},
	})
}

// `set (Icon: …)` on a stored button writes the icon element create page
// writes, of the kind the author named (mendixlabs/mxcli#2231).
func TestSetWidgetProperty_Icon(t *testing.T) {
	cases := []struct {
		name     string
		value    any
		wantType string
		key      string
		want     any
	}{
		{"collection", &pages.Icon{Kind: types.MenuIconCollection, Image: "Atlas_Core.Atlas_Filled.checkmark"},
			"Forms$IconCollectionIcon", "Image", "Atlas_Core.Atlas_Filled.checkmark"},
		{"image", &pages.Icon{Kind: types.MenuIconImage, Image: "MyFirstModule.Images.logo"},
			"Forms$ImageIcon", "Image", "MyFirstModule.Images.logo"},
		{"glyph", &pages.Icon{Kind: types.MenuIconGlyph, Code: 57377},
			"Forms$GlyphIcon", "Code", int32(57377)},
		// `update widgets set 'Icon' = '…'` hands over the plain name.
		{"plain string", "Atlas_Core.Atlas_Filled.checkmark",
			"Forms$IconCollectionIcon", "Image", "Atlas_Core.Atlas_Filled.checkmark"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := iconButtonPage(nil)
			m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
			if err := m.SetWidgetProperty("btn", "Icon", tc.value); err != nil {
				t.Fatalf("set Icon: %v", err)
			}
			icon := bsonnav.DGetDoc(findBsonWidget(raw, "btn").widget, "Icon")
			if icon == nil {
				t.Fatal("Icon still null")
			}
			if got := bsonnav.DGetString(icon, "$Type"); got != tc.wantType {
				t.Errorf("$Type = %q, want %q", got, tc.wantType)
			}
			if bsonnav.DGet(icon, "$ID") == nil {
				t.Error("icon element has no $ID")
			}
			if got := bsonnav.DGet(icon, tc.key); got != tc.want {
				t.Errorf("%s = %#v, want %#v", tc.key, got, tc.want)
			}
		})
	}
}

// Replacing an icon with one of the same kind keeps the element's $ID, so the
// write changes the name and nothing else.
func TestSetWidgetProperty_IconKeepsElementID(t *testing.T) {
	id := []byte("0123456789abcdef")
	raw := iconButtonPage(bson.D{
		{Key: "$ID", Value: id},
		{Key: "$Type", Value: "Forms$IconCollectionIcon"},
		{Key: "Image", Value: "Atlas_Core.Atlas_Filled.remove"},
	})
	m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
	if err := m.SetWidgetProperty("btn", "Icon",
		&pages.Icon{Kind: types.MenuIconCollection, Image: "Atlas_Core.Atlas_Filled.pencil"}); err != nil {
		t.Fatalf("set Icon: %v", err)
	}
	icon := bsonnav.DGetDoc(findBsonWidget(raw, "btn").widget, "Icon")
	if got := bsonnav.DGetString(icon, "Image"); got != "Atlas_Core.Atlas_Filled.pencil" {
		t.Fatalf("Image = %q", got)
	}
	if got, ok := bsonnav.DGet(icon, "$ID").([]byte); !ok || string(got) != string(id) {
		t.Fatalf("$ID = %#v, want the stored one", bsonnav.DGet(icon, "$ID"))
	}
}

// `set (Icon: none)` removes the icon: Icon is stored null, as create page
// stores a button without one.
func TestSetWidgetProperty_IconRemove(t *testing.T) {
	for _, value := range []any{(*pages.Icon)(nil), "none", ""} {
		raw := iconButtonPage(bson.D{
			{Key: "$Type", Value: "Forms$IconCollectionIcon"},
			{Key: "Image", Value: "Atlas_Core.Atlas_Filled.remove"},
		})
		m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
		if err := m.SetWidgetProperty("btn", "Icon", value); err != nil {
			t.Fatalf("set Icon %#v: %v", value, err)
		}
		w := findBsonWidget(raw, "btn").widget
		if got := bsonnav.DGet(w, "Icon"); got != nil {
			t.Fatalf("set Icon %#v: Icon = %#v, want null", value, got)
		}
	}
}

// A widget that stores no Icon refuses it rather than growing a key Studio
// Pro does not write there.
func TestSetWidgetProperty_IconNoSuchProperty(t *testing.T) {
	raw := makeRawPage(bson.D{
		{Key: "$Type", Value: "Forms$DivContainer"},
		{Key: "Name", Value: "c1"},
		{Key: "Appearance", Value: bson.D{{Key: "$Type", Value: "Forms$Appearance"}}},
	})
	m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
	err := m.SetWidgetProperty("c1", "Icon", &pages.Icon{Kind: types.MenuIconCollection, Image: "A.B.c"})
	if err == nil {
		t.Fatal("set Icon on a container succeeded")
	}
	if bsonnav.DGet(findBsonWidget(raw, "c1").widget, "Icon") != nil {
		t.Fatal("a refused set added an Icon key")
	}
}

func dataViewPage(labelWidth int32) bson.D {
	return makeRawPage(bson.D{
		{Key: "$Type", Value: "Forms$DataView"},
		{Key: "Name", Value: "dv1"},
		{Key: "Appearance", Value: bson.D{{Key: "$Type", Value: "Forms$Appearance"}}},
		{Key: "LabelWidth", Value: labelWidth},
	})
}

// `set (FormOrientation: …)` / `set (LabelWidth: n)` on a stored data view
// write LabelWidth, which is all the orientation is (mendixlabs/mxcli#2232).
func TestSetWidgetProperty_DataViewFormOrientation(t *testing.T) {
	cases := []struct {
		name  string
		start int32
		prop  string
		value any
		want  int32
	}{
		{"vertical", 3, "FormOrientation", "Vertical", 0},
		{"vertical any case", 5, "formorientation", "vertical", 0},
		{"horizontal from vertical takes the default", 0, "FormOrientation", "Horizontal", 3},
		{"horizontal keeps a custom width", 5, "FormOrientation", "Horizontal", 5},
		{"label width", 3, "LabelWidth", 4, 4},
		{"label width zero is vertical", 3, "LabelWidth", 0, 0},
		{"label width as float", 3, "LabelWidth", float64(6), 6},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := dataViewPage(tc.start)
			m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
			if err := m.SetWidgetProperty("dv1", tc.prop, tc.value); err != nil {
				t.Fatalf("set %s: %v", tc.prop, err)
			}
			if got := bsonnav.DGet(findBsonWidget(raw, "dv1").widget, "LabelWidth"); got != tc.want {
				t.Fatalf("LabelWidth = %#v, want int32(%d)", got, tc.want)
			}
		})
	}
}

func TestSetWidgetProperty_DataViewFormOrientationRefusals(t *testing.T) {
	cases := []struct {
		prop    string
		value   any
		wantErr string
	}{
		{"FormOrientation", "Diagonal", "Horizontal or Vertical"},
		{"LabelWidth", 13, "0..12"},
		{"LabelWidth", -1, "0..12"},
		{"LabelWidth", "wide", "whole number"},
		{"LabelWidth", 2.5, "whole number"},
	}
	for _, tc := range cases {
		raw := dataViewPage(3)
		m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
		err := m.SetWidgetProperty("dv1", tc.prop, tc.value)
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("set %s = %#v: err = %v, want one containing %q", tc.prop, tc.value, err, tc.wantErr)
		}
		if got := bsonnav.DGet(findBsonWidget(raw, "dv1").widget, "LabelWidth"); got != int32(3) {
			t.Errorf("a refused set changed LabelWidth to %#v", got)
		}
	}
}

// Only a data view has the orientation; a list view keeps the old route and
// its refusal.
func TestSetWidgetProperty_FormOrientationNotOnListView(t *testing.T) {
	raw := makeRawPage(bson.D{
		{Key: "$Type", Value: "Forms$ListView"},
		{Key: "Name", Value: "lv1"},
		{Key: "Appearance", Value: bson.D{{Key: "$Type", Value: "Forms$Appearance"}}},
	})
	m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
	if err := m.SetWidgetProperty("lv1", "FormOrientation", "Vertical"); err == nil {
		t.Fatal("set FormOrientation on a list view succeeded")
	}
}
