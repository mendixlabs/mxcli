// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"image"
	"math"
)

// UIAdvisory is the proposal's advisory measures of a page's first screen
// (docs/11-proposals/PROPOSAL_report_ui.md, "Advisory measures"): values to
// read, with no score and no verdict. Colourfulness is Hasler & Süsstrunk's
// (2003) M; Complexity the leaves of a quadtree split while a block's
// luminance varies; Balance Ngo, Teo & Byrne's (2003) BM, 0-1, over the
// content's pixels; Symmetry the share of content mirrored across the vertical
// centre line. Content is a pixel that differs visibly from the commonest
// colour; a screen with none has Content false and no balance or symmetry.
type UIAdvisory struct {
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Colourfulness float64 `json:"colourfulness"`
	Complexity    int     `json:"complexity"`
	Content       bool    `json:"content"`
	Balance       float64 `json:"balance"`
	Symmetry      float64 `json:"symmetry"`
	Error         string  `json:"error,omitempty"`
}

const (
	quadMin   = 8 // px: a block this small is a leaf
	quadSigma = 4 // luminance standard deviation (0-255) above which a block splits
)

// UIAdvisoryMeasures measures a PNG screenshot.
func UIAdvisoryMeasures(pngBytes []byte) (UIAdvisory, error) {
	img, err := decodeRGBA(pngBytes)
	if err != nil {
		return UIAdvisory{}, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	a := UIAdvisory{Width: w, Height: h}
	if w == 0 || h == 0 {
		return a, nil
	}
	a.Colourfulness = colourfulness(img)
	a.Complexity = quadLeaves(img, image.Rect(0, 0, w, h), luminanceTable(img))

	// The background is the commonest colour; content is what differs from it.
	counts := map[[3]byte]int{}
	for i := 0; i < len(img.Pix); i += 4 {
		counts[[3]byte{img.Pix[i], img.Pix[i+1], img.Pix[i+2]}]++
	}
	var bg [3]byte
	best := -1
	for c, n := range counts {
		if n > best || (n == best && (c[0] < bg[0] || (c[0] == bg[0] && (c[1] < bg[1] || (c[1] == bg[1] && c[2] < bg[2]))))) {
			bg, best = c, n
		}
	}
	ref := []byte{bg[0], bg[1], bg[2], 255}
	content := make([]bool, w*h)
	n := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if i := img.PixOffset(x, y); pixelsDiffer(img.Pix[i:i+4:i+4], ref) {
				content[y*w+x] = true
				n++
			}
		}
	}
	if n == 0 {
		return a, nil
	}
	a.Content = true
	cx, cy := float64(w)/2, float64(h)/2
	var wl, wr, wt, wb float64
	mirrored := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !content[y*w+x] {
				continue
			}
			px, py := float64(x)+0.5, float64(y)+0.5
			if px < cx {
				wl += cx - px
			} else {
				wr += px - cx
			}
			if py < cy {
				wt += cy - py
			} else {
				wb += py - cy
			}
			if content[y*w+(w-1-x)] {
				mirrored++
			}
		}
	}
	a.Balance = 1 - (ngo(wl, wr)+ngo(wt, wb))/2
	a.Symmetry = float64(mirrored) / float64(n)
	return a, nil
}

// ngo is |BM| along one axis: the weights' difference over the larger.
func ngo(a, b float64) float64 {
	m := math.Max(a, b)
	if m == 0 {
		return 0
	}
	return math.Abs(a-b) / m
}

// colourfulness is Hasler & Süsstrunk's M over every pixel:
// √(σrg² + σyb²) + 0.3 √(μrg² + μyb²), rg = R − G, yb = (R + G)/2 − B.
func colourfulness(img *image.RGBA) float64 {
	var srg, syb, qrg, qyb float64
	n := float64(len(img.Pix) / 4)
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b := float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])
		rg, yb := r-g, (r+g)/2-b
		srg, syb, qrg, qyb = srg+rg, syb+yb, qrg+rg*rg, qyb+yb*yb
	}
	mrg, myb := srg/n, syb/n
	vrg, vyb := math.Max(0, qrg/n-mrg*mrg), math.Max(0, qyb/n-myb*myb)
	m := math.Sqrt(vrg+vyb) + 0.3*math.Sqrt(mrg*mrg+myb*myb)
	return math.Round(m*100) / 100
}

// uiColourfulnessBand is Hasler & Süsstrunk's word for M, the band whose
// value (0, 15, 33, 45, 59, 82, 109) is nearest.
func uiColourfulnessBand(m float64) string {
	bands := []struct {
		upTo float64
		name string
	}{{7.5, "not colourful"}, {24, "slightly colourful"}, {39, "moderately colourful"}, {52, "averagely colourful"},
		{70.5, "quite colourful"}, {95.5, "highly colourful"}}
	for _, b := range bands {
		if m < b.upTo {
			return b.name
		}
	}
	return "extremely colourful"
}

// lumTable is a summed-area table of luminance and its square, so a block's
// mean and spread cost four lookups.
type lumTable struct {
	w     int
	s, sq []float64
}

func luminanceTable(img *image.RGBA) lumTable {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	t := lumTable{w: w + 1, s: make([]float64, (w+1)*(h+1)), sq: make([]float64, (w+1)*(h+1))}
	for y := 0; y < h; y++ {
		var rs, rq float64
		for x := 0; x < w; x++ {
			i := img.PixOffset(x, y)
			l := 0.2126*float64(img.Pix[i]) + 0.7152*float64(img.Pix[i+1]) + 0.0722*float64(img.Pix[i+2])
			rs, rq = rs+l, rq+l*l
			t.s[(y+1)*t.w+x+1] = t.s[y*t.w+x+1] + rs
			t.sq[(y+1)*t.w+x+1] = t.sq[y*t.w+x+1] + rq
		}
	}
	return t
}

func (t lumTable) sigma(r image.Rectangle) float64 {
	at := func(a []float64) float64 {
		return a[r.Max.Y*t.w+r.Max.X] - a[r.Min.Y*t.w+r.Max.X] - a[r.Max.Y*t.w+r.Min.X] + a[r.Min.Y*t.w+r.Min.X]
	}
	n := float64(r.Dx() * r.Dy())
	m := at(t.s) / n
	return math.Sqrt(math.Max(0, at(t.sq)/n-m*m))
}

// quadLeaves counts the leaves of the quadtree of r: a block splits in four
// while its luminance varies and it is larger than quadMin.
func quadLeaves(img *image.RGBA, r image.Rectangle, t lumTable) int {
	if (r.Dx() <= quadMin && r.Dy() <= quadMin) || t.sigma(r) <= quadSigma {
		return 1
	}
	mx, my := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
	n := 0
	for _, q := range []image.Rectangle{
		image.Rect(r.Min.X, r.Min.Y, mx, my), image.Rect(mx, r.Min.Y, r.Max.X, my),
		image.Rect(r.Min.X, my, mx, r.Max.Y), image.Rect(mx, my, r.Max.X, r.Max.Y),
	} {
		if !q.Empty() {
			n += quadLeaves(img, q, t)
		}
	}
	return n
}

// uiAdvisoryBlocks is the advisory measures' table and how to read it; none
// when no page has them. The cells carry no status: they are values, not a
// verdict.
func uiAdvisoryBlocks(d UIData) []Block {
	t := Table{Columns: []string{"Page", "Colourfulness", "Visual complexity", "Balance", "Symmetry"}}
	for _, p := range d.Pages {
		a := p.Advisory
		if a == nil {
			continue
		}
		row := []string{uiPageLabel(p), "", "", "", ""}
		if a.Error != "" {
			row[1] = "not measured: " + a.Error
		} else {
			row[1] = fmt.Sprintf("%.1f (%s)", a.Colourfulness, uiColourfulnessBand(a.Colourfulness))
			row[2] = fmt.Sprint(a.Complexity)
			row[3], row[4] = "—", "—"
			if a.Content {
				row[3], row[4] = fmt.Sprintf("%.2f", a.Balance), fmt.Sprintf("%.2f", a.Symmetry)
			}
		}
		t.Rows = append(t.Rows, row)
		t.Classes = append(t.Classes, make([]string, len(row)))
	}
	if len(t.Rows) == 0 {
		return nil
	}
	return []Block{
		Para{Text: "Advisory measures of each page's first screen (1280×720, light mode), shown as values with no score and no verdict. Colourfulness is Hasler & Süsstrunk's (2003) M, with their word for it. Visual complexity counts the blocks of a quadtree split while a block's brightness varies, down to 8 px: a calm screen has few. Balance is Ngo, Teo & Byrne's (2003) measure, 0–1, of the content's weight either side of the centre lines; symmetry the share of content mirrored across the vertical one. Reinecke et al. (CHI 2013) found colourfulness and complexity predict a first impression of appeal, through a model fit to ratings that varies between groups of people: use them to compare pages of one app, not as targets."},
		t,
	}
}
