// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

// The same table at two widths is one finding, seen at both, measured at the
// first; a column cut and a column that wraps each say what rebalancing buys.
func TestUIColumnsMerge_OneFindingPerTableAndColumn(t *testing.T) {
	desk := UIColumnFinding{Widget: "gridRows", Column: "Title", Why: "cut", Rows: 5, Count: 4, Width: 263, Widest: 525, Freed: 628, After: 0,
		Idle: []UIColumnIdle{{Column: "Code", Width: 263, Needs: 53}}}
	tab := desk
	tab.Width, tab.Freed, tab.After = 135, 244, 4
	got := UIColumnsMerge([]int{1280, 768}, map[int][]UIColumnFinding{768: {tab}, 1280: {desk}})
	if len(got) != 1 || got[0].Width != 263 || len(got[0].Widths) != 2 || got[0].Widths[0] != 1280 || got[0].Widths[1] != 768 {
		t.Errorf("merged: %+v", got)
	}
}

func TestRenderUI_ColumnBalance(t *testing.T) {
	cut := UIColumnFinding{Widget: "gridRows", Column: "Title", Why: "cut", Rows: 5, Count: 4, Width: 263, Widest: 525, Freed: 628, After: 0,
		Idle: []UIColumnIdle{{Column: "Code", Width: 263, Needs: 53}, {Column: "City", Width: 263, Needs: 47}}, Widths: []int{1280, 768}}
	wraps := UIColumnFinding{Widget: "tblTasks", Column: "Description", Why: "wraps", Rows: 3, Count: 3, Width: 192, Widest: 518, Freed: 330, Lines: 9, After: 3,
		Idle: []UIColumnIdle{{Column: "Code", Width: 192, Needs: 24}}, Widths: []int{1280}}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{
		{Name: "Shop.Orders", URL: "/p/orders", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 3, Passed: 3},
			Layout:  &UILayout{Widths: []int{1280, 768}},
			Columns: &UIColumns{Widths: []int{1280, 768}, Tables: 2, Findings: []UIColumnFinding{cut, wraps}}},
		{Name: "Shop.Menu", URL: "/p/menu", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 3, Passed: 3},
			Layout:  &UILayout{Widths: []int{1280, 768}},
			Columns: &UIColumns{Widths: []int{1280, 768}, Error: "Execution context was destroyed"}},
	}}
	ann := &Annotations{Items: map[string]Note{"columns:Shop.Orders:tblTasks:Description": {Status: "accepted", Note: "descriptions are read in the detail page"}}}
	doc, md := renderUIMarkdown(t, d, ann)
	for _, want := range []string{
		"Column balance",
		"| `gridRows` | Title | cut with an ellipsis in 4 of 5 rows; 263 px wide, its widest value 525 px | Code needs 53 of 263 px, City 47 of 263 px | 628 px freed: none cut | 1280, 768 |",
		"| `tblTasks` | Description | wraps to 3 lines or more in 3 of 3 rows; 192 px wide, 518 px on one line | Code needs 24 of 192 px | 330 px freed: 3 lines instead of 9 | 1280 |",
		"open · `columns:Shop.Orders:gridRows:Title`",
		"accepted: descriptions are read in the detail page · `columns:Shop.Orders:tblTasks:Description`",
		"Shop.Menu: Execution context was destroyed",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	stats := map[string]Stat{}
	for _, s := range doc.Stats {
		stats[s.Label] = s
	}
	// Information: open, never a failure or a warning.
	if s := stats["columns to rebalance, open"]; s.Value != "1" || !strings.Contains(s.Note, "of 2") || !strings.Contains(s.Note, "2 tables") || s.Status != "" {
		t.Errorf("stat: %+v", s)
	}
	var tbl *Table
	for _, s := range doc.Sections {
		if s.ID != "layout" {
			continue
		}
		for _, b := range s.Blocks {
			if t, ok := b.(Table); ok && t.Columns[0] == "Table" {
				tbl = &t
			}
		}
	}
	if tbl == nil {
		t.Fatalf("no column balance table")
	}
	for i, c := range tbl.Classes {
		if st := c[len(c)-1]; st == "bad" || st == "warn" {
			t.Errorf("row %d is %s: %v", i, st, tbl.Rows[i])
		}
	}

	// Measured, nothing to rebalance: said so. Not measured: not mentioned.
	d.Pages[0].Columns.Findings, d.Pages[1].Columns.Error = nil, ""
	_, md = renderUIMarkdown(t, d, nil)
	if !strings.Contains(md, "No table has a column to rebalance") {
		t.Errorf("an empty column walk is not reported:\n%s", md)
	}
	d.Pages[0].Columns, d.Pages[1].Columns = nil, nil
	doc, md = renderUIMarkdown(t, d, nil)
	if strings.Contains(md, "Column balance: a table's columns") {
		t.Errorf("column balance without the walk")
	}
	for _, s := range doc.Stats {
		if strings.HasPrefix(s.Label, "columns to") {
			t.Errorf("a stat without the walk: %+v", s)
		}
	}
}
