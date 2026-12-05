// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"sort"
)

// ShotCompare is what changed between two screenshots of a page: the pixels
// that differ visibly, as a count and a share of the larger page, the two
// sizes, and the changed pixels grouped into regions, largest first, at most
// shotRegions of them with a before and an after crop; More counts the rest.
type ShotCompare struct {
	Pixels  int          `json:"pixels"`
	Share   float64      `json:"share"` // percent
	Before  [2]int       `json:"before"`
	After   [2]int       `json:"after"`
	Regions []ShotRegion `json:"regions,omitempty"`
	More    int          `json:"more,omitempty"`
}

// ShotRegion is one changed area, in page px, with a crop of it and 24 px
// round it before and after (PNG, base64; Before is empty where the page was
// not that tall before).
type ShotRegion struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	W      int    `json:"w"`
	H      int    `json:"h"`
	Pixels int    `json:"pixels"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

const (
	shotRegions  = 3   // regions cropped per page
	shotCell     = 16  // px: changed pixels in touching cells are one region
	shotPad      = 24  // px round a region in its crop
	shotCropW    = 960 // the largest crop shown
	shotCropH    = 480
	shotMaxDelta = 35215 * 0.1 * 0.1 // pixelmatch's threshold 0.1 of the YIQ range
)

// CompareShots compares two PNG screenshots of a page pixel by pixel, as
// pixelmatch does: a pixel is changed when its colour moves more than 0.1 of
// the YIQ range, which no antialiasing difference of the same renderer
// reaches. Where one page is taller or wider, the extra area is changed.
func CompareShots(before, after []byte) (ShotCompare, error) {
	a, err := decodeRGBA(before)
	if err != nil {
		return ShotCompare{}, fmt.Errorf("the baseline screenshot: %w", err)
	}
	b, err := decodeRGBA(after)
	if err != nil {
		return ShotCompare{}, fmt.Errorf("the screenshot: %w", err)
	}
	ab, bb := a.Bounds(), b.Bounds()
	c := ShotCompare{Before: [2]int{ab.Dx(), ab.Dy()}, After: [2]int{bb.Dx(), bb.Dy()}}
	w, h := max(ab.Dx(), bb.Dx()), max(ab.Dy(), bb.Dy())
	cw, ch := (w+shotCell-1)/shotCell, (h+shotCell-1)/shotCell
	type box struct{ x0, y0, x1, y1, n int }
	cells := make(map[int]*box)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			inA, inB := x < ab.Dx() && y < ab.Dy(), x < bb.Dx() && y < bb.Dy()
			if inA && inB && !shotDiffers(a, b, x, y) {
				continue
			}
			c.Pixels++
			k := (y/shotCell)*cw + x/shotCell
			if bx := cells[k]; bx == nil {
				cells[k] = &box{x, y, x + 1, y + 1, 1}
			} else {
				bx.x0, bx.y0, bx.x1, bx.y1, bx.n = min(bx.x0, x), min(bx.y0, y), max(bx.x1, x+1), max(bx.y1, y+1), bx.n+1
			}
		}
	}
	if w*h > 0 {
		c.Share = 100 * float64(c.Pixels) / float64(w*h)
	}

	// Touching changed cells (8 neighbours) are one region.
	seen := make(map[int]bool)
	var regions []ShotRegion
	keys := make([]int, 0, len(cells))
	for k := range cells {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		if seen[k] {
			continue
		}
		seen[k] = true
		r := *cells[k]
		for stack := []int{k}; len(stack) > 0; {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cx, cy := cur%cw, cur/cw
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := cx+dx, cy+dy
					if nx < 0 || ny < 0 || nx >= cw || ny >= ch {
						continue
					}
					nk := ny*cw + nx
					if nb := cells[nk]; nb != nil && !seen[nk] {
						seen[nk] = true
						r.x0, r.y0, r.x1, r.y1, r.n = min(r.x0, nb.x0), min(r.y0, nb.y0), max(r.x1, nb.x1), max(r.y1, nb.y1), r.n+nb.n
						stack = append(stack, nk)
					}
				}
			}
		}
		regions = append(regions, ShotRegion{X: r.x0, Y: r.y0, W: r.x1 - r.x0, H: r.y1 - r.y0, Pixels: r.n})
	}
	sort.SliceStable(regions, func(i, j int) bool {
		if regions[i].Pixels != regions[j].Pixels {
			return regions[i].Pixels > regions[j].Pixels
		}
		return regions[i].Y < regions[j].Y
	})
	if len(regions) > shotRegions {
		c.More = len(regions) - shotRegions
		regions = regions[:shotRegions]
	}
	for i := range regions {
		r := &regions[i]
		crop := image.Rect(r.X-shotPad, r.Y-shotPad, r.X+r.W+shotPad, r.Y+r.H+shotPad)
		crop.Max.X, crop.Max.Y = min(crop.Max.X, crop.Min.X+shotCropW), min(crop.Max.Y, crop.Min.Y+shotCropH)
		r.Before, r.After = cropPNG(a, crop), cropPNG(b, crop)
	}
	c.Regions = regions
	return c, nil
}

// shotDiffers reports whether the pixel at x, y moved more than the threshold
// in YIQ, pixelmatch's colour distance.
func shotDiffers(a, b *image.RGBA, x, y int) bool {
	i, j := a.PixOffset(x, y), b.PixOffset(x, y)
	return pixelsDiffer(a.Pix[i:i+4:i+4], b.Pix[j:j+4:j+4])
}

// pixelsDiffer reports whether two RGBA pixels are visibly different: their
// YIQ distance, over white as pixelmatch blends transparency, is above
// shotMaxDelta.
func pixelsDiffer(pa, pb []byte) bool {
	if pa[0] == pb[0] && pa[1] == pb[1] && pa[2] == pb[2] && pa[3] == pb[3] {
		return false
	}
	rgb := func(p []byte) (float64, float64, float64) {
		al := float64(p[3]) / 255
		return 255 + (float64(p[0])-255)*al, 255 + (float64(p[1])-255)*al, 255 + (float64(p[2])-255)*al
	}
	r1, g1, b1 := rgb(pa)
	r2, g2, b2 := rgb(pb)
	yv := func(r, g, b float64) float64 { return r*0.29889531 + g*0.58662247 + b*0.11448223 }
	iv := func(r, g, b float64) float64 { return r*0.59597799 - g*0.27417610 - b*0.32180189 }
	qv := func(r, g, b float64) float64 { return r*0.21147017 - g*0.52261711 + b*0.31114694 }
	dy, di, dq := yv(r1, g1, b1)-yv(r2, g2, b2), iv(r1, g1, b1)-iv(r2, g2, b2), qv(r1, g1, b1)-qv(r2, g2, b2)
	return 0.5053*dy*dy+0.299*di*di+0.1957*dq*dq > shotMaxDelta
}

func decodeRGBA(b []byte) (*image.RGBA, error) {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if r, ok := img.(*image.RGBA); ok && r.Bounds().Min == (image.Point{}) {
		return r, nil
	}
	r := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(r, r.Bounds(), img, img.Bounds().Min, draw.Src)
	return r, nil
}

// cropPNG is the part of img inside rect, PNG base64; "" when none of it is.
func cropPNG(img *image.RGBA, rect image.Rectangle) string {
	rect = rect.Intersect(img.Bounds())
	if rect.Empty() {
		return ""
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img.SubImage(rect)); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}
