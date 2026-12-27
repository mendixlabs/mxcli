// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"sort"
	"strings"
	"testing"
)

// layoutFixture plants each layout defect next to its control: the same markup
// that is fine, so a rule that fires on everything fails as surely as one that
// fires on nothing. The body has a background and the window's height, as in
// Atlas, so text further down runs past it without spilling out of anything.
// The page scrolls (Atlas's region-content does), and a bar
// fixed to the bottom covers one button only until the page scrolls and the
// last one for good.
const layoutFixture = `<!doctype html><html><head><style>
html, body { height: 100%; }
body { margin: 0; font: 14px sans-serif; background: #fafafa; }
.card { border: 1px solid #888; width: 120px; padding: 4px; }
.row { display: flex; gap: 0; }
.row .card { flex: none; }
.ground { background: #eee; }
.clipped { width: 100px; overflow: hidden; white-space: nowrap; }
.ellipsis { width: 100px; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.scroller { width: 100px; overflow-x: auto; white-space: nowrap; }
.rail { width: 48px; overflow: hidden; white-space: nowrap; }
.rail span { margin-left: 60px; }
.icon { display: inline-block; width: 24px; height: 24px; overflow: hidden; font-size: 24px; line-height: 24px; font-family: monospace; }
.bar { position: fixed; left: 0; right: 0; bottom: 0; height: 60px; background: #333; }
.wide { width: 600px; height: 10px; }
button { height: 32px; }
.mx-page > div { margin-bottom: 12px; }
.tiny { width: 16px; height: 16px; padding: 0; }
@media (min-width: 700px) { .wide { width: 100px; } }
</style></head><body><div class="mx-page">
<div class="clipped mx-name-ctnCut">Planted: a long sentence cut by its box without an ellipsis</div>
<div style="height: 60px; overflow-y: auto"><div style="height: 300px"></div><div class="clipped mx-name-ctnCutBelow">Planted: cut, below the fold of a scrolling region</div></div>
<div style="width: 140px; overflow: hidden"><div class="mx-name-code" style="overflow-x: auto; white-space: pre; margin: 0 10px; background: #eee">toppings: ['Cup-and-char pepperoni', 'Dried oregano']</div></div>
<div style="overflow: hidden; width: 350px"><div style="overflow-x: auto; display: flex; width: 300px; white-space: nowrap"><div class="mx-name-slide1" style="flex: none; width: 300px">Slide one, in view</div><div class="mx-name-slide2" style="flex: none; width: 300px">Slide two, scrolled out of view</div><div class="card mx-name-slide3" style="flex: none">Slide three, a card</div></div></div>
<span class="mx-name-icnNarrow" style="display: inline-block; width: 18px; overflow: hidden; font-family: 'Material Symbols Outlined'; font-size: 24px">add_box</span>
<div style="width: 150px; overflow: hidden"><div style="width: 300px; height: 40px; overflow-y: auto; white-space: nowrap"><div style="height: 200px"></div><div class="mx-name-rowWide">Planted: a row below the fold, wider than the card</div></div></div>
<div class="ellipsis mx-name-ctnEllipsis">Control: a long sentence that ends in an ellipsis</div>
<div class="scroller mx-name-ctnScroll">Control: a long sentence in a box that scrolls sideways</div>
<div class="rail mx-name-sidebar"><span>Control: clipped entirely</span></div>
<span class="icon mx-name-icnHome">W</span>
<div class="card mx-name-cardSpill">Planted: Customer_Order_Line_Item_Reference</div>
<div class="card mx-name-cardFits">Control: short</div>
<div class="row"><div class="card mx-name-cardUnder">Planted: WerkplekBeschikbaarheid_WerkbakTaak</div><div class="card ground mx-name-cardNext">neighbour</div></div>
<div class="mx-name-txtPage">Control: text on the page itself</div>
<div class="wide mx-name-ctnWide"></div>
<div style="position: relative; height: 40px">
  <button class="mx-name-btnBelow" style="position: absolute; left: 0; top: 0; width: 100px">Below</button>
  <button class="mx-name-btnAbove" style="position: absolute; left: 50px; top: 4px; width: 100px">Above</button>
</div>
<div><button class="mx-name-btnLeft">Left</button><button class="mx-name-btnRight">Right</button></div>
<div><div role="button" class="mx-name-rowA" style="height: 32px; width: 200px">Menu row A</div><div role="button" class="mx-name-rowB" style="height: 32px; width: 200px; background: #ddd">Menu row B, selected</div></div>
<div style="display: grid; grid-template-columns: 80px 80px; width: 160px"><div class="mx-name-col1"><div class="mx-name-alert" style="width: 150px; border: 1px solid #c00">Planted: an alert wider than its column</div></div><div class="mx-name-col2" style="background: #fff; position: relative">next</div></div>
<div style="display: grid; grid-template-columns: 80px 80px; width: 160px"><div class="mx-name-col3"><div class="mx-name-alertFits" style="border: 1px solid #c00">Control: an alert that wraps in its column</div></div><div class="mx-name-col4" style="background: #fff; position: relative">next</div></div>
<div style="position: relative"><div class="mx-name-txtOverlaid">Control: under a transparent overlay</div><div class="mx-name-overlay" style="position: absolute; inset: 0"></div></div>
<div class="pagination-bar"><button class="mx-name-pgFirst" style="width: 32px">|&lt;</button><button class="mx-name-pgPrev" style="width: 32px">&lt;</button></div>
<div class="btn-group"><button class="mx-name-btnSegA">A</button><button class="mx-name-btnSegB">B</button></div>
<div><button class="mx-name-btnSpaced">Spaced</button> &nbsp; &nbsp; <button class="mx-name-btnSpaced2">Spaced</button></div>
<div><button class="tiny mx-name-btnTiny">x</button><button class="mx-name-btnTinyNext" style="margin-left: 2px">next</button></div>
<div style="margin-top: 20px"><button class="tiny mx-name-btnTinyAlone">x</button></div>
<p>Read notes <a href="#n1" class="mx-name-lnkNote1">1</a>,<a href="#n2" class="mx-name-lnkNote2">2</a> first.</p>
<div><input type="checkbox" class="mx-name-chkNative1"><input type="checkbox" class="mx-name-chkNative2"></div>
<button class="mx-name-btnFreed" style="margin-top: 560px">Freed by scrolling</button>
<div style="height: 1200px"></div>
<div class="mx-name-txtBelowBody">Control: below the body's 100% height, which is the page, not a box</div>
<button class="mx-name-btnLast">Last, under the bar for good</button>
<button class="tiny mx-name-btnTinyUnderBar" style="position: absolute; top: 690px; right: 40px">x</button>
<div class="bar mx-name-bottomBar"><button class="mx-name-btnBar" style="width: 100%; height: 60px">Bar</button></div>
</div></body></html>`

func TestLayoutWalk_FindsEachPlantedDefectAndNotItsControl(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/layout": layoutFixture})
	sigs, err := ProbePages(ProbeOptions{
		Pages:  []PageTarget{{URL: srv.URL + "/layout"}},
		Layout: []int{1280, 390}, ColorScheme: "light", WaitMs: 2000,
	})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	ls := sigs[0].Layout
	if len(ls) != 2 {
		t.Fatalf("layout at %d widths, want 2: %+v", len(ls), ls)
	}
	for _, l := range ls {
		if l.Error != "" {
			t.Fatalf("layout walk at %d failed: %s", l.Width, l.Error)
		}
	}
	desk, phone := ls[0], ls[1]
	if desk.Width != 1280 || phone.Width != 390 {
		t.Errorf("widths = %d, %d", desk.Width, phone.Width)
	}

	texts := func(xs []LayoutText) string {
		var ws []string
		for _, x := range xs {
			ws = append(ws, x.Widget)
		}
		sort.Strings(ws)
		return strings.Join(ws, " ")
	}
	pairs := func(xs []LayoutPair) string {
		var ws []string
		for _, x := range xs {
			ws = append(ws, x.A+"+"+x.B)
		}
		sort.Strings(ws)
		return strings.Join(ws, " ")
	}

	// Cut: only the box that clips without an ellipsis. Not the ellipsis, not
	// the box that scrolls, not text clipped away entirely, not an icon whose
	// line box is taller than the 24 px span (its em box fits).
	// Nor text in a box that scrolls sideways inside a card that clips (a code
	// block): it is reached by scrolling the box, whatever the card does. Nor
	// a slide scrolled out of a carousel, nor an icon glyph wider than its
	// span (a glyph is not text that reads cut).
	// Below the fold of a scrolling region is still on the page (Atlas's
	// content region scrolls): only a box that clips hides text.
	// A row below the fold of a scrolling table that is wider than the card
	// clipping it: scrolled to, it is cut on the right by the card.
	if got := texts(desk.Cut); got != "ctnCut ctnCutBelow rowWide" {
		t.Errorf("cut = %q, want ctnCut ctnCutBelow rowWide\n%+v", got, desk.Cut)
	}
	// Spill: the unbreakable names out of their bordered cards; the second is
	// painted over by the card after it. Text on the page itself is in no box,
	// a card scrolled out of a carousel holds its text where it is, and text
	// past the edge of a code block that scrolls is reached by scrolling it.
	if got := texts(desk.Spill); got != "cardSpill" {
		t.Errorf("spill = %q, want cardSpill\n%+v", got, desk.Spill)
	}
	// Painted over: the spill the next card covers, and an alert inside its
	// own box that is wider than its grid column, under the next column (the
	// data grid's "Unable to get filter store" at 768 px). Neither is cut by
	// a box that clips, so only sampling what is painted finds them. (The
	// column is positioned, so it paints above the alert's text, as on Spike;
	// in-flow text paints above an in-flow neighbour's background.) Not the
	// text of a button under another button: that pair is an overlap. Nor
	// the alert that wraps in its column, nor text under a positioned overlay
	// that paints nothing.
	if got := texts(desk.Covered); got != "alert cardUnder" {
		t.Errorf("covered = %q, want alert cardUnder\n%+v", got, desk.Covered)
	}
	for _, c := range desk.Covered {
		if c.Widget == "cardUnder" && (c.Under != "cardNext" || c.Box != "cardUnder" || c.Px < 10) {
			t.Errorf("the spill under the next card names both: %+v", c)
		}
		if c.Widget == "alert" && (c.Under != "col2" || c.Px != 0) {
			t.Errorf("the alert is painted over by the next column, not spilling: %+v", c)
		}
	}
	// Overlap: the two stacked buttons, and the last button under the bottom
	// bar for good; not the button the bar covers only until the page scrolls.
	if got := pairs(desk.Overlap); got != "btnBelow+btnAbove btnLast+btnBar" {
		t.Errorf("overlap = %q\n%+v", got, desk.Overlap)
	}
	// Touching: buttons with no gap; not a .btn-group or a pager, which join
	// them on purpose, not buttons with space between, and not clickable rows that
	// draw no box of their own (a menu, a tab bar: Mendix gives a clickable
	// container role=button), even when the selected one is filled.
	if got := pairs(desk.Touching); got != "btnLeft+btnRight btnTiny+btnTinyNext" {
		t.Errorf("touching = %q\n%+v", got, desk.Touching)
	}
	// Small: the 16 px button beside another; not the same button with room
	// around it (WCAG 2.5.8 spacing), crowded links in a sentence, or crowded
	// native checkboxes the browser draws, nor a small target the fixed bar
	// passes over at scroll 0 (the bottom 60 px of the 720 px window).
	var small []string
	for _, s := range desk.Small {
		small = append(small, s.Widget)
	}
	if got := strings.Join(small, " "); got != "btnTiny" {
		t.Errorf("small = %q, want btnTiny\n%+v", got, desk.Small)
	}
	// Horizontal scroll at the phone width only: the 600 px box narrows to
	// 100 px from 700 px up.
	if desk.HScroll != nil {
		t.Errorf("no horizontal scroll at 1280: %+v", desk.HScroll)
	}
	if phone.HScroll == nil || phone.HScroll.Widest == nil || phone.HScroll.Widest.Widget != "ctnWide" {
		t.Errorf("horizontal scroll at 390, widest ctnWide: %+v", phone.HScroll)
	}
	if desk.Counts["cut"] != len(desk.Cut) || desk.Texts == 0 || desk.Controls == 0 {
		t.Errorf("counts %+v, texts %d, controls %d", desk.Counts, desk.Texts, desk.Controls)
	}
}

// siblingsFixture plants the two alignment defects of ako/mxcli#2901 next to
// their controls: KPI tiles of unequal height in one row (each card alone in
// its layout-grid column, as Atlas renders them), and a Data Grid 2 filter
// whose operator button is 38 px beside a 32 px text field.
const siblingsFixture = `<!doctype html><html><head><style>
body { margin: 0; font: 14px sans-serif; }
.row { display: flex; gap: 8px; margin-bottom: 16px; }
.col { flex: 1 1 0; }
.card { border: 1px solid #888; box-sizing: border-box; }
.tile { border: 1px solid #888; box-sizing: border-box; flex: none; height: 80px; }
.chip { border: 1px solid #888; border-radius: 8px; padding: 0 4px; }
.flex { display: flex; margin-bottom: 16px; }
.input-group { display: flex; margin-bottom: 16px; }
input, button { box-sizing: border-box; margin: 0; }
</style></head><body><div class="mx-page">
<div class="row mx-name-kpiRow">
  <div class="col"><div class="card"><div>Orders</div><div style="height: 70px">12</div></div></div>
  <div class="col"><div class="card"><div>Revenue</div><div style="height: 90px">1,200</div></div></div>
  <div class="col"><div class="card"><div>Pizzas</div><div style="height: 111px">340</div></div></div>
  <div class="col"><div class="card"><div>Late</div><div style="height: 131px">3</div></div></div>
</div>
<div class="row mx-name-kpiEqual">
  <div class="col"><div class="card"><div>Same</div><div style="height: 70px">1</div></div></div>
  <div class="col"><div class="card"><div>Same</div><div style="height: 71px">2</div></div></div>
  <div class="col"><div class="card"><div>Same</div><div style="height: 72px">3</div></div></div>
</div>
<div class="mx-name-kpiStacked">
  <div class="card"><div>Stacked</div><div style="height: 40px">1</div></div>
  <div class="card"><div>Stacked</div><div style="height: 90px">2</div></div>
</div>
<div class="row mx-name-tilesWide">
  <div class="tile" style="width: 150px"><div>Tile</div><div>1</div></div>
  <div class="tile" style="width: 200px"><div>Tile</div><div>2</div></div>
</div>
<div class="row mx-name-kpiPhone">
  <div class="card" style="flex: none; width: 107px; height: 201px"><div>Open</div><div>4</div></div>
  <div class="card" style="flex: none; width: 109px; height: 201px"><div>Late</div><div>1</div></div>
  <div class="card" style="flex: none; width: 110px; height: 201px"><div>Done</div><div>12</div></div>
  <div class="card" style="flex: none; width: 112px; height: 201px"><div>Blocked</div><div>0</div></div>
</div>
<div class="row mx-name-chips"><span class="chip">a</span><span class="chip">a much longer chip</span></div>
<div class="row mx-name-spans"><div class="card" style="width: 300px; height: 40px"><div>8</div><div>wide</div></div><div class="card side" style="width: 100px; height: 90px"><div>4</div><div>narrow</div></div></div>
<table class="mx-name-tbl"><tr><td style="border: 1px solid #888">short</td><td style="border: 1px solid #888">a much longer cell</td></tr></table>
<div class="mx-name-dgOrders"><div class="flex filter-container">
  <div class="filter-selector"><div class="filter-selector-content"><button class="btn filter-selector-button" style="height: 38px; width: 38px">=</button><ul style="display: none"><li role="menuitem">Contains</li></ul></div></div>
  <input type="text" class="form-control filter-input" style="height: 32px">
</div></div>
<div class="input-group mx-name-dpDate"><input type="text" class="form-control" style="height: 32px"><button class="btn" style="height: 32px; margin-top: 4px">cal</button></div>
<div class="input-group mx-name-dpGood"><input type="text" class="form-control" style="height: 32px"><button class="btn" style="height: 32px">cal</button></div>
<div class="flex mx-name-labelled"><label style="height: 20px">Name</label><input type="text" style="height: 32px"></div>
<div class="flex mx-name-agree" style="align-items: center"><input type="text" style="height: 32px"><input type="checkbox"></div>
<div class="flex mx-name-header" style="gap: 12px"><div class="grep" style="border: 1px solid #888; height: 34px; display: flex; align-items: center"><input type="text" style="height: 20px; border: 0"></div><button style="height: 44px; width: 44px; background: none; border: 0">cart</button></div>
<div class="input-group mx-name-framed"><div class="frame" style="border: 1px solid #888; height: 32px; box-sizing: border-box"><input type="text" style="height: 20px; border: 0"></div><button class="btn" style="height: 32px">go</button></div>
<div class="flex mx-name-toolbar"><button style="height: 38px">Save</button><button style="height: 32px">Cancel</button></div>
</div></body></html>`

func TestLayoutWalk_UnequalSiblingsAndMismatchedGroups(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/siblings": siblingsFixture})
	sigs, err := ProbePages(ProbeOptions{
		Pages:  []PageTarget{{URL: srv.URL + "/siblings"}},
		Layout: []int{1280}, ColorScheme: "light", WaitMs: 2000,
	})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	if len(sigs[0].Layout) != 1 || sigs[0].Layout[0].Error != "" {
		t.Fatalf("layout: %+v", sigs[0].Layout)
	}
	l := sigs[0].Layout[0]

	// Unequal siblings: the KPI cards, each alone in its column, 90 to 151
	// px tall (the column stretches; the card in it does not), and the two
	// tiles of one height but 150 and 200 px wide. Not cards within 2 px of
	// each other, cards stacked in a column (not one row), chips or cells
	// whose width is their text's, nor an 8 and a 4 column of different
	// classes: a deliberate split. Nor four cards of one height 107 to 112 px
	// wide (ako/mxcli#3302: a 1fr grid at 390 px, its text wrapping): a width
	// difference under a tenth of the widest is no finding. The toolbar's 38 and 32 px buttons are
	// unequal siblings (not a mismatched group: it has no field), compared
	// by height only, as a button is as wide as its caption.
	var un []string
	for _, u := range l.Unequal {
		un = append(un, u.Widget)
	}
	sort.Strings(un)
	if got := strings.Join(un, " "); got != "kpiRow tilesWide toolbar" {
		t.Errorf("unequal = %q, want kpiRow tilesWide toolbar\n%+v", got, l.Unequal)
	}
	for _, u := range l.Unequal {
		if u.Widget == "kpiRow" && (u.N != 4 || u.MaxH-u.MinH < 55 || u.MaxW-u.MinW > 2) {
			t.Errorf("the KPI row: four cards, heights about 90–151, one width: %+v", u)
		}
		if u.Widget == "tilesWide" && (u.N != 2 || u.MaxW-u.MinW != 50 || u.MaxH != u.MinH) {
			t.Errorf("the tiles: two, 50 px apart in width, one height: %+v", u)
		}
		if u.Widget == "toolbar" && (u.MaxH-u.MinH != 6 || u.MaxW != 0) {
			t.Errorf("the toolbar's buttons: 6 px apart in height, widths not compared: %+v", u)
		}
	}

	// Mismatched control group: the filter's 38 px operator button beside its
	// 32 px text field, though the button sits two levels down in its part;
	// and a date picker's button pushed 4 px down. Not a group whose parts
	// line up, a label beside its field, a checkbox beside a field, nor a
	// toolbar of buttons with no field in it. Nor a search field 12 px from a
	// 44 px icon button (GitPizza's header): parts of a group are joined into
	// one control, and these are a toolbar. Nor a borderless 20 px input in
	// the 32 px frame its wrapper draws, beside a 32 px button: the frame is
	// what the eye lines up.
	var mm []string
	for _, m := range l.Mismatched {
		mm = append(mm, m.Widget)
	}
	sort.Strings(mm)
	if got := strings.Join(mm, " "); !strings.HasPrefix(got, "dgOrders") || !strings.Contains(got, " dpDate") || len(l.Mismatched) != 2 {
		t.Errorf("mismatched = %q, want dgOrders… dpDate…\n%+v", got, l.Mismatched)
	}
	for _, m := range l.Mismatched {
		if strings.HasPrefix(m.Widget, "dgOrders") && (len(m.Heights) != 2 || m.Heights[0] != 38 || m.Heights[1] != 32) {
			t.Errorf("the filter's parts are 38 and 32 px tall: %+v", m)
		}
		if strings.HasPrefix(m.Widget, "dpDate") && (m.Edge != 4 || m.Heights[0] != m.Heights[1]) {
			t.Errorf("the date picker's button is 4 px off, same height: %+v", m)
		}
	}
	if l.Counts["unequal"] != len(l.Unequal) || l.Counts["mismatched"] != len(l.Mismatched) {
		t.Errorf("counts %+v", l.Counts)
	}
}
