// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// ako/mxcli#3377 (mendixlabs/mxcli#2279): `<key>: glyph N` or `<key>: image X`
// on a scalar pluggable key (TextTemplate, Integer, Enumeration, …) parses as a
// typed icon, fell into the scalar switch's default branch in the explicit
// pass and was skipped — no parse error, no check error, exec reporting
// success, and the author's value gone. An icon names nothing a scalar key
// stores, so it is refused like a glyph on an image key (MDL-WIDGET60).
func TestExplicitPass_ScalarKeyRefusesATypedIcon_3377(t *testing.T) {
	for _, tc := range []struct {
		key  string
		icon *ast.WidgetIcon
	}{
		{"alternativeText", &ast.WidgetIcon{Kind: types.MenuIconGlyph, Code: 57377}},
		{"height", &ast.WidgetIcon{Kind: types.MenuIconImage, Name: "Mod.Images.logo"}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			e := imageObjectEngine(t, "")
			_, err := e.Build(realImageDef(t), &ast.WidgetV3{
				Name:       "image12",
				Type:       "image",
				Properties: map[string]any{"ImageType": "icon", tc.key: tc.icon},
			})
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("want a refusal naming %s, got %v", tc.key, err)
			}
		})
	}
}

func TestCheck_ScalarKeyRefusesATypedIcon_3377(t *testing.T) {
	page := func(prop string) string {
		return `create page M.P (Title: 'P', Layout: Atlas_Core.Atlas_Default) {
  image img1 (` + prop + `)
};`
	}
	has := func(vs []string) bool {
		for _, v := range vs {
			if strings.HasPrefix(v, scalarKeyIconRule+" ") {
				return true
			}
		}
		return false
	}
	for _, prop := range []string{"alternativeText: glyph 57377", "height: image Mod.Images.logo"} {
		if vs := issue1653Violations(t, page(prop)); !has(vs) {
			t.Errorf("check passes `%s` on a scalar key: %v", prop, vs)
		}
	}
	// Controls: an icon on the icon key, and a scalar on the scalar key.
	for _, prop := range []string{"imageIcon: glyph 57377", "height: 40"} {
		if vs := issue1653Violations(t, page(prop)); has(vs) {
			t.Errorf("check refuses `%s`: %v", prop, vs)
		}
	}
}

// The second half: an icon error reached through a pluggable key named the
// key `Icon:`, which sent the author to the wrong line.
func TestPluggableIconValue_ErrorNamesTheKey_3377(t *testing.T) {
	_, err := pluggableIconValue(&ast.WidgetV3{Name: "rating1"}, "emptyIcon", &ast.WidgetIcon{Kind: types.MenuIconGlyph})
	if err == nil || !strings.Contains(err.Error(), "`emptyIcon: glyph`") || strings.Contains(err.Error(), "`Icon: glyph") {
		t.Errorf("want the error to name emptyIcon, got %v", err)
	}
	_, err = pluggableIconValue(&ast.WidgetV3{Name: "acc1"}, "expandIcon", &ast.WidgetIcon{Kind: types.MenuIconCollection})
	if err == nil || !strings.Contains(err.Error(), "`expandIcon:`") {
		t.Errorf("want the error to name expandIcon, got %v", err)
	}
	// Control: the widget's own `Icon:` keeps its wording.
	_, err = buildIconElement("btn1", "Icon", &ast.WidgetIcon{Kind: types.MenuIconGlyph})
	if err == nil || !strings.Contains(err.Error(), "`Icon: glyph`") {
		t.Errorf("Icon: wording changed: %v", err)
	}
}
