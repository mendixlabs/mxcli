// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"strings"
	"testing"
)

// A 1×1 PNG, base64.
const onePixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

// Each crop goes under the section of its finding, captioned with the
// finding's key and how it was taken; markdown says where they are; a page
// with none shows no gallery.
func TestRenderUI_Evidence(t *testing.T) {
	home := UIPage{Name: "Shop.Home", URL: "/", Status: UIPageChecked,
		UIModeResult: UIModeResult{Checked: 2, Passed: 1, Failed: 1, Failures: []UIContrast{{UIContrastText: UIContrastText{Widget: "txtFaint", Text: "Prices"}, Ratio: 2.1, Need: 4.5, FG: "#bbbbbb", Ground: "#ffffff"}}},
		Layout:       &UILayout{Widths: []int{1280, 390}, Findings: []UILayoutFinding{{Check: UILayoutCut, Widget: "lblCut", Detail: "cut", Widths: []int{390}, Count: 1}}},
		Wcag:         &UIWcag{Lang: "en", Headings: []int{1}, Findings: []UIWcagFinding{{Check: UIWcagName, Criterion: "4.1.2", Widget: "btnIcon", Detail: "a button with no accessible name", Count: 1}}},
		Evidence: []UIShot{
			{Key: "contrast:Shop.Home:txtFaint", Mode: "light", Width: 1280, PNG: onePixel},
			{Key: "layout:Shop.Home:cut:lblCut", Mode: "light", Width: 390, PNG: onePixel},
			{Key: "wcag:Shop.Home:name:btnIcon", Mode: "light", Width: 1280, PNG: onePixel},
		},
		EvidenceSkipped: 2,
	}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{home}}
	doc, md := renderUIMarkdown(t, d, nil)
	where := map[string]string{}
	for _, s := range doc.Sections {
		for _, b := range s.Blocks {
			if g, ok := b.(Gallery); ok {
				for _, sh := range g.Shots {
					where[sh.Caption] = s.ID
					if !strings.HasPrefix(sh.Src, "data:image/png;base64,") {
						t.Errorf("%s: src %q", sh.Caption, sh.Src[:20])
					}
				}
			}
		}
	}
	for caption, sec := range map[string]string{
		"`contrast:Shop.Home:txtFaint` · light, 1280 px": "contrast",
		"`layout:Shop.Home:cut:lblCut` · light, 390 px":  "layout",
		"`wcag:Shop.Home:name:btnIcon` · light, 1280 px": "wcag",
	} {
		if where[caption] != sec {
			t.Errorf("crop %q in section %q, want %q (have %v)", caption, where[caption], sec, where)
		}
	}
	if !strings.Contains(md, "3 findings have a screenshot in the HTML report") || !strings.Contains(md, "2 more") {
		t.Errorf("markdown does not point to the crops:\n%s", md)
	}
	var h bytes.Buffer
	if err := Render(&h, "html", doc); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(h.String(), `<img src="data:image/png;base64,`); n != 3 {
		t.Errorf("HTML has %d crops, want 3", n)
	}

	// Without crops, no gallery and no pointer.
	home.Evidence, home.EvidenceSkipped = nil, 0
	doc, md = renderUIMarkdown(t, UIData{Modes: []string{"light"}, Pages: []UIPage{home}}, nil)
	for _, s := range doc.Sections {
		for _, b := range s.Blocks {
			if _, ok := b.(Gallery); ok {
				t.Errorf("a gallery in %s with no crops", s.ID)
			}
		}
	}
	if strings.Contains(md, "screenshot in the HTML report") {
		t.Errorf("markdown points to crops that do not exist")
	}
}
