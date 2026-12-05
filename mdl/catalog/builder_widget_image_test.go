// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"reflect"
	"testing"
)

// imageWidget is the Image pluggable widget as Studio Pro stores it (measured
// on PedApp, Mendix 10): its property keys are in Type.ObjectType.PropertyTypes
// and each value in Object.Properties points back at its type by TypePointer.
func imageWidget(id, name, datasource string, background bool, alt map[string]any) map[string]any {
	return pluggableWithImageKeys("com.mendix.widget.web.image.Image", id, name, datasource, background, alt)
}

func pluggableWithImageKeys(widgetID, id, name, datasource string, background bool, alt map[string]any) map[string]any {
	keys := []string{"datasource", "isBackgroundImage", "alternativeText"}
	var types, props []any
	types, props = append(types, int32(2)), append(props, int32(2))
	for i, k := range keys {
		tid := map[string]any{"Subtype": int32(0), "Data": "dHlwZQ" + k}
		types = append(types, map[string]any{"$ID": tid, "$Type": "CustomWidgets$WidgetPropertyType", "PropertyKey": k})
		v := map[string]any{"$Type": "CustomWidgets$WidgetValue", "PrimitiveValue": "", "TextTemplate": nil}
		switch k {
		case "datasource":
			v["PrimitiveValue"] = datasource
		case "isBackgroundImage":
			v["PrimitiveValue"] = map[bool]string{true: "true", false: "false"}[background]
		case "alternativeText":
			v["TextTemplate"] = alt
		}
		props = append(props, map[string]any{"$ID": "p" + id + string(rune('0'+i)), "$Type": "CustomWidgets$WidgetProperty", "TypePointer": tid, "Value": v})
	}
	return wid(id, name, "CustomWidgets$CustomWidget", map[string]any{
		"Type":   map[string]any{"WidgetId": widgetID, "ObjectType": map[string]any{"PropertyTypes": types}},
		"Object": map[string]any{"$Type": "CustomWidgets$WidgetObject", "Properties": props},
	})
}

// A11Y001 reads an image's alternative text and how it is shown. The Image
// widget renders an empty alternative text as <img alt="" role="img">: the
// explicit role cancels alt="", so the image has no name (measured on
// GitPizza, Mendix 11.16). A background image draws no <img>; an icon is not an
// image element either.
func TestWidgetImageAlternativeText(t *testing.T) {
	page := wid("dv", "dvShop", "Forms$DataView", map[string]any{
		"Widgets": bsonList(
			imageWidget("i1", "imgLogo", "image", false, clientTemplate(rawText("en_US", "Shop logo", "nl_NL", "Winkellogo"))),
			imageWidget("i2", "imgHero", "imageUrl", false, clientTemplate(rawText("en_US", ""))),
			imageWidget("i3", "imgBackdrop", "image", true, clientTemplate(rawText())),
			imageWidget("i4", "imgIcon", "icon", false, nil),
			wid("s1", "staticImage1", "Forms$StaticImageViewer", map[string]any{
				"AlternativeText": clientTemplate(rawText("en_US", "Success")),
			}),
			// controls: another pluggable widget with the same keys, and a
			// button, are not images
			pluggableWithImageKeys("com.example.Gallery", "g1", "galPhotos", "image", false, clientTemplate(rawText("en_US", "Photos"))),
			wid("b1", "btnGo", "Forms$ActionButton", map[string]any{"CaptionTemplate": clientTemplate(rawText("en_US", "Go"))}),
		),
	})
	rows := extractWidgetsRecursive(page)
	for _, c := range []struct {
		name, source string
		alt          map[string]string
	}{
		{"imgLogo", "image", map[string]string{"en_US": "Shop logo", "nl_NL": "Winkellogo"}},
		{"imgHero", "imageUrl", nil},
		{"imgBackdrop", "background", nil},
		{"imgIcon", "icon", nil},
		{"staticImage1", "static", map[string]string{"en_US": "Success"}},
		{"btnGo", "", nil},
		{"galPhotos", "", nil},
	} {
		w := widgetByName(rows, c.name)
		if w == nil {
			t.Fatalf("%s not indexed", c.name)
		}
		if w.ImageSource != c.source || !reflect.DeepEqual(w.AlternativeTexts, c.alt) {
			t.Errorf("%s: source %q alt %v, want %q %v", c.name, w.ImageSource, w.AlternativeTexts, c.source, c.alt)
		}
	}
}
