// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

// A list repeats its widgets: the same card cut at two widths, three times at
// the phone width, is one finding seen at both widths, three times at worst.
func TestUILayoutMerge_OneFindingPerCheckAndWidget(t *testing.T) {
	cut := UILayoutFinding{Check: UILayoutCut, Widget: "c5v", Text: "toppings", Detail: "cut"}
	small := UILayoutFinding{Check: UILayoutSmall, Widget: "btnDel", Detail: "16×16"}
	hs := UILayoutFinding{Check: UILayoutHScroll, Widget: "dgOrders", Detail: "wide"}
	got := UILayoutMerge([]int{390, 1280}, map[int][]UILayoutFinding{
		1280: {cut, small},
		390:  {small, cut, cut, cut, hs},
	})
	if len(got) != 3 {
		t.Fatalf("findings = %+v, want 3", got)
	}
	// Ordered by check: horizontal scroll, cut, small.
	if got[0].Check != UILayoutHScroll || got[1].Check != UILayoutCut || got[2].Check != UILayoutSmall {
		t.Errorf("order = %s, %s, %s", got[0].Check, got[1].Check, got[2].Check)
	}
	if c := got[1]; c.Count != 3 || len(c.Widths) != 2 || c.Widths[0] != 1280 || c.Widths[1] != 390 {
		t.Errorf("the cut card: %+v, want 3× at 1280 and 390", c)
	}
	if h := got[0]; h.Count != 1 || len(h.Widths) != 1 || h.Widths[0] != 390 {
		t.Errorf("horizontal scroll at the phone only: %+v", h)
	}
}

func TestRenderUI_Layout(t *testing.T) {
	page := func(name, url string, fs ...UILayoutFinding) UIPage {
		return UIPage{Name: name, URL: url, Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 3, Passed: 3},
			Layout: &UILayout{Widths: []int{1280, 768, 390}, Findings: fs}}
	}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{
		page("Shop.Menu", "/p/menu",
			UILayoutFinding{Check: UILayoutCut, Widget: "c5v", Text: "toppings: ['Cup-and-char", Detail: "125 px cut off at the side by `pcard`, with no ellipsis", Widths: []int{1280, 768, 390}, Count: 6},
			UILayoutFinding{Check: UILayoutSpill, Widget: "cardTitle", Text: "Customer_Order_Line", Detail: "runs 40 px out of `card`", Widths: []int{390}, Count: 1},
		),
		page("Shop.Home", "/",
			UILayoutFinding{Check: UILayoutTouching, Widget: "btnA + btnB", Detail: "0 px apart", Widths: []int{1280}, Count: 1},
		),
	}}
	ann := &Annotations{Items: map[string]Note{"layout:Shop.Home:touching:btnA + btnB": {Status: "accepted", Note: "a split button"}}}
	doc, out := renderUIMarkdown(t, d, ann)
	var stat Stat
	for _, s := range doc.Stats {
		if s.Label == "layout findings, open" {
			stat = s
		}
	}
	// Three findings, one accepted; of the two open, the cut text is a
	// problem and the spill a warning: the tile is bad.
	if stat.Value != "2" || !strings.Contains(stat.Note, "of 3") || !strings.Contains(stat.Note, "1280, 768, 390") ||
		!strings.Contains(stat.Note, "1 cut off") || stat.Status != "bad" {
		t.Errorf("layout stat: %+v", stat)
	}
	for _, want := range []string{
		"## Layout", "cut off", "`c5v`", "(6×)", "1280, 768, 390", "`layout:Shop.Menu:cut:c5v`",
		"spills out of its box", "overflow-wrap", "accepted: a split button",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	var sec Section
	for _, s := range doc.Sections {
		if s.ID == "layout" {
			sec = s
		}
	}
	tbl, ok := sec.Blocks[0].(Table)
	if !ok || len(tbl.Rows) != 3 {
		t.Fatalf("layout table: %+v", sec.Blocks)
	}
	// The spill is a warning, not a failure; the accepted row is ok.
	if got := []string{tbl.Classes[0][5], tbl.Classes[1][5], tbl.Classes[2][5]}; got[0] != "bad" || got[1] != "warn" || got[2] != "ok" {
		t.Errorf("status classes = %v, want bad, warn, ok", got)
	}
}

// A report from before layout, or one run with --layout=false, has no layout
// section and no layout tile: not measured is not "no findings".
func TestRenderUI_WithoutLayoutSaysNothingAboutIt(t *testing.T) {
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{{Name: "Shop.Home", URL: "/", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}}}}
	doc, _ := renderUIMarkdown(t, d, nil)
	for _, s := range doc.Stats {
		if strings.Contains(s.Label, "layout") {
			t.Errorf("a layout tile without a layout run: %+v", s)
		}
	}
	for _, s := range doc.Sections {
		if s.ID == "layout" {
			t.Errorf("a layout section without a layout run")
		}
	}
}

// ako/mxcli#2901: a mismatched control group is a warning, unequal siblings
// information; neither makes the layout tile bad, and both list after the
// checks that lose content.
func TestRenderUI_AlignmentChecksAreWarningAndInformation(t *testing.T) {
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{{Name: "Shop.Dashboard", URL: "/p/dash", Status: UIPageChecked,
		UIModeResult: UIModeResult{Checked: 1, Passed: 1},
		Layout: &UILayout{Widths: []int{1280}, Findings: UILayoutMerge([]int{1280}, map[int][]UILayoutFinding{1280: {
			{Check: UILayoutUnequal, Widget: "kpiRow", Detail: "4 × `div.card` in one row, 88–149 px tall"},
			{Check: UILayoutMismatched, Widget: "dgOrders › div.filter-container", Detail: "38, 32 px tall"},
			{Check: UILayoutTouching, Widget: "a + b", Detail: "0 px apart"},
		}})}}}}
	doc, out := renderUIMarkdown(t, d, nil)
	var stat Stat
	for _, s := range doc.Stats {
		if s.Label == "layout findings, open" {
			stat = s
		}
	}
	if stat.Value != "3" || stat.Status != "warn" {
		t.Errorf("layout stat: %+v, want 3 open, warn", stat)
	}
	for _, want := range []string{"mismatched control group", "unequal siblings", "`layout:Shop.Dashboard:unequal:kpiRow`", "min-height", "align-items: stretch"} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	var tbl Table
	for _, s := range doc.Sections {
		if s.ID == "layout" {
			tbl, _ = s.Blocks[0].(Table)
		}
	}
	if len(tbl.Rows) != 3 {
		t.Fatalf("layout table: %+v", tbl)
	}
	got := []string{tbl.Rows[0][0] + "=" + tbl.Classes[0][5], tbl.Rows[1][0] + "=" + tbl.Classes[1][5], tbl.Rows[2][0] + "=" + tbl.Classes[2][5]}
	if strings.Join(got, ", ") != "buttons touch=warn, mismatched control group=warn, unequal siblings=info" {
		t.Errorf("rows = %v", got)
	}
}

// ako/mxcli#3302: unequal siblings advised on height when only their widths
// differed. The advice is about the dimension that differs.
func TestRenderUI_UnequalSiblingsAdviseOnTheDimensionThatDiffers(t *testing.T) {
	tall := UIUnequalFix(true, false)
	wide := UIUnequalFix(false, true)
	both := UIUnequalFix(true, true)
	if !strings.Contains(tall, "min-height") || strings.Contains(tall, "width") {
		t.Errorf("height advice: %q", tall)
	}
	if !strings.Contains(wide, "width") || strings.Contains(wide, "min-height") {
		t.Errorf("width advice: %q", wide)
	}
	if !strings.Contains(both, "min-height") || !strings.Contains(both, "width") {
		t.Errorf("advice for both: %q", both)
	}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{{Name: "Shop.Dashboard", URL: "/p/dash", Status: UIPageChecked,
		UIModeResult: UIModeResult{Checked: 1, Passed: 1},
		Layout: &UILayout{Widths: []int{1280}, Findings: UILayoutMerge([]int{1280}, map[int][]UILayoutFinding{1280: {
			{Check: UILayoutUnequal, Widget: "tiles", Detail: "2 × `div.tile` in one row, 150–200 px wide", Fix: wide},
		}})}}}}
	doc, _ := renderUIMarkdown(t, d, nil)
	for _, s := range doc.Sections {
		if s.ID != "layout" {
			continue
		}
		tbl, _ := s.Blocks[0].(Table)
		if len(tbl.Rows) != 1 || tbl.Rows[0][4] != wide {
			t.Errorf("the row's advice is the finding's own: %+v", tbl.Rows)
		}
		return
	}
	t.Errorf("no layout section")
}
