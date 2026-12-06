// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// The visual consistency score of `report ui` (docs/11-proposals/
// PROPOSAL_report_ui.md, "Visual consistency score"): named parts, each with
// its measure, target and score, from what cmd/mxcli/docker/uiprobe/score.js
// measured on a page. The page keeps the measures, not the scores, so a report
// re-rendered with --from scores with the formulas and annotations of now.
// It is information: it never gates readiness.

// UIScoreMeasures is what the score walk measured on one page, in light mode
// at the probe's window.
type UIScoreMeasures struct {
	Width      int       `json:"width"`
	Height     int       `json:"height"`
	FontScale  []float64 `json:"fontScale"`  // --font-size-* tokens, px
	SpaceScale []float64 `json:"spaceScale"` // --spacing-* tokens, px
	Tokens     int       `json:"tokens"`     // distinct colour tokens

	Palette struct {
		Cells   int `json:"cells"` // painted cells of Cell×Cell px
		OnCells int `json:"onCells"`
		Cell    int `json:"cell"`
		Off     []struct {
			Colour string `json:"colour"`
			Px2    int    `json:"px2"`
		} `json:"off"`
	} `json:"palette"`
	Type struct {
		Chars    int `json:"chars"`
		OnChars  int `json:"onChars"`
		Distinct int `json:"distinct"`
		Sizes    []struct {
			Px    float64 `json:"px"`
			Chars int     `json:"chars"`
			On    bool    `json:"on"`
		} `json:"sizes"`
	} `json:"type"`
	Faces struct {
		Families []UIScoreCount `json:"families"`
		Weights  []UIScoreCount `json:"weights"`
	} `json:"faces"`
	LineLength struct {
		Chars  int `json:"chars"` // characters of text that wraps
		InBand int `json:"inBand"`
		Worst  []struct {
			Widget string `json:"widget"`
			Text   string `json:"text"`
			Cpl    int    `json:"cpl"`
			Chars  int    `json:"chars"`
		} `json:"worst"`
	} `json:"lineLength"`
	LineHeight struct {
		Chars int `json:"chars"`
		OK    int `json:"ok"`
		Worst []struct {
			Widget string  `json:"widget"`
			Text   string  `json:"text"`
			Ratio  float64 `json:"ratio"`
			Chars  int     `json:"chars"`
		} `json:"worst"`
	} `json:"lineHeight"`
	Spacing struct {
		Values   int `json:"values"`
		OnValues int `json:"onValues"`
		Off      []struct {
			Px    float64 `json:"px"`
			Count int     `json:"count"`
		} `json:"off"`
	} `json:"spacing"`
	Alignment struct {
		Containers int `json:"containers"`
		Columns    int `json:"columns"`
		Lines      int `json:"lines"`
		Near       int `json:"near"`
		Worst      []struct {
			Widget  string `json:"widget"`
			Lines   int    `json:"lines"`
			Columns int    `json:"columns"`
			Near    int    `json:"near"`
			Edge    string `json:"edge"`
			At      []int  `json:"at"`
		} `json:"worst"`
	} `json:"alignment"`
	Density struct {
		Cells int `json:"cells"`
		Total int `json:"total"`
	} `json:"density"`
	Error string `json:"error,omitempty"`
}

// UIScoreCount is a name and how many characters use it.
type UIScoreCount struct {
	Name  string `json:"name"`
	Chars int    `json:"chars"`
}

// Score parts, in the order the report lists them.
const (
	UIScorePalette    = "palette"
	UIScoreType       = "type"
	UIScoreFaces      = "typefaces"
	UIScoreSpacing    = "spacing"
	UIScoreAlignment  = "alignment"
	UIScoreLineLength = "line-length"
	UIScoreLineHeight = "line-height"
	UIScoreDensity    = "density"
)

var uiScoreOrder = []string{UIScorePalette, UIScoreType, UIScoreFaces, UIScoreSpacing, UIScoreAlignment, UIScoreLineLength, UIScoreLineHeight, UIScoreDensity}

var uiScoreNames = map[string]string{
	UIScorePalette: "Palette", UIScoreType: "Type scale", UIScoreFaces: "Typefaces", UIScoreSpacing: "Spacing",
	UIScoreAlignment: "Alignment", UIScoreLineLength: "Line length", UIScoreLineHeight: "Line height", UIScoreDensity: "Density",
}

// UIScorePart is one part of a page's score. Measured is false when the page
// gives the part nothing to measure (no wrapping text, no scale declared):
// it is left out of the score, not counted as full marks.
type UIScorePart struct {
	Part     string
	Measured bool
	Score    float64 // 0-100
	Measure  string  // what was measured, in words
	Target   string
	Change   []string // what to change, worst first
	Why      string   // why it was not measured
}

// uiBand scores v against [lo, hi]: 100 inside; above, falling linearly to 0
// at twice hi; below, falling linearly to 0 at zero.
func uiBand(v, lo, hi float64) float64 {
	switch {
	case v > hi:
		return math.Max(0, 100*(1-(v-hi)/hi))
	case v < lo:
		return math.Max(0, 100*v/lo)
	}
	return 100
}

func uiShare(n, of int) float64 { return 100 * float64(n) / float64(of) }

func uiPx(v float64) string { return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") }

func uiPxList(vs []float64) string {
	var s []string
	for _, v := range vs {
		s = append(s, uiPx(v))
	}
	return strings.Join(s, ", ")
}

// UIScoreParts scores the measures, part by part, in report order.
func UIScoreParts(m UIScoreMeasures) []UIScorePart {
	var out []UIScorePart
	add := func(p UIScorePart) { out = append(out, p) }

	// Palette.
	pal := UIScorePart{Part: UIScorePalette, Target: "100% of the painted area in a token colour"}
	switch {
	case m.Tokens == 0:
		pal.Why = "the theme declares no colour tokens"
	case m.Palette.Cells == 0:
		pal.Why = "nothing painted"
	default:
		pal.Measured, pal.Score = true, uiShare(m.Palette.OnCells, m.Palette.Cells)
		pal.Measure = fmt.Sprintf("%.0f%% of the painted area", pal.Score)
		for _, o := range m.Palette.Off {
			pal.Change = append(pal.Change, fmt.Sprintf("%s over %d px²", o.Colour, o.Px2))
		}
	}
	add(pal)

	// Type scale.
	ty := UIScorePart{Part: UIScoreType}
	switch {
	case m.Type.Chars == 0:
		ty.Why = "no text"
	case len(m.FontScale) > 0:
		ty.Measured, ty.Score = true, uiShare(m.Type.OnChars, m.Type.Chars)
		ty.Target = "100% of the text on the scale (" + uiPxList(m.FontScale) + " px)"
		ty.Measure = fmt.Sprintf("%.0f%% of the text, in %d sizes", ty.Score, m.Type.Distinct)
		for _, s := range m.Type.Sizes {
			if !s.On {
				ty.Change = append(ty.Change, fmt.Sprintf("%s px: %d characters", uiPx(s.Px), s.Chars))
			}
		}
	default:
		ty.Measured, ty.Score = true, uiBand(float64(m.Type.Distinct), 0, 6)
		ty.Target = "6 sizes or fewer (the theme declares no `--font-size-*` scale)"
		ty.Measure = fmt.Sprintf("%d sizes", m.Type.Distinct)
		for _, s := range m.Type.Sizes {
			ty.Change = append(ty.Change, fmt.Sprintf("%s px: %d characters", uiPx(s.Px), s.Chars))
		}
	}
	add(ty)

	// Typefaces.
	fa := UIScorePart{Part: UIScoreFaces, Target: "2 families or fewer, 3 weights or fewer"}
	if m.Type.Chars == 0 {
		fa.Why = "no text"
	} else {
		nf, nw := len(m.Faces.Families), len(m.Faces.Weights)
		fa.Measured, fa.Score = true, (uiBand(float64(nf), 0, 2)+uiBand(float64(nw), 0, 3))/2
		fa.Measure = count(nf, "family", "families") + ", " + count(nw, "weight", "weights")
		list := func(xs []UIScoreCount) string {
			var s []string
			for _, x := range xs {
				s = append(s, fmt.Sprintf("%s (%d)", x.Name, x.Chars))
			}
			return strings.Join(s, ", ")
		}
		if nf > 2 {
			fa.Change = append(fa.Change, "families: "+list(m.Faces.Families))
		}
		if nw > 3 {
			fa.Change = append(fa.Change, "weights: "+list(m.Faces.Weights))
		}
	}
	add(fa)

	// Spacing.
	sp := UIScorePart{Part: UIScoreSpacing}
	switch {
	case len(m.SpaceScale) == 0:
		sp.Why = "the theme declares no `--spacing-*` scale"
	case m.Spacing.Values == 0:
		sp.Why = "no margin, padding or gap"
	default:
		sp.Measured, sp.Score = true, uiShare(m.Spacing.OnValues, m.Spacing.Values)
		sp.Target = "100% of margins, paddings and gaps on the scale (" + uiPxList(m.SpaceScale) + " px)"
		sp.Measure = fmt.Sprintf("%.0f%% of %d values", sp.Score, m.Spacing.Values)
		for _, o := range m.Spacing.Off {
			sp.Change = append(sp.Change, fmt.Sprintf("%s px ×%d", uiPx(o.Px), o.Count))
		}
	}
	add(sp)

	// Alignment.
	al := UIScorePart{Part: UIScoreAlignment, Target: "one alignment line per column"}
	if m.Alignment.Containers == 0 {
		al.Why = "no container of two or more blocks"
	} else {
		al.Measured, al.Score = true, uiShare(m.Alignment.Columns, m.Alignment.Lines+m.Alignment.Near)
		al.Measure = fmt.Sprintf("%d lines and %d near misses for %d columns, in %d containers", m.Alignment.Lines, m.Alignment.Near, m.Alignment.Columns, m.Alignment.Containers)
		for _, w := range m.Alignment.Worst {
			var at []string
			for _, x := range w.At {
				at = append(at, fmt.Sprint(x))
			}
			c := fmt.Sprintf("`%s`: content on %d %s edges (%s px in) for %s", w.Widget, w.Lines, w.Edge, strings.Join(at, ", "),
				count(w.Columns, "column", "columns"))
			if w.Near > 0 {
				c += fmt.Sprintf(", %d within 3 px", w.Near)
			}
			al.Change = append(al.Change, c)
		}
	}
	add(al)

	// Line length and line height, over text that wraps.
	ll := UIScorePart{Part: UIScoreLineLength, Target: "45–75 characters a line (Bringhurst)"}
	lh := UIScorePart{Part: UIScoreLineHeight, Target: "line height at least 1.4 × the font size"}
	if m.LineLength.Chars == 0 {
		ll.Why, lh.Why = "no paragraph (text that wraps, 90 characters or more)", "no paragraph (text that wraps, 90 characters or more)"
	} else {
		ll.Measured, ll.Score = true, uiShare(m.LineLength.InBand, m.LineLength.Chars)
		ll.Measure = fmt.Sprintf("%.0f%% of %d characters of paragraph text", ll.Score, m.LineLength.Chars)
		for _, w := range m.LineLength.Worst {
			ll.Change = append(ll.Change, fmt.Sprintf("`%s` “%s”: %d a line", w.Widget, w.Text, w.Cpl))
		}
		lh.Measured, lh.Score = true, uiShare(m.LineHeight.OK, m.LineHeight.Chars)
		lh.Measure = fmt.Sprintf("%.0f%% of %d characters of paragraph text", lh.Score, m.LineHeight.Chars)
		for _, w := range m.LineHeight.Worst {
			lh.Change = append(lh.Change, fmt.Sprintf("`%s` “%s”: %.1f×", w.Widget, w.Text, w.Ratio))
		}
	}
	add(ll)
	add(lh)

	// Density.
	de := UIScorePart{Part: UIScoreDensity, Target: "content covers 30–60% of the first screen"}
	if m.Density.Total == 0 {
		de.Why = "no window"
	} else {
		v := float64(m.Density.Cells) / float64(m.Density.Total)
		de.Measured, de.Score = true, uiBand(v, 0.3, 0.6)
		de.Measure = fmt.Sprintf("%.0f%% of the first screen", 100*v)
		if v < 0.3 {
			de.Change = []string{"sparse: the first screen is mostly empty"}
		} else if v > 0.6 {
			de.Change = []string{"crowded: little space between content"}
		}
	}
	add(de)
	return out
}

// uiScoreKey is a part's annotation key: score:<part>:<page>.
func uiScoreKey(p UIPage, part string) string {
	return "score:" + part + ":" + nonEmpty(p.Name, "home")
}

// uiPageScore is a page's score: the mean of its measured parts that no
// annotation takes out, each weighted by weights (1 when not named; 0 is
// off). ok is false when no part counts.
func uiPageScore(p UIPage, parts []UIScorePart, ann *Annotations, weights map[string]float64) (float64, bool) {
	sum, n := 0.0, 0.0
	for _, pt := range parts {
		w := uiScoreWeight(weights, pt.Part)
		if pt.Measured && !uiAccepted(ann, uiScoreKey(p, pt.Part)) {
			sum += w * pt.Score
			n += w
		}
	}
	if n == 0 {
		return 0, false
	}
	return sum / n, true
}

// uiScoreWeight is a part's weight: as given, else 1.
func uiScoreWeight(weights map[string]float64, part string) float64 {
	if w, ok := weights[part]; ok {
		return w
	}
	return 1
}

// ParseUIScoreWeights reads `--score-weights`: part=weight, each part one of
// the score's parts, each weight from 0 (the part is off) to 100. None given
// is nil, equal weights.
func ParseUIScoreWeights(specs []string) (map[string]float64, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	known := map[string]bool{}
	for _, p := range uiScoreOrder {
		known[p] = true
	}
	out := map[string]float64{}
	for _, s := range specs {
		part, val, ok := strings.Cut(strings.TrimSpace(s), "=")
		if !ok {
			return nil, fmt.Errorf("--score-weights %q: want part=weight", s)
		}
		part = strings.TrimSpace(part)
		if !known[part] {
			return nil, fmt.Errorf("--score-weights: %q is not a part of the score (%s)", part, strings.Join(uiScoreOrder, ", "))
		}
		w, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || w < 0 || w > 100 || math.IsNaN(w) {
			return nil, fmt.Errorf("--score-weights %q: the weight is a number from 0 (off) to 100", s)
		}
		out[part] = w
	}
	return out, nil
}

// uiScoreWeightsText says the weights in use, "" when they are equal.
func uiScoreWeightsText(weights map[string]float64) string {
	var named []string
	for _, p := range uiScoreOrder {
		w, ok := weights[p]
		switch {
		case !ok || w == 1:
			continue
		case w == 0:
			named = append(named, uiScoreNames[p]+" off")
		default:
			named = append(named, uiScoreNames[p]+" ×"+strconv.FormatFloat(w, 'f', -1, 64))
		}
	}
	if len(named) == 0 {
		return ""
	}
	return "Weights: " + strings.Join(named, ", ") + "; the rest ×1. A part that is off is shown and not counted."
}

// uiScoreOn reports whether any page was scored.
func uiScoreOn(d UIData) bool {
	for _, p := range d.Pages {
		if p.Score != nil {
			return true
		}
	}
	return false
}

// uiScoreSection is the score: the page by page table of parts, and what to
// change for every part under 90. It returns the app score (the mean over the
// pages), its lowest and highest, and how many pages count.
func uiScoreSection(d UIData, ann *Annotations) (Section, float64, float64, float64, int) {
	s := Section{ID: "score", Title: "Visual consistency",
		Intro: "Each page scored 0–100 from named parts, each the share of the page that keeps to the theme or a measured band, equally weighted unless `--score-weights` says otherwise. It scores consistency, not beauty: use it to compare pages of one app and to follow a page between releases, not to compare apps. It is information and never decides readiness. Measured in light mode at the probe window's width."}
	cols := []string{"Page", "Score"}
	for _, pt := range uiScoreOrder {
		cols = append(cols, uiScoreNames[pt])
	}
	t := Table{Columns: cols}
	change := Table{Columns: []string{"Part", "Measured", "Target", "Score", "What to change", "Status"}}
	var scores []float64
	var failed []string
	for _, p := range d.Pages {
		if p.Score == nil {
			continue
		}
		if p.Score.Error != "" {
			failed = append(failed, uiGroupLabel(p)+": "+p.Score.Error)
			continue
		}
		parts := UIScoreParts(*p.Score)
		score, ok := uiPageScore(p, parts, ann, d.ScoreWeights)
		row := []string{uiPageLabel(p), "—"}
		cls := []string{"", ""}
		bars := make([]*Bar, len(cols))
		if ok {
			scores = append(scores, score)
			row[1] = fmt.Sprintf("%.0f", score)
			cls[1] = uiScoreClass(score)
			bars[1] = &Bar{Pct: score, Status: map[string]string{"ok": "good", "warn": "warn", "bad": "bad"}[uiScoreClass(score)]}
		}
		var low []UIScorePart
		for _, pt := range parts {
			key := uiScoreKey(p, pt.Part)
			switch {
			case !pt.Measured:
				row, cls = append(row, "n/a"), append(cls, "")
			case uiScoreWeight(d.ScoreWeights, pt.Part) == 0:
				row, cls = append(row, fmt.Sprintf("%.0f (off)", pt.Score)), append(cls, "")
			case uiAccepted(ann, key):
				row, cls = append(row, fmt.Sprintf("%.0f (accepted)", pt.Score)), append(cls, "ok")
			default:
				row, cls = append(row, fmt.Sprintf("%.0f", pt.Score)), append(cls, uiScoreClass(pt.Score))
			}
			if pt.Measured && pt.Score < 90 && uiScoreWeight(d.ScoreWeights, pt.Part) > 0 {
				low = append(low, pt)
			}
		}
		t.Rows = append(t.Rows, row)
		t.Classes = append(t.Classes, cls)
		t.Bars = append(t.Bars, bars)
		sort.SliceStable(low, func(i, j int) bool { return low[i].Score < low[j].Score })
		for _, pt := range low {
			key := uiScoreKey(p, pt.Part)
			status, c := uiStatus(ann, key)
			if c == "bad" {
				c = uiScoreClass(pt.Score)
			}
			ch := pt.Change
			if len(ch) > 5 {
				ch = append(append([]string(nil), ch[:5]...), fmt.Sprintf("and %d more", len(pt.Change)-5))
			}
			change.Rows = append(change.Rows, []string{uiScoreNames[pt.Part], pt.Measure, pt.Target, fmt.Sprintf("%.0f", pt.Score),
				strings.Join(ch, "; "), status})
			change.Classes = append(change.Classes, []string{"", "", "", uiScoreClass(pt.Score), "", c})
			change.Groups = append(change.Groups, uiGroupLabel(p))
		}
	}
	if w := uiScoreWeightsText(d.ScoreWeights); w != "" {
		s.Blocks = append(s.Blocks, Para{Text: w})
	}
	if len(t.Rows) > 0 {
		s.Blocks = append(s.Blocks, t)
	}
	if len(change.Rows) > 0 {
		s.Blocks = append(s.Blocks, Para{Text: "Every part under 90, worst first, with what pulls it down. Accept a part that is so by design (a dashboard dense on purpose) with its key: it is taken out of that page's score."}, change)
	} else if len(t.Rows) > 0 {
		s.Blocks = append(s.Blocks, Para{Text: "Every measured part scores 90 or more."})
	}
	if len(failed) > 0 {
		s.Blocks = append(s.Blocks, Callout{Kind: "warn", Text: "The score walk failed on: " + strings.Join(failed, "; ") + "."})
	}
	s.Blocks = append(s.Blocks, uiAdvisoryBlocks(d)...)
	if len(scores) == 0 {
		return s, 0, 0, 0, 0
	}
	sum, lo, hi := 0.0, scores[0], scores[0]
	for _, v := range scores {
		sum += v
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	return s, sum / float64(len(scores)), lo, hi, len(scores)
}

// uiScoreClass shades a score: 90 and up ok, 70 and up warn, below bad.
func uiScoreClass(v float64) string {
	switch {
	case v >= 90:
		return "ok"
	case v >= 70:
		return "warn"
	}
	return "bad"
}
