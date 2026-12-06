// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"sort"
	"strings"
)

// UIColumns is the column balance of one page's tables at each width
// measured: Tables is the most tables measured at one width.
type UIColumns struct {
	Widths   []int             `json:"widths"`
	Tables   int               `json:"tables"`
	Findings []UIColumnFinding `json:"findings,omitempty"`
	Error    string            `json:"error,omitempty"`
}

// UIColumnFinding is a table's needy column: its values cut with an ellipsis
// (Why "cut") or wrapping to 3 lines or more (Why "wraps") in Count of Rows
// rows; it is Width px wide and its widest value is Widest px on one line.
// The Idle columns beside it free Freed px; given to it, After rows are
// still cut, or its values take After lines instead of Lines. Measured at
// the first of Widths.
type UIColumnFinding struct {
	Widget string         `json:"widget"`
	Column string         `json:"column"`
	Why    string         `json:"why"`
	Rows   int            `json:"rows"`
	Count  int            `json:"count"`
	Width  int            `json:"width"`
	Widest int            `json:"widest"`
	Idle   []UIColumnIdle `json:"idle"`
	Freed  int            `json:"freed"`
	Lines  int            `json:"lines,omitempty"`
	After  int            `json:"after"`
	Widths []int          `json:"widths,omitempty"`
}

// UIColumnIdle is a column using under half its Width: it Needs that many
// px, for its widest value or its header.
type UIColumnIdle struct {
	Column string `json:"column"`
	Width  int    `json:"width"`
	Needs  int    `json:"needs"`
}

// UIColumnsMerge folds the findings at each width into one per table and
// column, measured at the widest width it was seen at, with the widths.
func UIColumnsMerge(widths []int, perWidth map[int][]UIColumnFinding) []UIColumnFinding {
	ws := append([]int(nil), widths...)
	sort.Sort(sort.Reverse(sort.IntSlice(ws)))
	by := map[string]*UIColumnFinding{}
	var order []string
	for _, w := range ws {
		for _, f := range perWidth[w] {
			k := f.Widget + "\x00" + f.Column
			e := by[k]
			if e == nil {
				c := f
				c.Widths = nil
				e = &c
				by[k] = e
				order = append(order, k)
			}
			if len(e.Widths) == 0 || e.Widths[len(e.Widths)-1] != w {
				e.Widths = append(e.Widths, w)
			}
		}
	}
	out := make([]UIColumnFinding, 0, len(order))
	for _, k := range order {
		out = append(out, *by[k])
	}
	return out
}

// uiColumnsKey is a column balance finding's annotation key:
// columns:<page>:<widget>:<column>.
func uiColumnsKey(p UIPage, f UIColumnFinding) string {
	return "columns:" + nonEmpty(p.Name, "home") + ":" + nonEmpty(f.Widget, "?") + ":" + f.Column
}

// uiColumnsBlocks lists, after the layout findings, the tables whose
// columns share their width badly: information, never a failure. ran is
// false when no page was measured.
func uiColumnsBlocks(d UIData, ann *Annotations) (blocks []Block, open, total, tables int, ran bool) {
	t := Table{Columns: []string{"Table", "Column", "What", "Idle beside it", "Rebalanced", "Widths", "Status"}}
	var failed []string
	for _, p := range d.Pages {
		if p.Columns == nil {
			continue
		}
		ran = true
		tables += p.Columns.Tables
		if p.Columns.Error != "" {
			failed = append(failed, uiGroupLabel(p)+": "+p.Columns.Error)
		}
		for _, f := range p.Columns.Findings {
			total++
			key := uiColumnsKey(p, f)
			status, cls := uiStatus(ann, key)
			if !uiAccepted(ann, key) {
				open++
				cls = ""
			}
			var what, after string
			if f.Why == "wraps" {
				what = fmt.Sprintf("wraps to 3 lines or more in %d of %d rows; %d px wide, %d px on one line", f.Count, f.Rows, f.Width, f.Widest)
				after = fmt.Sprintf("%d px freed: %d lines instead of %d", f.Freed, f.After, f.Lines)
			} else {
				what = fmt.Sprintf("cut with an ellipsis in %d of %d rows; %d px wide, its widest value %d px", f.Count, f.Rows, f.Width, f.Widest)
				after = fmt.Sprintf("%d px freed: %d of %d still cut", f.Freed, f.After, f.Rows)
				if f.After == 0 {
					after = fmt.Sprintf("%d px freed: none cut", f.Freed)
				}
			}
			var idle []string
			for i, o := range f.Idle {
				if i == 0 {
					idle = append(idle, fmt.Sprintf("%s needs %d of %d px", o.Column, o.Needs, o.Width))
				} else {
					idle = append(idle, fmt.Sprintf("%s %d of %d px", o.Column, o.Needs, o.Width))
				}
			}
			var fw []string
			for _, w := range f.Widths {
				fw = append(fw, fmt.Sprint(w))
			}
			t.Rows = append(t.Rows, []string{"`" + nonEmpty(f.Widget, "?") + "`", f.Column, what, strings.Join(idle, ", "), after, strings.Join(fw, ", "), status})
			t.Classes = append(t.Classes, []string{"", "", "", "", "", "", cls})
			t.Groups = append(t.Groups, uiGroupLabel(p))
		}
	}
	if !ran {
		return nil, 0, 0, 0, false
	}
	intro := "Column balance: a table's columns share its width. A column whose values are cut with an ellipsis in most rows, or wrap to three lines or more and set the row height, next to columns that use under half their width, is a table to rebalance: nothing overflows, so no other check sees it. Each value's width is measured on one line; the idle columns are cut to their widest value or header, and what that frees is given to the needy column. Information, not a defect: give the idle columns a fixed or auto width (Data Grid 2's column width settings) and the needy one the rest."
	if total == 0 {
		blocks = []Block{Para{Text: intro}, Para{Text: fmt.Sprintf("No table has a column to rebalance (%s measured).", count(tables, "table", "tables"))}}
	} else {
		blocks = []Block{Para{Text: intro}, t}
	}
	if len(failed) > 0 {
		blocks = append(blocks, Callout{Kind: "warn", Text: "The column walk failed on: " + strings.Join(failed, "; ") + "."})
	}
	return blocks, open, total, tables, true
}
