// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"strings"
	"testing"
)

// paletteScore is score measures whose only measured part is the palette, at
// on of 100 painted cells.
func paletteScore(on int) *UIScoreMeasures {
	m := &UIScoreMeasures{Width: 1280, Height: 720, Tokens: 5}
	m.Palette.Cells, m.Palette.OnCells, m.Palette.Cell = 100, on, 8
	return m
}

// The baseline section lists every page with what changed: the screenshot
// (changed, by how much; unchanged; new; gone; not compared, with why) and the
// score, overall and by part, and shows each changed region before and after.
func TestRenderUI_Baseline(t *testing.T) {
	home := UIPage{Name: "Shop.Home", Home: true, URL: "/", Status: UIPageChecked, Score: paletteScore(90)}
	menu := UIPage{Name: "Shop.Menu", URL: "/p/menu", Status: UIPageChecked, Score: paletteScore(80)}
	fresh := UIPage{Name: "Shop.Fresh", URL: "/p/fresh", Status: UIPageChecked}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{home, menu, fresh},
		Baseline: &UIBaseline{From: "docs/reports/ui-v1", Generated: "2026-11-01T10:00:00Z", Pages: []UIPageChange{
			{Name: "Shop.Home", Home: true, URL: "/", Shot: UIShotChanged, Score: paletteScore(70),
				Compare: &ShotCompare{Pixels: 1500, Share: 0.62, Before: [2]int{1280, 1897}, After: [2]int{1280, 1897},
					Regions: []ShotRegion{{X: 340, Y: 1599, W: 603, H: 71, Pixels: 1400, Before: onePixel, After: onePixel},
						{X: 10, Y: 10, W: 5, H: 5, Pixels: 100, Before: onePixel, After: onePixel}}, More: 2}},
			{Name: "Shop.Menu", URL: "/p/menu", Shot: UIShotUnchanged, Score: paletteScore(80),
				Compare: &ShotCompare{Before: [2]int{1280, 4290}, After: [2]int{1280, 4290}}},
			{Name: "Shop.Fresh", URL: "/p/fresh", Shot: UIShotNew},
			{Name: "Shop.Old", URL: "/p/old", Shot: UIShotGone},
			{Name: "Shop.Track", URL: "/p/track", Shot: UIShotNotCompared, Reason: "the page failed to load"},
		}}}
	doc, md := renderUIMarkdown(t, d, nil)
	var sec *Section
	for i := range doc.Sections {
		if doc.Sections[i].ID == "baseline" {
			sec = &doc.Sections[i]
		}
	}
	if sec == nil {
		t.Fatalf("no baseline section:\n%s", md)
	}
	for _, want := range []string{
		"docs/reports/ui-v1", "2026-11-01",
		"| `Shop.Home` (home page, `/`) | changed: 0.62% of the page, 4 regions |",
		"| 70 → 90 (+20) | Palette 70 → 90 |",
		"| `Shop.Menu` | unchanged | 80 → 80 |",
		"| `Shop.Fresh` | new: not in the baseline |",
		"| `Shop.Old` | gone: not in this run |",
		"| `Shop.Track` | not compared: the page failed to load |",
		"2 changes have a before and after in the HTML report",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	var captions []string
	for _, b := range sec.Blocks {
		if g, ok := b.(Gallery); ok {
			for _, s := range g.Shots {
				captions = append(captions, s.Caption)
			}
		}
	}
	want := []string{
		"`Shop.Home` · change 1 of 4, at 340, 1599 (603×71 px) · before",
		"`Shop.Home` · change 1 of 4 · after",
		"`Shop.Home` · change 2 of 4, at 10, 10 (5×5 px) · before",
		"`Shop.Home` · change 2 of 4 · after",
	}
	if strings.Join(captions, "\n") != strings.Join(want, "\n") {
		t.Errorf("crops:\n%s\nwant\n%s", strings.Join(captions, "\n"), strings.Join(want, "\n"))
	}
	found := false
	for _, s := range doc.Stats {
		if s.Label == "changed since the baseline" {
			found = true
			if s.Value != "1 of 2" || s.Status != "warn" {
				t.Errorf("stat: %+v", s)
			}
		}
	}
	if !found {
		t.Errorf("no baseline stat: %+v", doc.Stats)
	}
	var h bytes.Buffer
	if err := Render(&h, "html", doc); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(h.String(), `<img src="data:image/png;base64,`); n != 4 {
		t.Errorf("HTML has %d crops, want 4", n)
	}

	// Without a baseline, no section and no stat.
	d.Baseline = nil
	doc, _ = renderUIMarkdown(t, d, nil)
	for _, s := range doc.Sections {
		if s.ID == "baseline" {
			t.Errorf("a baseline section with no baseline")
		}
	}
}
