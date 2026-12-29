// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// A pluggable widget's own icon- and image-typed keys — a Star Rating's `icon`
// and `emptyIcon`, an Accordion's `expandIcon`, a Native Rating's image-typed
// `icon` — had no route in the explicit-property pass. A `glyph`/`image` value
// was skipped (no scalar shape) and a quoted name fell through to the primitive
// fallback, which stored it as a PrimitiveValue the widget never reads. exec
// reported success both ways and DESCRIBE printed the bogus primitive, so the
// loss survived every round trip. Measured on Mendix 11.12.3 against
// StarRating 2.2, Accordion 2.3 and the Native Rating / Floating Action Button.

// The write half, through the explicit pass: the real Image template's
// `imageIcon` addressed by its own key (not the mapped `Icon:`), so only the
// explicit pass can write it.
func TestExplicitPass_IconTypedKeyWritesTheIconElement(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  []string
	}{
		{"glyph", &ast.WidgetIcon{Kind: types.MenuIconGlyph, Code: 57377}, []string{"Forms$GlyphIcon"}},
		{"quoted collection name", "'Atlas_Core.Atlas_Filled.user'", []string{"Forms$IconCollectionIcon", "Atlas_Core.Atlas_Filled.user"}},
		{"image", &ast.WidgetIcon{Kind: types.MenuIconImage, Name: "Mod.Images.logo"}, []string{"Forms$ImageIcon", "Mod.Images.logo"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := imageObjectEngine(t, "")
			widget, err := e.Build(realImageDef(t), &ast.WidgetV3{
				Name: "image8",
				Type: "image",
				Properties: map[string]any{
					"ImageType": "icon",
					"imageIcon": c.value,
				},
			})
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			got := renderedWidgetStrings(t, widget)
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("icon not written: want %q in\n%s", w, got)
				}
			}
		})
	}
}

// pluggableTypedPropWidget is a stored CustomWidget with one property of the
// given declared value type, holding value.
func pluggableTypedPropWidget(key, valueType string, value map[string]any) map[string]any {
	value["$Type"] = "CustomWidgets$WidgetValue"
	return map[string]any{
		"Type": map[string]any{
			"WidgetId": "com.example.Widget",
			"ObjectType": map[string]any{
				"PropertyTypes": []any{
					map[string]any{
						"$ID":         "pt-1",
						"$Type":       "CustomWidgets$WidgetPropertyType",
						"PropertyKey": key,
						"ValueType":   map[string]any{"Type": valueType},
					},
				},
			},
		},
		"Object": map[string]any{
			"Properties": []any{
				map[string]any{
					"$Type":       "CustomWidgets$WidgetProperty",
					"TypePointer": "pt-1",
					"Value":       value,
				},
			},
		},
	}
}

func TestDescribeExplicitProperties_IconAndImageTypedKeys(t *testing.T) {
	cases := []struct {
		name      string
		key, typ  string
		value     map[string]any
		want      string
		wantEmpty bool
	}{
		{"glyph icon", "expandIcon", "Icon",
			map[string]any{"Icon": map[string]any{"$Type": "Forms$GlyphIcon", "Code": int32(57351)}},
			"expandIcon: glyph 57351", false},
		{"collection icon", "icon", "Icon",
			map[string]any{"Icon": map[string]any{"$Type": "Forms$IconCollectionIcon", "Image": "Atlas_Core.Atlas.star"}},
			"icon: 'Atlas_Core.Atlas.star'", false},
		{"image icon", "markerIcon", "Icon",
			map[string]any{"Icon": map[string]any{"$Type": "Forms$ImageIcon", "Image": "Mod.Images.pin"}},
			"markerIcon: image 'Mod.Images.pin'", false},
		{"image-typed entry", "icon", "Image",
			map[string]any{"Image": "Mod.Images.star"},
			"icon: image 'Mod.Images.star'", false},
		// CONTROL: the pre-fix storage — a name in PrimitiveValue — describes
		// as nothing on an icon key, rather than as a value exec would store
		// in the same wrong place again.
		{"stale primitive on an icon key", "icon", "Icon",
			map[string]any{"PrimitiveValue": "Atlas_Core.Atlas.star"},
			"", true},
		{"unset image", "icon", "Image", map[string]any{"Image": ""}, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, _ := newMockCtx(t)
			got := appendExplicitProps(ctx, nil, extractExplicitProperties(ctx, pluggableTypedPropWidget(c.key, c.typ, c.value)))
			joined := strings.Join(got, ", ")
			if c.wantEmpty {
				if joined != "" {
					t.Errorf("describe = %q, want nothing", joined)
				}
				return
			}
			if joined != c.want {
				t.Errorf("describe = %q, want %q", joined, c.want)
			}
		})
	}
}

// MDL-WIDGET06 is decided by the INSTALLED package's type when there is one: a
// Native widget has no embedded template, so its icon keys were warned about as
// "not persisted" after they became writable.
func TestPersistedByExplicitPass_UsesInstalledTypes(t *testing.T) {
	def := &WidgetDefinition{
		WidgetID:      "com.mendix.widget.native.floatingactionbutton.FloatingActionButton",
		declaredTypes: map[string]string{"icon": "icon", "rating": "image", "items": "object"},
	}
	for key, want := range map[string]bool{"icon": true, "rating": true, "items": false} {
		if got := persistedByExplicitPass(def, key); got != want {
			t.Errorf("persistedByExplicitPass(%q) = %v, want %v", key, got, want)
		}
	}
}

// An image-typed key addressed by its OWN name with `$currentObject` — a Web
// Signature's `imageSource` has no mapped spelling, so only the explicit pass
// can write it. It fell through to the primitive fallback, which stored
// nothing and exec reported success; mxbuild then failed the required image.
// `imageObject` is the real Image template's key standing in for it.
func TestExplicitPass_ImageTypedKeyBindsTheObjectInContext(t *testing.T) {
	e := imageObjectEngine(t, "Gallery.Photo")
	widget, err := e.Build(realImageDef(t), &ast.WidgetV3{
		Name:        "image9",
		Type:        "image",
		Properties:  map[string]any{"imageObject": &ast.DataSourceV3{Type: "parameter", Reference: "$currentObject"}},
		ValueSource: map[string]string{"imageObject": "$currentObject"},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	got := renderedWidgetStrings(t, widget)
	if !strings.Contains(got, "DomainModels$DirectEntityRef") || !strings.Contains(got, "Gallery.Photo") {
		t.Errorf("imageObject is not bound to Gallery.Photo:\n%s", got)
	}
}

// A plain entity is refused (CE7247), not written.
func TestExplicitPass_ImageTypedKeyRefusesANonImageContext(t *testing.T) {
	e := imageObjectEngine(t, "Gallery.Note")
	_, err := e.Build(realImageDef(t), &ast.WidgetV3{
		Name:       "image10",
		Type:       "image",
		Properties: map[string]any{"imageObject": &ast.WidgetExpressionV3{Text: "$currentObject"}},
	})
	if err == nil || !strings.Contains(err.Error(), "System.Image") {
		t.Fatalf("want a System.Image refusal, got %v", err)
	}
}

func TestDescribeExplicitProperties_ImageBoundToTheObjectInContext(t *testing.T) {
	ctx, _ := newMockCtx(t)
	w := pluggableTypedPropWidget("imageSource", "Image", map[string]any{
		"Image":     "",
		"EntityRef": map[string]any{"$Type": "DomainModels$DirectEntityRef", "Entity": "Mod.Photo"},
	})
	got := strings.Join(appendExplicitProps(ctx, nil, extractExplicitProperties(ctx, w)), ", ")
	if got != "imageSource: $currentObject" {
		t.Errorf("describe = %q, want %q", got, "imageSource: $currentObject")
	}
}

// A `glyph` value on an image-typed key names no image. It fell through to the
// primitive fallback, which wrote nothing the widget reads, and exec reported
// success; it is refused with the spellings an image key takes.
func TestExplicitPass_ImageTypedKeyRefusesAGlyph(t *testing.T) {
	e := imageObjectEngine(t, "Gallery.Photo")
	_, err := e.Build(realImageDef(t), &ast.WidgetV3{
		Name:       "image11",
		Type:       "image",
		Properties: map[string]any{"imageObject": &ast.WidgetIcon{Kind: types.MenuIconGlyph, Code: 57377}},
	})
	if err == nil || !strings.Contains(err.Error(), "imageObject") || !strings.Contains(err.Error(), "image") {
		t.Fatalf("want a refusal naming imageObject as an image key, got %v", err)
	}
}

// check agrees with exec: the glyph on an image key is refused before anything
// is written, and an image spelling on the same key passes.
func TestCheck_ImageTypedKeyRefusesAGlyph(t *testing.T) {
	page := func(value string) string {
		return `create page M.P (Title: 'P', Layout: Atlas_Core.Atlas_Default) {
  image img1 (imageObject: ` + value + `)
};`
	}
	has := func(vs []string) bool {
		for _, v := range vs {
			if strings.HasPrefix(v, imageKeyGlyphRule+" ") {
				return true
			}
		}
		return false
	}
	if vs := issue1653Violations(t, page("glyph 57377")); !has(vs) {
		t.Errorf("check passes a glyph on the image key imageObject: %v", vs)
	}
	if vs := issue1653Violations(t, page("image Mod.Images.logo")); has(vs) {
		t.Errorf("check refuses an image on the image key imageObject: %v", vs)
	}
}
