// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

func TestParseUIScoreWeights(t *testing.T) {
	w, err := ParseUIScoreWeights([]string{"palette=3", "spacing=0", "line-length=0.5"})
	if err != nil || w[UIScorePalette] != 3 || w[UIScoreSpacing] != 0 || w[UIScoreLineLength] != 0.5 || len(w) != 3 {
		t.Errorf("weights: %v, %v", w, err)
	}
	if w, err := ParseUIScoreWeights(nil); err != nil || w != nil {
		t.Errorf("no weights: %v, %v", w, err)
	}
	for _, bad := range []string{"colour=2", "palette=-1", "palette", "palette=x", "palette=101"} {
		if _, err := ParseUIScoreWeights([]string{bad}); err == nil {
			t.Errorf("%q is accepted", bad)
		}
	}
}

// A weighted page score is the weighted mean of its measured parts; a part
// weighted 0 is off: shown, not counted, not listed to change. The weights
// used are said on the page.
func TestRenderUI_ScoreWeights(t *testing.T) {
	page := UIPage{Name: "Shop.Home", URL: "/", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 3, Passed: 3},
		Score: scoreMeasures(t, scoreJSON)}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{page}}
	score := func(d UIData) (Stat, string, Section) {
		doc, md := renderUIMarkdown(t, d, nil)
		var st Stat
		for _, s := range doc.Stats {
			if s.Label == "visual consistency" {
				st = s
			}
		}
		var sec Section
		for _, s := range doc.Sections {
			if s.ID == "score" {
				sec = s
			}
		}
		return st, md, sec
	}
	// Equal weights: (90 + 75 + 58.3 + 50 + 66.7 + 50) / 6 = 65.
	if st, md, _ := score(d); st.Value != "65" || strings.Contains(md, "Weights:") {
		t.Errorf("equal weights: %+v", st)
	}
	// Palette ×3, spacing off, type ×1 as by default: (3×90 + 75 + 58.3 + 66.7 + 50) / 7 = 74.
	d.ScoreWeights = map[string]float64{UIScorePalette: 3, UIScoreSpacing: 0, UIScoreType: 1}
	st, md, sec := score(d)
	if st.Value != "74" {
		t.Errorf("weighted: %+v", st)
	}
	for _, want := range []string{"Weights: Palette ×3, Spacing off; the rest ×1", "| 50 (off) |"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	for _, b := range sec.Blocks {
		if tb, ok := b.(Table); ok && tb.Columns[0] == "Part" {
			for _, r := range tb.Rows {
				if r[0] == uiScoreNames[UIScoreSpacing] {
					t.Errorf("a part that is off is listed to change: %v", r)
				}
			}
		}
	}
	// Every part off: no score.
	d.ScoreWeights = map[string]float64{}
	for _, p := range uiScoreOrder {
		d.ScoreWeights[p] = 0
	}
	if st, _, _ := score(d); st.Label != "" {
		t.Errorf("a score with every part off: %+v", st)
	}
}

// The baseline is scored with this run's weights on both sides, so a
// change of weights is not a change of the page.
func TestUIScoreMove_UsesTheWeights(t *testing.T) {
	p := UIPage{Name: "Shop.Home"}
	before, after := paletteScore(70), paletteScore(90)
	if s, _ := uiScoreMove(p, *before, *after, nil, nil); s != "70 → 90 (+20)" {
		t.Errorf("equal weights: %q", s)
	}
	if s, _ := uiScoreMove(p, *before, *after, nil, map[string]float64{UIScorePalette: 0}); s != "" {
		t.Errorf("palette off: %q", s)
	}
}
