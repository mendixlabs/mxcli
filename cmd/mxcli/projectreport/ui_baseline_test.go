// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// page draws a w×h page, white with a grey header, and fills the given
// rectangles in their colours.
func page(t *testing.T, w, h int, fills ...struct {
	r image.Rectangle
	c color.RGBA
}) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{255, 255, 255, 255}
			if y < 40 {
				c = color.RGBA{60, 60, 60, 255}
			}
			img.SetRGBA(x, y, c)
		}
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

type fill = struct {
	r image.Rectangle
	c color.RGBA
}

func TestCompareShots(t *testing.T) {
	red := color.RGBA{220, 30, 30, 255}
	base := page(t, 400, 300, fill{image.Rect(20, 60, 120, 80), red})

	// The same page: unchanged.
	c, err := CompareShots(base, base)
	if err != nil || c.Pixels != 0 || len(c.Regions) != 0 {
		t.Fatalf("the same page: %+v %v", c, err)
	}

	// A shade no one sees (1 level of red) is not a change; pixelmatch's
	// threshold, 0.1 of the YIQ range.
	faint := page(t, 400, 300, fill{image.Rect(20, 60, 120, 80), color.RGBA{221, 30, 30, 255}})
	if c, _ := CompareShots(base, faint); c.Pixels != 0 {
		t.Errorf("a one-level shade counted: %d px", c.Pixels)
	}

	// Two separate changes: two regions, each boxed tight, the larger first,
	// each with a before and an after crop.
	two := page(t, 400, 300,
		fill{image.Rect(20, 60, 120, 80), color.RGBA{30, 30, 220, 255}}, // the red bar turned blue
		fill{image.Rect(300, 200, 330, 210), red})                       // a new mark far away
	c, _ = CompareShots(base, two)
	if c.Pixels != 100*20+30*10 || len(c.Regions) != 2 {
		t.Fatalf("two changes: %d px, %d regions", c.Pixels, len(c.Regions))
	}
	if r := c.Regions[0]; r.X != 20 || r.Y != 60 || r.W != 100 || r.H != 20 {
		t.Errorf("the first region is the bar: %+v", r)
	}
	if r := c.Regions[1]; r.X != 300 || r.Y != 200 || r.W != 30 || r.H != 10 {
		t.Errorf("the second region is the mark: %+v", r)
	}
	for i, r := range c.Regions {
		for _, s := range []string{r.Before, r.After} {
			raw, err := base64.StdEncoding.DecodeString(s)
			if err != nil {
				t.Fatalf("region %d: %v", i, err)
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("region %d: not a PNG: %v", i, err)
			}
			// The region with 24 px round it, inside the page.
			if b := img.Bounds(); b.Dx() < r.W || b.Dy() < r.H || b.Dx() > r.W+48 || b.Dy() > r.H+48 {
				t.Errorf("region %d crop is %dx%d for a %dx%d region", i, b.Dx(), b.Dy(), r.W, r.H)
			}
		}
	}
	if c.Share <= 0 || c.Share > 3 {
		t.Errorf("share %.2f%%", c.Share)
	}

	// Two marks a few px apart are one change, not two.
	near := page(t, 400, 300, fill{image.Rect(20, 60, 120, 80), red},
		fill{image.Rect(200, 100, 210, 110), red}, fill{image.Rect(214, 100, 224, 110), red})
	if c, _ := CompareShots(base, near); len(c.Regions) != 1 {
		t.Errorf("marks 4 px apart: %d regions", len(c.Regions))
	}

	// A page that grew: the new rows are changed, and the sizes are kept.
	taller := page(t, 400, 360, fill{image.Rect(20, 60, 120, 80), red})
	c, _ = CompareShots(base, taller)
	if c.Pixels != 400*60 || c.Before != [2]int{400, 300} || c.After != [2]int{400, 360} {
		t.Errorf("a taller page: %d px, %v → %v", c.Pixels, c.Before, c.After)
	}
	if len(c.Regions) != 1 || c.Regions[0].Y != 300 || c.Regions[0].H != 60 {
		t.Errorf("a taller page has %d regions", len(c.Regions))
	}

	if _, err := CompareShots([]byte("not a png"), base); err == nil {
		t.Errorf("a broken PNG compares")
	}
}
