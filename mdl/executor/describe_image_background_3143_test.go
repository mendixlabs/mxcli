// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3143 — an Image used as a background (`isBackgroundImage: true`)
// holds widgets in its `content` slot. DESCRIBE printed neither the setting nor
// the slot, so a rewrite from DESCRIBE deleted the widgets on the image.
func TestDescribeImage_BackgroundAndContent_3143(t *testing.T) {
	e := imageObjectEngine(t, "")
	widget, err := e.Build(realImageDef(t), &ast.WidgetV3{
		Name: "imgBack",
		Type: "image",
		Properties: map[string]any{
			"ImageType":         "imageUrl",
			"ImageUrl":          "https://example.com/a.png",
			"IsBackgroundImage": true,
		},
		Children: []*ast.WidgetV3{{
			Type: "content",
			Children: []*ast.WidgetV3{{
				Name: "txtInner", Type: "dynamictext",
				Properties: map[string]any{"Content": "Inner text"},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	stored := storedCustomWidget(t, widget)

	ctx, buf := newMockCtx(t)
	w := rawWidget{Name: "imgBack", Type: "CustomWidgets$CustomWidget", RenderMode: "image"}
	extractImageProperties(ctx, stored, &w)
	outputWidgetMDLV3(ctx, w, 0)
	got := buf.String()
	for _, want := range []string{"isBackgroundImage: true", "content {", "txtInner"} {
		if !strings.Contains(got, want) {
			t.Errorf("describe lost %q:\n%s", want, got)
		}
	}
}

// CONTROL: an ordinary image describes with no background setting and no body.
func TestDescribeImage_PlainImageNoBackground_3143(t *testing.T) {
	e := imageObjectEngine(t, "")
	widget, err := e.Build(realImageDef(t), &ast.WidgetV3{
		Name: "img", Type: "image",
		Properties: map[string]any{"ImageType": "imageUrl", "ImageUrl": "https://example.com/a.png"},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	ctx, buf := newMockCtx(t)
	w := rawWidget{Name: "img", Type: "CustomWidgets$CustomWidget", RenderMode: "image"}
	extractImageProperties(ctx, storedCustomWidget(t, widget), &w)
	outputWidgetMDLV3(ctx, w, 0)
	if got := buf.String(); strings.Contains(got, "isBackgroundImage") || strings.Contains(got, "{") {
		t.Errorf("plain image described with a background or body:\n%s", got)
	}
}
