// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

// screen is a w×h white screenshot with the given rectangles filled.
func screen(t *testing.T, w, h int, fills ...fill) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for _, f := range fills {
		for y := f.r.Min.Y; y < f.r.Max.Y; y++ {
			for x := f.r.Min.X; x < f.r.Max.X; x++ {
				img.SetRGBA(x, y, f.c)
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestAdvisory_Colourfulness(t *testing.T) {
	// Grey has no colour.
	grey := screen(t, 64, 64, fill{image.Rect(0, 0, 64, 64), color.RGBA{128, 128, 128, 255}})
	if a, _ := UIAdvisoryMeasures(grey); a.Colourfulness != 0 {
		t.Errorf("grey: %.2f", a.Colourfulness)
	}
	// A flat red: no spread, all mean: 0.3 × √(255² + 127.5²).
	red := screen(t, 64, 64, fill{image.Rect(0, 0, 64, 64), color.RGBA{255, 0, 0, 255}})
	if a, _ := UIAdvisoryMeasures(red); !near(a.Colourfulness, 0.3*math.Hypot(255, 127.5)) {
		t.Errorf("red: %.2f", a.Colourfulness)
	}
	// Half black, half white: no colour either way.
	bw := screen(t, 64, 64, fill{image.Rect(0, 0, 32, 64), color.RGBA{0, 0, 0, 255}})
	if a, _ := UIAdvisoryMeasures(bw); a.Colourfulness != 0 {
		t.Errorf("black and white: %.2f", a.Colourfulness)
	}
	for _, c := range []struct {
		m    float64
		want string
	}{{0, "not colourful"}, {10, "slightly colourful"}, {30, "moderately colourful"}, {40, "averagely colourful"},
		{55, "quite colourful"}, {80, "highly colourful"}, {100, "extremely colourful"}} {
		if got := uiColourfulnessBand(c.m); got != c.want {
			t.Errorf("%.0f: %q, want %q", c.m, got, c.want)
		}
	}
}

func TestAdvisory_Complexity(t *testing.T) {
	// A blank screen is one block.
	if a, _ := UIAdvisoryMeasures(screen(t, 64, 64)); a.Complexity != 1 {
		t.Errorf("blank: %d leaves", a.Complexity)
	}
	// One 8 px mark in a corner: 64 → 4 of 32, one of them → 4 of 16, one
	// of those → 4 of 8, the mark among them: 3 + 3 + 4 leaves.
	mark := screen(t, 64, 64, fill{image.Rect(0, 0, 8, 8), color.RGBA{0, 0, 0, 255}})
	if a, _ := UIAdvisoryMeasures(mark); a.Complexity != 10 {
		t.Errorf("one mark: %d leaves", a.Complexity)
	}
	// More detail, more leaves.
	busy := screen(t, 64, 64, fill{image.Rect(0, 0, 8, 8), color.RGBA{0, 0, 0, 255}},
		fill{image.Rect(40, 40, 48, 48), color.RGBA{0, 0, 0, 255}}, fill{image.Rect(16, 48, 24, 56), color.RGBA{0, 0, 0, 255}})
	if a, _ := UIAdvisoryMeasures(busy); a.Complexity <= 10 {
		t.Errorf("three marks: %d leaves", a.Complexity)
	}
}

func TestAdvisory_BalanceAndSymmetry(t *testing.T) {
	black := color.RGBA{0, 0, 0, 255}
	// A box centred both ways: balanced and symmetric.
	centred := screen(t, 200, 100, fill{image.Rect(60, 30, 140, 70), black})
	if a, _ := UIAdvisoryMeasures(centred); !near(a.Balance, 1) || !near(a.Symmetry, 1) {
		t.Errorf("centred: balance %.2f, symmetry %.2f", a.Balance, a.Symmetry)
	}
	// A box on the left only, centred vertically: all the weight one side of
	// the vertical line, none off the horizontal one: Ngo's 1 − (1 + 0)/2.
	left := screen(t, 200, 100, fill{image.Rect(10, 30, 90, 70), black})
	if a, _ := UIAdvisoryMeasures(left); !near(a.Balance, 0.5) || !near(a.Symmetry, 0) {
		t.Errorf("left: balance %.2f, symmetry %.2f", a.Balance, a.Symmetry)
	}
	// Two boxes, mirrored: symmetric and balanced, though neither is centred.
	pair := screen(t, 200, 100, fill{image.Rect(10, 30, 50, 70), black}, fill{image.Rect(150, 30, 190, 70), black})
	if a, _ := UIAdvisoryMeasures(pair); !near(a.Balance, 1) || !near(a.Symmetry, 1) {
		t.Errorf("pair: balance %.2f, symmetry %.2f", a.Balance, a.Symmetry)
	}
	// The background is the commonest colour, not white: a dark page with a
	// light box on the left is as unbalanced as a light one with a dark box.
	dark := screen(t, 200, 100, fill{image.Rect(0, 0, 200, 100), color.RGBA{20, 20, 20, 255}}, fill{image.Rect(10, 30, 90, 70), color.RGBA{240, 240, 240, 255}})
	if a, _ := UIAdvisoryMeasures(dark); !near(a.Balance, 0.5) {
		t.Errorf("dark page: balance %.2f", a.Balance)
	}
	// A blank screen has no content to weigh: neither is measured.
	if a, _ := UIAdvisoryMeasures(screen(t, 200, 100)); a.Content {
		t.Errorf("a blank screen has content: %+v", a)
	}
	if _, err := UIAdvisoryMeasures([]byte("no")); err == nil {
		t.Errorf("a broken PNG measures")
	}
}
