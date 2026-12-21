// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// `set (Icon: …)` hands the mutator the icon create page would build, of the
// kind written, and `none` hands it nil (mendixlabs/mxcli#2231).
func TestApplySetProperty_Icon(t *testing.T) {
	cases := []struct {
		name string
		in   *ast.WidgetIcon
		want *pages.Icon
	}{
		{"collection", &ast.WidgetIcon{Kind: types.MenuIconCollection, Name: "Atlas_Core.Atlas_Filled.checkmark"},
			&pages.Icon{Kind: types.MenuIconCollection, Image: "Atlas_Core.Atlas_Filled.checkmark"}},
		{"image", &ast.WidgetIcon{Kind: types.MenuIconImage, Name: "M.Images.logo"},
			&pages.Icon{Kind: types.MenuIconImage, Image: "M.Images.logo"}},
		{"glyph", &ast.WidgetIcon{Kind: types.MenuIconGlyph, Code: 57377},
			&pages.Icon{Kind: types.MenuIconGlyph, Code: 57377}},
		{"none", &ast.WidgetIcon{Kind: types.MenuIconNone}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var called bool
			var got any
			m := &mock.MockPageMutator{
				SetWidgetPropertyFunc: func(w, prop string, v any) error {
					if w != "btnSave" || prop != "Icon" {
						t.Errorf("SetWidgetProperty(%q, %q)", w, prop)
					}
					called, got = true, v
					return nil
				},
			}
			ctx, _ := newMockCtx(t)
			op := &ast.SetPropertyOp{
				Target:     ast.WidgetRef{Widget: "btnSave"},
				Properties: map[string]any{"Icon": tc.in},
			}
			if err := applySetPropertyMutator(ctx, m, op, "MyModule", model.ID("mod")); err != nil {
				t.Fatalf("set: %v", err)
			}
			if !called {
				t.Fatal("SetWidgetProperty not called")
			}
			icon, ok := got.(*pages.Icon)
			if !ok {
				t.Fatalf("value = %T, want *pages.Icon", got)
			}
			if tc.want == nil {
				if icon != nil {
					t.Fatalf("value = %#v, want a nil icon", icon)
				}
				return
			}
			if icon == nil || icon.Kind != tc.want.Kind || icon.Image != tc.want.Image || icon.Code != tc.want.Code {
				t.Fatalf("value = %#v, want %#v", icon, tc.want)
			}
		})
	}
}
