// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"math"
	"strings"
)

// UIBaseline is this run compared with an earlier one (`--baseline <dir>`,
// a folder `--snapshot` wrote): each page's screenshot and score.
type UIBaseline struct {
	From      string         `json:"from"`                // the folder, as given
	Generated string         `json:"generated,omitempty"` // when the earlier run was made
	Mask      []string       `json:"mask,omitempty"`      // the earlier run's --mask, when it differs from this one's
	Pages     []UIPageChange `json:"pages"`
}

// Screenshot states of a page against the baseline.
const (
	UIShotChanged     = "changed"
	UIShotUnchanged   = "unchanged"
	UIShotNew         = "new"          // in this run only
	UIShotGone        = "gone"         // in the baseline only
	UIShotNotCompared = "not compared" // Reason says why
)

// UIPageChange is one page against the baseline, matched by URL: its
// screenshot compared, and the baseline's score measures, the score being
// recomputed from both at render so an annotation counts on both sides.
type UIPageChange struct {
	Name    string           `json:"name"`
	Home    bool             `json:"home,omitempty"`
	URL     string           `json:"url"`
	Shot    string           `json:"shot"`
	Reason  string           `json:"reason,omitempty"`
	Compare *ShotCompare     `json:"compare,omitempty"`
	Score   *UIScoreMeasures `json:"score,omitempty"` // the baseline's
}

// uiBaselineSection is the comparison with the baseline, and its stat: the
// pages whose screenshot changed, of those compared.
func uiBaselineSection(d UIData, ann *Annotations) (Section, Stat) {
	b := d.Baseline
	s := Section{ID: "baseline", Title: "Changes since the baseline",
		Intro: fmt.Sprintf("This run against `%s`%s: each page's screenshot (light mode, at the probe window's width, made as tall as its content) compared pixel by pixel, and its consistency score. A change is a prompt to look, never a failure: it can be the fix you made.",
			b.From, uiWhen(b.Generated))}
	now := map[string]UIPage{}
	for _, p := range d.Pages {
		now[p.URL] = p
	}
	t := Table{Columns: []string{"Page", "Screenshot", "Score", "Parts that moved"}}
	var shots []Shot
	changed, compared, shown, crops := 0, 0, 0, 0
	for _, c := range b.Pages {
		pg := UIPage{Name: c.Name, Home: c.Home}
		label := uiPageLabel(pg)
		shot, cls := c.Shot, ""
		switch c.Shot {
		case UIShotChanged:
			changed++
			compared++
			cls = "warn"
			n := 0
			if c.Compare != nil {
				n = len(c.Compare.Regions) + c.Compare.More
				shot = fmt.Sprintf("changed: %s%% of the page, %s", uiPct(c.Compare.Share), count(n, "region", "regions"))
				if c.Compare.Before != c.Compare.After {
					shot += fmt.Sprintf("; %d×%d px, was %d×%d", c.Compare.After[0], c.Compare.After[1], c.Compare.Before[0], c.Compare.Before[1])
				}
				for i, r := range c.Compare.Regions {
					shown++
					at := fmt.Sprintf("%s · change %d of %d", strings.ReplaceAll(label, " (home page, `/`)", ""), i+1, n)
					if r.Before != "" {
						shots = append(shots, Shot{Src: "data:image/png;base64," + r.Before, Alt: "before: " + at,
							Caption: fmt.Sprintf("%s, at %d, %d (%d×%d px) · before", at, r.X, r.Y, r.W, r.H)})
						crops++
					}
					if r.After != "" {
						shots = append(shots, Shot{Src: "data:image/png;base64," + r.After, Alt: "after: " + at, Caption: at + " · after"})
						crops++
					}
				}
			}
		case UIShotUnchanged:
			compared++
			cls = "ok"
		case UIShotNew:
			shot = "new: not in the baseline"
		case UIShotGone:
			shot = "gone: not in this run"
		case UIShotNotCompared:
			shot = "not compared: " + c.Reason
		}
		score, parts := "", ""
		if p, ok := now[c.URL]; ok && c.Score != nil && p.Score != nil && c.Score.Error == "" && p.Score.Error == "" {
			score, parts = uiScoreMove(p, *c.Score, *p.Score, ann, d.ScoreWeights)
		}
		t.Rows = append(t.Rows, []string{label, shot, score, parts})
		t.Classes = append(t.Classes, []string{"", cls, "", ""})
	}
	s.Blocks = []Block{t}
	if len(b.Mask) > 0 {
		s.Blocks = append(s.Blocks, Callout{Kind: "warn", Text: "The baseline was taken with another `--mask` (" + strings.Join(b.Mask, ", ") + "): what one run painted over and the other did not reads as changed."})
	}
	if shown > 0 {
		s.Blocks = append(s.Blocks, Para{Text: fmt.Sprintf("%s a before and after in the HTML report, the largest first, at most %d a page; mask what changes every run (a date, a counter) with `--mask <selector>`.", count(shown, "change has", "changes have"), shotRegions)})
		s.Blocks = append(s.Blocks, Gallery{Caption: "Each change, before and after, with 24 px round it:", Shots: shots,
			Fallback: fmt.Sprintf("(%d crops in the HTML report.)", crops)})
	}
	st := Stat{Label: "changed since the baseline", Value: fmt.Sprintf("%d of %d", changed, compared),
		Note: "pages whose screenshot changed, of those compared; a prompt to look", Status: statusIf(false, changed > 0)}
	return s, st
}

// uiScoreMove is a page's score before and after, and its parts that moved a
// point or more.
func uiScoreMove(p UIPage, before, after UIScoreMeasures, ann *Annotations, weights map[string]float64) (string, string) {
	pb, pa := UIScoreParts(before), UIScoreParts(after)
	sb, okb := uiPageScore(p, pb, ann, weights)
	sa, oka := uiPageScore(p, pa, ann, weights)
	score := ""
	if okb && oka {
		score = fmt.Sprintf("%.0f → %.0f", sb, sa)
		if d := math.Round(sa) - math.Round(sb); d != 0 {
			score += fmt.Sprintf(" (%+.0f)", d)
		}
	}
	was := map[string]UIScorePart{}
	for _, pt := range pb {
		was[pt.Part] = pt
	}
	var moved []string
	for _, pt := range pa {
		w, ok := was[pt.Part]
		if !ok || !w.Measured || !pt.Measured || math.Round(w.Score) == math.Round(pt.Score) || uiScoreWeight(weights, pt.Part) == 0 {
			continue
		}
		moved = append(moved, fmt.Sprintf("%s %.0f → %.0f", uiScoreNames[pt.Part], w.Score, pt.Score))
	}
	return score, strings.Join(moved, "; ")
}

func uiWhen(generated string) string {
	if generated == "" {
		return ""
	}
	if len(generated) >= 10 {
		generated = generated[:10]
	}
	return ", taken " + generated
}

// uiPct is a share in percent, to two decimals under 10 and none above.
func uiPct(v float64) string {
	if v >= 10 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}
