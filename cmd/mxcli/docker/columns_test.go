// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"strings"
	"testing"
)

// columnsFixture has a table whose description wraps to four lines in every
// row next to two columns that use a fraction of their width; a grid shaped
// as Data Grid 2 renders (role=grid, display: grid, rows display: contents,
// the column name in the header's title beside a filter input and a sort
// label, an empty settings column) whose title is cut with an ellipsis; and
// three controls: a table whose columns are all full, one whose other column
// uses over half its width (132 of 192 px), and one whose idle width is under
// 24 px.
// Monospace at 10 px is 6 px a letter.
const columnsFixture = `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
body { margin: 0; font: 10px/14px "DejaVu Sans Mono", monospace; }
table { table-layout: fixed; border-collapse: collapse; margin-bottom: 20px; }
td, th { padding: 4px; text-align: left; vertical-align: top; }
.grid { display: grid; grid-template-columns: 1fr 1fr 1fr 40px; width: 600px; margin-bottom: 20px; }
.tr { display: contents; }
.td, .th { padding: 4px; overflow: hidden; }
.td span { display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.filter input { width: 180px; }
</style></head><body><div class="mx-page">
<table class="mx-name-tblWraps" style="width: 600px"><colgroup><col style="width: 200px"><col style="width: 200px"><col style="width: 200px"></colgroup>
<tr><th>Code</th><th>Description</th><th>City</th></tr>
<tr><td>A1</td><td>Replace the cracked pane in the north stairwell window before the yearly inspection</td><td>Delft</td></tr>
<tr><td>A2</td><td>Schedule the maintenance of both lifts and the emergency lighting in block C this week</td><td>Gouda</td></tr>
<tr><td>A3</td><td>Repaint the bicycle shed doors and fix the hinge that sticks in wet autumn weather</td><td>Ede</td></tr>
</table>
<div class="grid mx-name-gridCut" role="grid">
<div class="tr" role="row"><div class="th" role="columnheader" title="Code"><span>Code</span><div class="filter"><input></div></div><div class="th" role="columnheader" title="Title"><span>Title</span><span class="sort"> sorted</span><div class="filter"><input></div></div><div class="th" role="columnheader" title="Status"><span>Status</span></div><div class="th" role="columnheader"></div></div>
<div class="tr" role="row"><div class="td" role="gridcell"><span>A1</span></div><div class="td" role="gridcell"><span>Replace the cracked pane in the north stairwell window</span></div><div class="td" role="gridcell"><span>Open</span></div><div class="td" role="gridcell"></div></div>
<div class="tr" role="row"><div class="td" role="gridcell"><span>A2</span></div><div class="td" role="gridcell"><span>Schedule the maintenance of both lifts in block C</span></div><div class="td" role="gridcell"><span>Done</span></div><div class="td" role="gridcell"></div></div>
<div class="tr" role="row"><div class="td" role="gridcell"><span>A3</span></div><div class="td" role="gridcell"><span>Repaint the bicycle shed doors and fix the hinge</span></div><div class="td" role="gridcell"><span>Open</span></div><div class="td" role="gridcell"></div></div>
</div>
<table class="mx-name-tblFull" style="width: 400px"><colgroup><col style="width: 200px"><col style="width: 200px"></colgroup>
<tr><th>Left</th><th>Right</th></tr>
<tr><td>Replace the cracked pane in the north stairwell window before the yearly inspection</td><td>Schedule the maintenance of both lifts and the emergency lighting in block C</td></tr>
<tr><td>Repaint the bicycle shed doors and fix the hinge that sticks in wet autumn weather</td><td>Check the smoke detectors on every floor and replace the batteries where needed</td></tr>
</table>
<table class="mx-name-tblHalf" style="width: 400px"><colgroup><col style="width: 200px"><col style="width: 200px"></colgroup>
<tr><th>Owner</th><th>Description</th></tr>
<tr><td>Facilities, building C</td><td>Replace the cracked pane in the north stairwell window before the yearly inspection</td></tr>
<tr><td>Facilities, building A</td><td>Schedule the maintenance of both lifts and the emergency lighting in block C this week</td></tr>
</table>
<table class="mx-name-tblTight" style="width: 260px"><colgroup><col style="width: 40px"><col style="width: 220px"></colgroup>
<tr><th>No</th><th>Description</th></tr>
<tr><td>1</td><td>Replace the cracked pane in the north stairwell window before the yearly inspection</td></tr>
<tr><td>2</td><td>Schedule the maintenance of both lifts and the emergency lighting in block C this week</td></tr>
</table>
</div></body></html>`

func TestColumnWalk_FindsTheColumnToRebalance(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/columns": columnsFixture})
	probe := func(columns bool) PageSignals {
		sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/columns"}}, Layout: []int{1280, 1024},
			Columns: columns, PageShot: true, ColorScheme: "light", WaitMs: 2000})
		if err != nil {
			t.Skipf("the probe could not run here: %v", err)
		}
		return sigs[0]
	}
	s := probe(true)
	if len(s.Columns) != 2 || s.Columns[0].Error != "" || s.Columns[1].Error != "" {
		t.Fatalf("columns: %+v", s.Columns)
	}
	// The clones it measured with are gone before the next width: there the
	// same tables have the same columns.
	if n := s.Columns[1]; n.Width != 1024 || n.Tables != 5 || n.Columns != 12 || len(n.Findings) != 2 {
		t.Errorf("at 1024: %d tables, %d columns, %d findings", n.Tables, n.Columns, len(n.Findings))
	}
	c := s.Columns[0]
	// Five tables; the settings column has nothing in it.
	if c.Width != 1280 || c.Tables != 5 || c.Columns != 12 {
		t.Errorf("measured %d tables, %d columns at %d", c.Tables, c.Columns, c.Width)
	}
	by := map[string]ColumnFinding{}
	for _, f := range c.Findings {
		by[f.Widget] = f
	}
	if len(c.Findings) != 2 {
		t.Errorf("findings on %d tables, want tblWraps and gridCut: %+v", len(c.Findings), c.Findings)
	}
	idle := func(f ColumnFinding) string {
		var xs []string
		for _, i := range f.Idle {
			xs = append(xs, i.Column)
		}
		return strings.Join(xs, " ")
	}
	// The description wraps to 3 lines in each row; Code and City use a
	// fraction of 192 px. Their width given to it, it takes 1 line a row.
	w := by["tblWraps"]
	if w.Column != "Description" || w.Why != "wraps" || w.Wrapped != 3 || w.Rows != 3 || idle(w) != "Code City" {
		t.Errorf("tblWraps: %+v", w)
	}
	if w.Lines != 9 || w.LinesAfter != 3 || w.Freed < 250 {
		t.Errorf("tblWraps: %d lines, %d after, %d px freed", w.Lines, w.LinesAfter, w.Freed)
	}
	// The title is cut in all three rows. Code is named by its header's
	// title, and needs room for its header, not only "A1".
	g := by["gridCut"]
	if g.Column != "Title" || g.Why != "cut" || g.Cut != 3 || g.CutAfter != 0 || idle(g) != "Code Status" {
		t.Errorf("gridCut: %+v", g)
	}
	for _, i := range g.Idle {
		if i.Column == "Code" && i.Widest < 24 {
			t.Errorf("Code needs %d px, less than its header", i.Widest)
		}
	}
	// The clones and their style are gone: the page looks as it did.
	if plain := probe(false); s.PageShot == nil || plain.PageShot == nil || s.PageShot.PNG != plain.PageShot.PNG {
		t.Errorf("the page is not as it was after the column walk")
	}
}
