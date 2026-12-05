// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// reflowFixture is wider than 320 px by a fixed-width banner (1.4.10: the
// page scrolls sideways), while a wide table scrolls in its own box, which
// reflow allows.
const reflowFixture = `<!doctype html><html lang="en"><head><style>
body { margin: 0; font: 16px Arial, sans-serif; }
.wide { width: 600px; height: 20px; background: #eeeeee; }
.scroller { overflow-x: auto; max-width: 100%; }
.scroller table { width: 900px; }
</style></head><body><div class="mx-page"><h1>Orders</h1>
<div class="wide mx-name-bannerWide"></div>
<div class="scroller mx-name-gridOrders"><table><tr><td>a wide table, scrolled in its own box</td></tr></table></div>
</div></body></html>`

// reflowClean is the control: the same table, and no fixed-width banner.
const reflowClean = `<!doctype html><html lang="en"><head><style>
body { margin: 0; font: 16px Arial, sans-serif; }
.scroller { overflow-x: auto; max-width: 100%; }
.scroller table { width: 900px; }
</style></head><body><div class="mx-page"><h1>Orders</h1>
<div class="scroller mx-name-gridOrders"><table><tr><td>a wide table, scrolled in its own box</td></tr></table></div>
</div></body></html>`

// spacingFixture plants text that fits only at the default spacing (1.4.12)
// next to text that keeps fitting: a button whose fixed 20 px height holds
// one line at the default line height but not at 1.5; a label sized to its
// text (2 px to spare), which letter and word spacing push past its clip; a label
// that is cut already, which is a layout finding, not a text-spacing one; a
// box with room to spare; a paragraph inside a scrolling box, which shows
// the rest by scrolling; a label sized to its text that, spaced wider, runs
// under the positioned tag beside it (painted over); and a line of code in coloured spans side by side,
// which wraps as the spacing grows but never paints one span over the next,
// a token nested in a span of its own included.
const spacingFixture = `<!doctype html><html lang="en"><head><style>
body { margin: 0; font: 16px Arial, sans-serif; color: #222222; }
.tight { display: block; height: 20px; line-height: normal; overflow: hidden; padding: 0 8px; border: 1px solid #767676; background: #ffffff; font: inherit; }
.roomy { display: block; height: 48px; overflow: hidden; padding: 0 8px; border: 1px solid #767676; background: #ffffff; font: inherit; }
.fit { display: inline-block; white-space: nowrap; overflow: hidden; }
.cut { display: inline-block; width: 30px; white-space: nowrap; overflow: hidden; }
.scroll { height: 40px; overflow: auto; }
.row { display: flex; }
.loose { white-space: nowrap; flex: none; }
.tag { position: relative; background: #ffe0b2; padding: 0 4px; }
.code { font: 13px / 19.5px monospace; white-space: pre-line; }
.k { color: #c678dd; } .s { color: #2e7d32; }
</style></head><body><div class="mx-page"><h1>Checkout</h1>
<button class="tight mx-name-btnTight">Order now</button>
<button class="roomy mx-name-btnRoomy">Order later</button>
<div><span class="fit mx-name-lblNarrow">Checkout total</span></div>
<div><span class="cut mx-name-lblAlreadyCut">Delivery address</span></div>
<div class="scroll mx-name-boxScroll"><p>A note that runs over several lines when the spacing grows, inside a box that scrolls to show the rest of it.</p></div>
<div class="row"><span class="loose fit mx-name-lblUnder" style="overflow: visible">Pick up at</span><span class="tag mx-name-tagNext">12:30</span></div>
<div class="code mx-name-codeLine"><span class="k mx-name-k1">const</span><span class="mx-name-k2"> menu </span><span class="mx-name-k3">=</span><span class="mx-name-k4"> fetchInventory</span><span class="mx-name-k5">(</span><span class="s mx-name-k6">'production'</span><span class="mx-name-k7">);</span><span class="mx-name-k8"><b> menu </b></span><span class="mx-name-k9">=</span></div>
<script>for (const el of document.querySelectorAll('.fit')) el.style.width = (el.scrollWidth + 2) + 'px';</script>
</div></body></html>`

func probeWcagLayout(t *testing.T, url string, widths []int) (out struct {
	Findings []wcagFinding
	Checked  struct{ Reflow, Spacing int }
	Error    string
}) {
	t.Helper()
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: url}}, Wcag: true, Layout: widths, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	if err := json.Unmarshal(sigs[0].Wcag, &out); err != nil || out.Error != "" {
		t.Fatalf("wcag: %v %s\n%s", err, out.Error, sigs[0].Wcag)
	}
	return out
}

func layoutKeys(fs []wcagFinding, checks ...string) ([]string, map[string]wcagFinding) {
	var keys []string
	by := map[string]wcagFinding{}
	for _, f := range fs {
		for _, c := range checks {
			if f.Check == c {
				k := f.Check + ":" + f.Widget
				keys = append(keys, k)
				by[k] = f
			}
		}
	}
	sort.Strings(keys)
	return keys, by
}

func TestWcagLayout_Reflow(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/reflow": reflowFixture, "/clean": reflowClean})
	got := probeWcagLayout(t, srv.URL+"/reflow", []int{1280})
	keys, by := layoutKeys(got.Findings, "reflow")
	if strings.Join(keys, " ") != "reflow:bannerWide" {
		t.Errorf("reflow findings: %v", keys)
	}
	if f := by["reflow:bannerWide"]; f.Criterion != "1.4.10" || !strings.Contains(f.Detail, "320 px") {
		t.Errorf("the reflow finding: %+v", f)
	}
	if got.Checked.Reflow != 1 {
		t.Errorf("reflow checked = %d, want 1", got.Checked.Reflow)
	}
	clean := probeWcagLayout(t, srv.URL+"/clean", []int{1280})
	if keys, _ := layoutKeys(clean.Findings, "reflow"); len(keys) != 0 || clean.Checked.Reflow != 1 {
		t.Errorf("the control page: %v, checked %d", keys, clean.Checked.Reflow)
	}
}

func TestWcagLayout_TextSpacing(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/spacing": spacingFixture})
	got := probeWcagLayout(t, srv.URL+"/spacing", []int{1280, 390})
	keys, by := layoutKeys(got.Findings, "spacing")
	want := []string{"spacing:btnTight", "spacing:lblNarrow", "spacing:lblUnder"}
	if strings.Join(keys, " ") != strings.Join(want, " ") {
		t.Errorf("text-spacing findings:\n got %v\nwant %v", keys, want)
	}
	if f := by["spacing:btnTight"]; f.Criterion != "1.4.12" || !strings.Contains(f.Detail, "1280") || !strings.Contains(f.Detail, "390") {
		t.Errorf("the tight button, at both widths: %+v", f)
	}
	if d := by["spacing:lblUnder"].Detail; !strings.Contains(d, "painted over by 'tagNext'") {
		t.Errorf("the label under the tag: %q", d)
	}
	// Spacing is checked at both widths.
	if got.Checked.Spacing != 2 {
		t.Errorf("spacing checked at %d widths, want 2", got.Checked.Spacing)
	}
	// Nor does the layout walk itself, at the default spacing, read one
	// inline span of the code line as painted over by the next: the browser's
	// hit test at a run's last pixel can land on its neighbour.
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/spacing"}}, Layout: []int{1280}, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	for _, l := range sigs[0].Layout {
		for _, c := range l.Covered {
			if strings.HasPrefix(c.Widget, "k") {
				t.Errorf("at %d px, %s read as painted over by %s", l.Width, c.Widget, c.Under)
			}
		}
	}
}

// The checks narrow the window to 320 px and step through the widths; the
// walks after them see the page at the window's own width again. A text shown
// only above 600 px is measured by the dark-mode contrast walk, which runs
// last, as it is by the light one.
func TestWcagLayout_PutsTheWindowBack(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/desk": `<!doctype html><html lang="en"><head><style>
body { margin: 0; font: 16px Arial, sans-serif; color: #222222; background: #ffffff; }
@media (max-width: 600px) { .desk { display: none; } }
</style></head><body><div class="mx-page"><h1>Orders</h1><p class="desk mx-name-txtDesk">Shown on a desktop only</p></div></body></html>`})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/desk"}}, Contrast: true, Dark: true, Wcag: true, Layout: []int{1280, 390}, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	light, dark := sigs[0].Contrast, sigs[0].ContrastDark
	if light == nil || dark == nil || light.Checked != 2 || dark.Checked != light.Checked {
		t.Errorf("text measured: light %+v, dark %+v", light, dark)
	}
}
