// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"
)

// pageShotFixture scrolls inside a region, as a Mendix page does, 2000 px of
// content in a 720 px window; it turns black in dark mode; and it shows the
// time, which changes every run.
const pageShotFixture = `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
body { margin: 0; font: 16px Arial, sans-serif; color: #222222; background: #ffffff; }
html.theme-dark body { background: #000000; color: #ffffff; }
.region { height: 100vh; overflow: auto; }
.clock { display: inline-block; width: 200px; height: 40px; background: #3050d0; color: #ffffff; }
.foot { height: 60px; background: #d03030; }
</style></head><body><div class="region"><div class="mx-page">
<h1>Orders</h1><span class="clock mx-name-clock"></span>
<div style="height: 1800px"></div><div class="foot mx-name-foot"></div>
</div></div><script>document.querySelector('.clock').textContent = new Date().toISOString();</script></body></html>`

func decodeShot(t *testing.T, s *PageShot) image.Image {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(s.PNG)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestPageShot_LightWholeAndMasked(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/shot": pageShotFixture})
	shoot := func() *PageShot {
		sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/shot"}}, Contrast: true, Dark: true, Wcag: true,
			Layout: []int{1280, 390}, PageShot: true, PageShotMask: []string{".clock"}, ColorScheme: "light", WaitMs: 2000})
		if err != nil {
			t.Skipf("the probe could not run here: %v", err)
		}
		if sigs[0].PageShot == nil {
			t.Fatalf("no page shot: %s", sigs[0].PageShotError)
		}
		return sigs[0].PageShot
	}
	s := shoot()
	img := decodeShot(t, s)
	b := img.Bounds()
	// At the window's width, and as tall as the region's content.
	if b.Dx() != 1280 || s.Width != 1280 || b.Dy() < 1900 || b.Dy() != s.Height {
		t.Fatalf("shot is %dx%d (reported %dx%d)", b.Dx(), b.Dy(), s.Width, s.Height)
	}
	at := func(x, y int) [3]uint32 {
		r, g, bl, _ := img.At(x, y).RGBA()
		return [3]uint32{r >> 8, g >> 8, bl >> 8}
	}
	// In light mode, after the dark walks.
	if c := at(1200, 300); c != [3]uint32{255, 255, 255} {
		t.Errorf("the page's background is %v, not white", c)
	}
	// The red footer, at the end of the region's content, is in the shot.
	found := false
	for y := b.Dy() - 200; y < b.Dy(); y++ {
		if at(20, y) == [3]uint32{208, 48, 48} {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("the footer at the end of the scrolling region is not in the shot")
	}
	// The clock is painted over, grey, not blue.
	grey, blue := 0, 0
	for y := 0; y < 200; y++ {
		for x := 0; x < 400; x++ {
			switch at(x, y) {
			case [3]uint32{136, 136, 136}:
				grey++
			case [3]uint32{48, 80, 208}:
				blue++
			}
		}
	}
	if grey < 200*40/2 || blue > 0 {
		t.Errorf("the clock is not masked: %d grey px, %d blue", grey, blue)
	}
	// Twice the same: the time is masked, nothing else moves.
	again := decodeShot(t, shoot())
	if again.Bounds() != b {
		t.Fatalf("the second shot is %v", again.Bounds())
	}
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			if img.At(x, y) != again.At(x, y) {
				t.Fatalf("the shots differ at %d, %d", x, y)
			}
		}
	}
}

// The first screen is the window as it opens, 1280×720 in light mode, taken
// before the window is stretched; alone, it takes no page shot.
func TestPageShot_FirstScreen(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/shot": pageShotFixture})
	for _, both := range []bool{false, true} {
		sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/shot"}}, Contrast: true, Dark: true,
			FirstScreen: true, PageShot: both, ColorScheme: "light", WaitMs: 2000})
		if err != nil {
			t.Skipf("the probe could not run here: %v", err)
		}
		s := sigs[0]
		if s.FirstScreen == "" {
			t.Fatalf("no first screen: %s", s.PageShotError)
		}
		if (s.PageShot != nil) != both {
			t.Errorf("page shot taken: %v, asked: %v", s.PageShot != nil, both)
		}
		img := decodeShot(t, &PageShot{PNG: s.FirstScreen})
		if b := img.Bounds(); b.Dx() != 1280 || b.Dy() != 720 {
			t.Errorf("first screen is %dx%d", b.Dx(), b.Dy())
		}
		if r, g, b, _ := img.At(1200, 300).RGBA(); r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
			t.Errorf("first screen not in light mode")
		}
	}
}
