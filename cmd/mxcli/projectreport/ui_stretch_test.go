// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

// What breaks only with longer text is listed apart from today's layout
// findings, as warnings, under its own key; it is not counted with them, and
// accepting one does not accept the layout finding of the same widget.
func TestRenderUI_StretchedText(t *testing.T) {
	today := UILayoutFinding{Check: UILayoutCut, Widget: "txtTotal", Text: "Total", Detail: "4 px cut off at the side by `card`, with no ellipsis", Widths: []int{390}, Count: 1}
	cut := UILayoutFinding{Check: UILayoutCut, Widget: "txtAddress", Text: "Delivery address", Detail: "18 px cut off at the side by `clip`, with no ellipsis", Widths: []int{1280, 390}, Count: 1}
	spill := UILayoutFinding{Check: UILayoutSpill, Widget: "cardRef", Text: "OrderReference", Detail: "runs 22 px out of `card`", Widths: []int{390}, Count: 2}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{
		{Name: "Shop.Checkout", URL: "/p/checkout", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 3, Passed: 3},
			Layout:    &UILayout{Widths: []int{1280, 390}, Findings: []UILayoutFinding{today}},
			Stretched: &UILayout{Widths: []int{1280, 390}, Findings: []UILayoutFinding{cut, spill}}},
		{Name: "Shop.Menu", URL: "/p/menu", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 3, Passed: 3},
			Layout:    &UILayout{Widths: []int{1280, 390}},
			Stretched: &UILayout{Widths: []int{1280, 390}, Error: "Execution context was destroyed"}},
	}}
	ann := &Annotations{Items: map[string]Note{"stretch:Shop.Checkout:spill:cardRef": {Status: "accepted", Note: "a reference is never longer"}}}
	doc, md := renderUIMarkdown(t, d, ann)
	stats := map[string]Stat{}
	for _, s := range doc.Stats {
		stats[s.Label] = s
	}
	// Today's count is today's: one finding, open.
	if s := stats["layout findings, open"]; s.Value != "1" || !strings.Contains(s.Note, "of 1,") {
		t.Errorf("layout stat: %+v", s)
	}
	if s := stats["would break with longer text, open"]; s.Value != "1" || !strings.Contains(s.Note, "of 2") || s.Status != "warn" {
		t.Errorf("stretch stat: %+v", s)
	}
	for _, want := range []string{
		"Would break with longer text",
		"| cut off | `txtAddress` | “Delivery address”: 18 px cut off at the side by `clip`, with no ellipsis | 1280, 390 |",
		"`stretch:Shop.Checkout:cut:txtAddress`",
		"(2×)", "accepted: a reference is never longer · `stretch:Shop.Checkout:spill:cardRef`",
		"`layout:Shop.Checkout:cut:txtTotal`",
		"Shop.Menu: Execution context was destroyed",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	var sec Section
	for _, s := range doc.Sections {
		if s.ID == "layout" {
			sec = s
		}
	}
	var tables []Table
	for _, b := range sec.Blocks {
		if t, ok := b.(Table); ok {
			tables = append(tables, t)
		}
	}
	if len(tables) != 2 || len(tables[0].Rows) != 1 || len(tables[1].Rows) != 2 {
		t.Fatalf("layout tables: %+v", tables)
	}
	// Open predictions are warnings, never failures.
	for i, c := range tables[1].Classes {
		if st := c[len(c)-1]; st == "bad" {
			t.Errorf("row %d of the stretched table is a failure: %v", i, tables[1].Rows[i])
		}
	}

	// Run and nothing broke: said so. Not run: not mentioned.
	d.Pages[0].Stretched.Findings = nil
	d.Pages[1].Stretched.Error = ""
	doc, md = renderUIMarkdown(t, d, nil)
	if !strings.Contains(md, "Nothing broke with the text 40% longer") {
		t.Errorf("an empty stretch is not reported:\n%s", md)
	}
	d.Pages[0].Stretched, d.Pages[1].Stretched = nil, nil
	doc, md = renderUIMarkdown(t, d, nil)
	for _, s := range doc.Stats {
		if strings.HasPrefix(s.Label, "would break") {
			t.Errorf("a stretch stat without --stretch-text: %+v", s)
		}
	}
	if strings.Contains(md, "longer text") {
		t.Errorf("the stretch is mentioned without --stretch-text")
	}
}
