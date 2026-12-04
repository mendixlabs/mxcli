// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func scoreMeasures(t *testing.T, js string) *UIScoreMeasures {
	t.Helper()
	var m UIScoreMeasures
	if err := json.Unmarshal([]byte(js), &m); err != nil {
		t.Fatal(err)
	}
	return &m
}

// A band scores 100 inside it, falls to 0 at twice its upper bound above it,
// and to 0 at zero below it.
func TestUIBand(t *testing.T) {
	for _, c := range []struct{ v, lo, hi, want float64 }{
		{0.45, 0.3, 0.6, 100}, {0.3, 0.3, 0.6, 100}, {0.6, 0.3, 0.6, 100},
		{0.15, 0.3, 0.6, 50}, {0, 0.3, 0.6, 0}, {0.9, 0.3, 0.6, 50}, {1.2, 0.3, 0.6, 0}, {2, 0.3, 0.6, 0},
		{8, 0, 6, 100 * (1 - 2.0/6)}, {2, 0, 2, 100}, {3, 0, 2, 50},
	} {
		if got := uiBand(c.v, c.lo, c.hi); math.Abs(got-c.want) > 0.01 {
			t.Errorf("uiBand(%v, %v, %v) = %.2f, want %.2f", c.v, c.lo, c.hi, got, c.want)
		}
	}
}

const scoreJSON = `{"width":1280,"height":720,"fontScale":[12,14,16],"spaceScale":[0,4,8,16],"tokens":40,
 "palette":{"cells":1000,"onCells":900,"cell":8,"off":[{"colour":"#23240f","px2":6400}]},
 "type":{"chars":400,"onChars":300,"distinct":3,"sizes":[{"px":14,"chars":300,"on":true},{"px":13,"chars":100,"on":false}]},
 "faces":{"families":[{"name":"Geist","chars":300},{"name":"JetBrains Mono","chars":90},{"name":"Times","chars":10}],
   "weights":[{"name":"400","chars":200},{"name":"500","chars":100},{"name":"600","chars":50},{"name":"700","chars":50}]},
 "lineLength":{"chars":0,"inBand":0},"lineHeight":{"chars":0,"ok":0},
 "spacing":{"values":20,"onValues":10,"off":[{"px":14,"count":6},{"px":6,"count":4}]},
 "alignment":{"containers":5,"columns":10,"lines":12,"near":3,"worst":[{"widget":"pcard","lines":3,"columns":1,"near":1,"edge":"left","at":[0,2,14]}]},
 "density":{"cells":150,"total":1000}}`

func TestUIScoreParts_EachPartItsFormula(t *testing.T) {
	parts := UIScoreParts(*scoreMeasures(t, scoreJSON))
	by := map[string]UIScorePart{}
	var order []string
	for _, p := range parts {
		by[p.Part] = p
		order = append(order, p.Part)
	}
	if strings.Join(order, " ") != strings.Join(uiScoreOrder, " ") {
		t.Errorf("parts in order %v, want %v", order, uiScoreOrder)
	}
	want := map[string]float64{
		UIScorePalette:   90,                       // 900 of 1000 cells
		UIScoreType:      75,                       // 300 of 400 characters on the scale
		UIScoreFaces:     (50 + 100*(1-1.0/3)) / 2, // 3 families (0 at 4), 4 weights (0 at 6)
		UIScoreSpacing:   50,                       // 10 of 20 values
		UIScoreAlignment: 100 * 10.0 / 15,          // 10 columns over 12 lines and 3 near misses
		UIScoreDensity:   50,                       // 15%, half of 30%
	}
	for part, w := range want {
		p := by[part]
		if !p.Measured || math.Abs(p.Score-w) > 0.01 {
			t.Errorf("%s = %.2f (measured %v), want %.2f", part, p.Score, p.Measured, w)
		}
	}
	// No text wraps: line length and height have nothing to measure and are
	// left out, not given full marks.
	for _, part := range []string{UIScoreLineLength, UIScoreLineHeight} {
		if by[part].Measured || by[part].Why == "" {
			t.Errorf("%s: %+v, want not measured with why", part, by[part])
		}
	}
	// What to change names the culprits.
	for part, s := range map[string]string{
		UIScorePalette: "#23240f", UIScoreType: "13 px: 100 characters", UIScoreSpacing: "14 px ×6",
		UIScoreAlignment: "`pcard`: content on 3 left edges (0, 2, 14 px in) for 1 column, 1 within 3 px",
		UIScoreFaces:     "families: Geist (300), JetBrains Mono (90), Times (10)", UIScoreDensity: "sparse",
	} {
		if got := strings.Join(by[part].Change, "; "); !strings.Contains(got, s) {
			t.Errorf("%s change = %q, want %q", part, got, s)
		}
	}
	if !strings.Contains(by[UIScoreType].Target, "12, 14, 16 px") {
		t.Errorf("type target names the scale: %q", by[UIScoreType].Target)
	}
}

// Without a declared type scale, the part is the count of sizes; without a
// spacing scale or colour tokens, those parts are left out.
func TestUIScoreParts_WithoutScales(t *testing.T) {
	m := scoreMeasures(t, scoreJSON)
	m.FontScale, m.SpaceScale, m.Tokens = nil, nil, 0
	m.Type.Distinct = 9
	by := map[string]UIScorePart{}
	for _, p := range UIScoreParts(*m) {
		by[p.Part] = p
	}
	if p := by[UIScoreType]; !p.Measured || math.Abs(p.Score-50) > 0.01 || !strings.Contains(p.Target, "6 sizes or fewer") {
		t.Errorf("type without a scale: %+v, want 50 for 9 sizes", p)
	}
	if by[UIScoreSpacing].Measured || by[UIScorePalette].Measured {
		t.Errorf("spacing and palette without scales are not measured: %+v %+v", by[UIScoreSpacing], by[UIScorePalette])
	}
}

func TestRenderUI_Score(t *testing.T) {
	home := scoreMeasures(t, scoreJSON)
	menu := scoreMeasures(t, scoreJSON)
	menu.Palette.OnCells, menu.Type.OnChars, menu.Spacing.OnValues = 1000, 400, 20
	menu.Alignment.Lines, menu.Alignment.Near, menu.Density.Cells = 10, 0, 450
	menu.Faces.Families, menu.Faces.Weights = menu.Faces.Families[:1], menu.Faces.Weights[:2]
	page := func(name, url string, m *UIScoreMeasures) UIPage {
		return UIPage{Name: name, URL: url, Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 3, Passed: 3}, Score: m}
	}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{
		page("Shop.Home", "/", home), page("Shop.Menu", "/p/menu", menu),
		{Name: "Shop.Edit", Status: UIPageNotChecked, Reason: "needs a parameter"},
	}}
	// The home page is sparse by design: its density part is accepted and
	// taken out of its score.
	ann := &Annotations{Items: map[string]Note{"score:density:Shop.Home": {Status: "accepted", Note: "a landing page"}}}
	doc, out := renderUIMarkdown(t, d, ann)

	// Home without density: (90 + 75 + 58.33 + 50 + 66.67) / 5 = 68; menu all
	// 100 over six measured parts. The mean is 84.
	var stat Stat
	for _, s := range doc.Stats {
		if s.Label == "visual consistency" {
			stat = s
		}
	}
	if stat.Value != "84" || !strings.Contains(stat.Note, "mean of 2 pages, 68–100") || !strings.Contains(stat.Note, "not a verdict") {
		t.Errorf("score stat: %+v", stat)
	}
	var sec Section
	for _, s := range doc.Sections {
		if s.ID == "score" {
			sec = s
		}
	}
	tbl, ok := sec.Blocks[0].(Table)
	if !ok || len(tbl.Rows) != 2 {
		t.Fatalf("score table: %+v", sec.Blocks)
	}
	if got := tbl.Rows[0]; got[1] != "68" || got[len(got)-1] != "50 (accepted)" || got[7] != "n/a" {
		t.Errorf("home row = %v", got)
	}
	if got := tbl.Rows[1]; got[1] != "100" {
		t.Errorf("menu row = %v", got)
	}
	for _, want := range []string{
		"## Visual consistency", "not beauty", "never decides readiness",
		"`score:type:Shop.Home`", "13 px: 100 characters", "`pcard`: content on 3 left edges",
		"accepted: a landing page",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	// The menu page scores 90 or more on every part: no row to change.
	if strings.Contains(out, "`score:type:Shop.Menu`") {
		t.Errorf("a part of 100 listed to change")
	}
}

// A report from before the score, or run with --score=false, has no score
// tile and no section: not scored is not a score.
func TestRenderUI_WithoutScoreSaysNothingAboutIt(t *testing.T) {
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{{Name: "Shop.Home", URL: "/", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}}}}
	doc, _ := renderUIMarkdown(t, d, nil)
	for _, s := range doc.Stats {
		if s.Label == "visual consistency" {
			t.Errorf("a score tile without a score run")
		}
	}
	for _, s := range doc.Sections {
		if s.ID == "score" {
			t.Errorf("a score section without a score run")
		}
	}
}
