// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"sort"
	"strings"
	"testing"
)

// evidenceFixture has one finding of each kind the crops cover, each on a
// named widget: faint text (contrast), a label cut off at the phone width
// (layout, seen only at 390 px), an icon button with no name (WCAG), and a
// heading level skipped (a WCAG warning). The faint text sits below the fold
// of a scrolling region, which the crop must scroll to and then scroll back.
const evidenceFixture = `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
body { margin: 0; font: 16px Arial, sans-serif; color: #222222; background: #ffffff; }
.region { height: 100vh; overflow: auto; }
.mx-page { padding: 0 16px; }
.faint { color: #bbbbbb; }
.cut { display: inline-block; width: 120px; white-space: nowrap; overflow: hidden; }
@media (min-width: 600px) { .cut { width: auto; } }
html.theme-dark .mx-name-hdrSkip { background: #000000; color: #ffffff; }
</style></head><body><div class="region mx-name-region"><div class="mx-page">
<h1>Orders</h1>
<h3 class="mx-name-hdrSkip">Details</h3>
<button class="mx-name-btnIcon"><span aria-hidden="true">✎</span></button>
<div><span class="cut mx-name-lblCut">Delivery address and instructions</span></div>
<div style="height: 1400px"></div>
<p class="faint mx-name-txtFaint">Prices exclude sales tax</p>
</div></div></body></html>`

func TestEvidence_CropsEachFindingWithItsWidgetBoxed(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/ev": evidenceFixture})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/ev"}}, Contrast: true, Wcag: true,
		Layout: []int{1280, 390}, Evidence: 10, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	by := map[string]EvidenceShot{}
	var keys []string
	for _, s := range sigs[0].Evidence {
		by[s.Key] = s
		keys = append(keys, s.Key)
	}
	sort.Strings(keys)
	want := []string{"contrast:txtFaint", "layout:cut:lblCut", "wcag:heading-skip:hdrSkip", "wcag:name:btnIcon"}
	if strings.Join(keys, " ") != strings.Join(want, " ") {
		t.Fatalf("crops:\n got %v\nwant %v\nerror %q", keys, want, sigs[0].EvidenceError)
	}
	if s := by["layout:cut:lblCut"]; s.Width != 390 || s.Mode != "light" {
		t.Errorf("the cut label is cropped at the width it was seen at: %+v", s.Width)
	}
	for _, k := range want {
		s := by[k]
		raw, err := base64.StdEncoding.DecodeString(s.PNG)
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: not a PNG: %v", k, err)
		}
		b := img.Bounds()
		if b.Dx() > 720 || b.Dy() > 400 || b.Dx() < 20 || b.Dy() < 10 {
			t.Errorf("%s: crop is %dx%d", k, b.Dx(), b.Dy())
		}
		// The box is drawn: magenta pixels in the crop.
		box := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				if r>>8 > 200 && g>>8 < 40 && bl>>8 > 100 && bl>>8 < 160 {
					box++
				}
			}
		}
		if box < 20 {
			t.Errorf("%s: no box drawn (%d magenta px)", k, box)
		}
		// The box is the finding's, whole: across the middle of the crop
		// its left and its right edge both show. A box round a block as
		// wide as the page (the paragraph the faint text is in) runs off
		// both sides.
		mid, left, right := (b.Min.Y+b.Max.Y)/2, false, false
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, mid).RGBA()
			if r>>8 > 200 && g>>8 < 40 && bl>>8 > 100 && bl>>8 < 160 {
				if x < (b.Min.X+b.Max.X)/2 {
					left = true
				} else {
					right = true
				}
			}
		}
		if !left || !right {
			t.Errorf("%s: the box's sides are not both in the crop (left %v, right %v)", k, left, right)
		}
	}
	// The region is scrolled back after the faint text's crop: the dark,
	// palette and score walks after it read the page as loaded.
	if sigs[0].EvidenceError != "" {
		t.Errorf("evidence error: %s", sigs[0].EvidenceError)
	}
}

// The cap keeps failures before warnings: with room for two, the heading
// warning is the one left out.
func TestEvidence_CapKeepsFailuresFirst(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/ev": evidenceFixture})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/ev"}}, Contrast: true, Wcag: true,
		Evidence: 2, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	var keys []string
	for _, s := range sigs[0].Evidence {
		keys = append(keys, s.Key)
	}
	sort.Strings(keys)
	if strings.Join(keys, " ") != "contrast:txtFaint wcag:name:btnIcon" {
		t.Errorf("with a cap of 2: %v", keys)
	}
	if sigs[0].EvidenceSkipped != 1 {
		t.Errorf("skipped = %d, want 1", sigs[0].EvidenceSkipped)
	}
}

// Without Evidence, no crop is taken.
func TestEvidence_OffByDefault(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/ev": evidenceFixture})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/ev"}}, Contrast: true, Wcag: true, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	if len(sigs[0].Evidence) != 0 {
		t.Errorf("crops without Evidence: %d", len(sigs[0].Evidence))
	}
}

// Text that fails in both modes and looks the same in both (a theme dark in
// either mode) gets one crop, taken in both: two identical images say nothing
// the one does not.
func TestEvidence_SameInBothModesIsOneCrop(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/ev": evidenceFixture})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/ev"}}, Contrast: true, Dark: true, Wcag: true,
		Evidence: 10, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	modes := map[string]string{}
	for _, s := range sigs[0].Evidence {
		modes[s.Key] = s.Mode
		// The heading turns black in dark mode only: its light-mode crop,
		// taken after the dark walks, is taken with the page back in light.
		if s.Key == "wcag:heading-skip:hdrSkip" {
			raw, _ := base64.StdEncoding.DecodeString(s.PNG)
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("%s: %v", s.Key, err)
			}
			b, dark := img.Bounds(), 0
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					if r, g, bl, _ := img.At(x, y).RGBA(); r>>8 < 8 && g>>8 < 8 && bl>>8 < 8 {
						dark++
					}
				}
			}
			if dark*10 > b.Dx()*b.Dy() {
				t.Errorf("the light-mode crop is taken in dark mode: %d of %d px black", dark, b.Dx()*b.Dy())
			}
		}
	}
	if modes["wcag:heading-skip:hdrSkip"] != "light" {
		t.Errorf("no light crop of the heading: %v", modes)
	}
	if _, ok := modes["contrast-dark:txtFaint"]; ok || modes["contrast:txtFaint"] != "light, dark" {
		t.Errorf("crops: %v (error %q)", modes, sigs[0].EvidenceError)
	}
}
