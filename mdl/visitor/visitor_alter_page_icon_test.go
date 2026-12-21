// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// `set (Icon: …)` takes every icon form create page takes, and `none`
// (mendixlabs/mxcli#2231).
func TestAlterPageSetIcon(t *testing.T) {
	cases := []struct {
		src  string
		want ast.WidgetIcon
	}{
		{`'Atlas_Core.Atlas_Filled.checkmark'`, ast.WidgetIcon{Kind: types.MenuIconCollection, Name: "Atlas_Core.Atlas_Filled.checkmark"}},
		{`Atlas_Core.Atlas_Filled.checkmark`, ast.WidgetIcon{Kind: types.MenuIconCollection, Name: "Atlas_Core.Atlas_Filled.checkmark"}},
		{`image MyFirstModule.Images.logo`, ast.WidgetIcon{Kind: types.MenuIconImage, Name: "MyFirstModule.Images.logo"}},
		{`image 'MyFirstModule.Images.logo'`, ast.WidgetIcon{Kind: types.MenuIconImage, Name: "MyFirstModule.Images.logo"}},
		{`glyph 57377`, ast.WidgetIcon{Kind: types.MenuIconGlyph, Code: 57377}},
		{`none`, ast.WidgetIcon{Kind: types.MenuIconNone}},
		{`''`, ast.WidgetIcon{Kind: types.MenuIconNone}},
	}
	for _, tc := range cases {
		t.Run(tc.src, func(t *testing.T) {
			prog, errs := Build("alter page M.P {\n  set (Icon: " + tc.src + ") on btn;\n};")
			if len(errs) > 0 {
				t.Fatalf("parse errors: %v", errs)
			}
			op := prog.Statements[0].(*ast.AlterPageStmt).Operations[0].(*ast.SetPropertyOp)
			got, ok := op.Properties["Icon"].(*ast.WidgetIcon)
			if !ok || got == nil {
				t.Fatalf("Icon = %#v, want a *ast.WidgetIcon", op.Properties["Icon"])
			}
			if *got != tc.want {
				t.Fatalf("Icon = %#v, want %#v", *got, tc.want)
			}
		})
	}
}

// FormOrientation and LabelWidth reach the executor as the plain values the
// mutator reads (mendixlabs/mxcli#2232).
func TestAlterPageSetFormOrientation(t *testing.T) {
	prog, errs := Build("alter page M.P {\n  set (FormOrientation: Vertical, LabelWidth: 4) on dv1;\n};")
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	op := prog.Statements[0].(*ast.AlterPageStmt).Operations[0].(*ast.SetPropertyOp)
	if v := op.Properties["FormOrientation"]; v != "Vertical" {
		t.Errorf("FormOrientation = %#v", v)
	}
	if v := op.Properties["LabelWidth"]; v != 4 && v != int64(4) && v != float64(4) {
		t.Errorf("LabelWidth = %#v (%T)", v, v)
	}
}
