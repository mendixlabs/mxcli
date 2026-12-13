// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// #3010: the Image widget's editorConfig hides `iconSize` unless the image is
// an icon AND `imageIcon.type` is "glyph" or "icon". The check handed the
// JavaScript the Icon value as `{type: "&{collection …}"}` — the Go formatting
// of the AST value — so every `iconSize` on an icon image was reported hidden
// (MDL-WIDGET10, CE0463). mx check builds it clean with iconSize 32.
func imageIconSizeViolations(t *testing.T, imageProps string) []string {
	t.Helper()
	src := "mdl 1;\ncreate page Mod.P (title: 'P', layout: Atlas_Core.Atlas_Default) {\n" +
		"  image img1 (" + imageProps + ")\n};\n"
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	var out []string
	for _, v := range ValidateWidgetProperties(prog, "../../testdata/expr-checker/minimal.mpr") {
		if v.RuleID == "MDL-WIDGET10" && strings.Contains(v.Message, "iconSize") {
			out = append(out, v.Message)
		}
	}
	return out
}

func TestImageIconSize_ShownForIcons_3010(t *testing.T) {
	for _, icon := range []string{"Icon: 'Atlas_Core.Atlas_Filled.user'", "Icon: glyph 57377"} {
		if got := imageIconSizeViolations(t, "ImageType: icon, "+icon+", IconSize: 32"); len(got) != 0 {
			t.Errorf("%s: iconSize reported hidden:\n%s", icon, strings.Join(got, "\n"))
		}
	}
}

// CONTROL: outside icon mode iconSize IS hidden, and a non-default value is CE0463.
func TestImageIconSize_HiddenOutsideIconMode_3010(t *testing.T) {
	if got := imageIconSizeViolations(t, "ImageType: imageUrl, ImageUrl: 'https://x/y.png', IconSize: 32"); len(got) != 1 {
		t.Errorf("want one MDL-WIDGET10 for iconSize on a URL image, got %q", got)
	}
}
