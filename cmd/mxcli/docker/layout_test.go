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
