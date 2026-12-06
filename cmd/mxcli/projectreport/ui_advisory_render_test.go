// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

// The advisory measures are a table of values under the score, each with its
// source, and no verdict: no status class on any cell, nothing in the stats.
func TestRenderUI_Advisory(t *testing.T) {
	home := UIPage{Name: "Shop.Home", Home: true, URL: "/", Status: UIPageChecked, Score: paletteScore(90),
		Advisory: &UIAdvisory{Width: 1280, Height: 720, Colourfulness: 21.37, Complexity: 412, Content: true, Balance: 0.8234, Symmetry: 0.4}}
	blank := UIPage{Name: "Shop.Blank", URL: "/p/blank", Status: UIPageChecked, Score: paletteScore(80),
		Advisory: &UIAdvisory{Width: 1280, Height: 720, Complexity: 1}}
	broken := UIPage{Name: "Shop.Broken", URL: "/p/broken", Status: UIPageChecked, Score: paletteScore(80),
		Advisory: &UIAdvisory{Error: "the screenshot: unexpected EOF"}}
	doc, md := renderUIMarkdown(t, UIData{Modes: []string{"light"}, Pages: []UIPage{home, blank, broken}}, nil)
	for _, want := range []string{
		"| `Shop.Home` (home page, `/`) | 21.4 (slightly colourful) | 412 | 0.82 | 0.40 |",
		"| `Shop.Blank` | 0.0 (not colourful) | 1 | — | — |",
		"| `Shop.Broken` | not measured: the screenshot: unexpected EOF |",
		"Hasler & Süsstrunk", "Ngo", "Reinecke",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	for _, s := range doc.Sections {
		if s.ID != "score" {
			continue
		}
		for _, b := range s.Blocks {
			if tb, ok := b.(Table); ok && len(tb.Columns) > 1 && tb.Columns[1] == "Colourfulness" {
				for _, row := range tb.Classes {
					for _, c := range row {
						if c != "" {
							t.Errorf("an advisory cell has a status: %q", c)
						}
					}
				}
			}
		}
	}
	for _, s := range doc.Stats {
		if strings.Contains(strings.ToLower(s.Label), "colour") || strings.Contains(strings.ToLower(s.Label), "complex") {
			t.Errorf("an advisory measure in the stats: %+v", s)
		}
	}
}
