// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"sort"
	"strings"
	"testing"
)

// stretchFixture has text that fits today and breaks once it is 40% longer,
// each next to a control: the same text with room to grow, an ellipsis, and
// text already cut, which is not news. An icon font's ligature is a glyph,
// not text: it is not stretched. Monospace at 10 px is 6 px a letter:
// "Delivery address" is 96 px and 138 px stretched ("DeliveryDeli
// addressadd").
const stretchFixture = `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
body { margin: 0; font: 10px/14px "DejaVu Sans Mono", monospace; background: #fff; }
.clip { width: 120px; overflow: hidden; white-space: nowrap; }
.roomy { width: 200px; overflow: hidden; white-space: nowrap; }
.ell { width: 120px; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.short { width: 60px; overflow: hidden; white-space: nowrap; }
.card { width: 100px; border: 1px solid #888; margin-bottom: 8px; }
.wide { width: 200px; border: 1px solid #888; margin-bottom: 8px; }
.mx-page > div { margin-bottom: 8px; }
</style></head><body><div class="mx-page">
<div class="clip mx-name-txtCut">Delivery address</div>
<div class="roomy mx-name-txtRoomy">Delivery address</div>
<div class="ell mx-name-txtEllipsis">Delivery address</div>
<div class="short mx-name-txtAlready">Delivery address</div>
<div class="card mx-name-cardSpill">OrderReference</div>
<div class="wide mx-name-cardRoomy">OrderReference</div>
<span class="mx-name-icnAdd" style="font-family: 'Material Symbols Outlined'">add_box</span>
</div></body></html>`

func TestStretchText_FindsWhatBreaksOnlyWhenLonger(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/stretch": stretchFixture})
	probe := func(stretch bool) PageSignals {
		sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/stretch"}}, Layout: []int{1280, 390},
			StretchText: stretch, PageShot: true, ColorScheme: "light", WaitMs: 2000})
		if err != nil {
			t.Skipf("the probe could not run here: %v", err)
		}
		return sigs[0]
	}
	s := probe(true)
	if s.StretchError != "" {
		t.Fatalf("stretch failed: %s", s.StretchError)
	}
	if len(s.LayoutStretched) != 2 {
		t.Fatalf("stretched at %d widths, want 2: %+v", len(s.LayoutStretched), s.LayoutStretched)
	}
	for _, l := range s.LayoutStretched {
		if l.Error != "" {
			t.Fatalf("at %d: %s", l.Width, l.Error)
		}
		if l.Stretched != 6 {
			t.Errorf("at %d: %d text runs stretched, want 6", l.Width, l.Stretched)
		}
		var cut, spill []string
		for _, c := range l.Cut {
			cut = append(cut, c.Widget+"="+c.Text)
		}
		for _, c := range append(l.Spill, l.Covered...) {
			spill = append(spill, c.Widget+"="+c.Text)
		}
		sort.Strings(cut)
		// Only the label that fits today, named by its text as it is.
		if got := strings.Join(cut, " "); got != "txtCut=Delivery address" {
			t.Errorf("at %d: cut = %q", l.Width, got)
		}
		if got := strings.Join(spill, " "); got != "cardSpill=OrderReference" {
			t.Errorf("at %d: spill = %q", l.Width, got)
		}
	}
	// Today's layout walk does not see them: they fit.
	for _, l := range s.Layout {
		for _, c := range append(append(l.Cut, l.Spill...), l.Covered...) {
			if c.Widget == "txtCut" || c.Widget == "cardSpill" {
				t.Errorf("at %d: %s already breaks without stretching", l.Width, c.Widget)
			}
		}
	}
	// The text is put back: the page shot taken after it is the one taken
	// without stretching.
	if plain := probe(false); s.PageShot == nil || plain.PageShot == nil || s.PageShot.PNG != plain.PageShot.PNG {
		t.Errorf("the page is not as it was after stretching")
	}
}
