// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"strings"
)

// How each page loaded (ako/mxcli#2903): read from the browser's timing APIs
// once the page settled, before the walks. Information, not a finding: the
// app runs on this machine, so the timings say little about production
// latency; layout shift and weight carry over.

// UILoad is how one page loaded.
type UILoad struct {
	// Since is "load" for a page loaded by URL (or the first a journey
	// measured), "step" for one a journey reached: only that step counts.
	Since        string    `json:"since"`
	TTFBMs       int       `json:"ttfbMs,omitempty"`
	FCPMs        int       `json:"fcpMs,omitempty"`
	LCPMs        int       `json:"lcpMs,omitempty"`
	LCPWidget    string    `json:"lcpWidget,omitempty"`
	ReadyMs      int       `json:"readyMs,omitempty"`
	CLS          float64   `json:"cls"`
	ShiftWidgets []UIShift `json:"shiftWidgets,omitempty"`
	Requests     int       `json:"requests"`
	Xas          int       `json:"xas"`
	// TransferBytes came over the network with the browser cache as the run
	// left it; WeightBytes is the page uncached.
	TransferBytes int64  `json:"transferBytes"`
	WeightBytes   int64  `json:"weightBytes"`
	Cold          bool   `json:"cold,omitempty"`
	Error         string `json:"error,omitempty"`
}

// UIShift is a widget's share of a page's layout shift.
type UIShift struct {
	Widget string  `json:"widget"`
	Value  float64 `json:"value"`
}

// The Core Web Vitals bands: good up to the first, poor past the second.
var (
	lcpBand  = [2]float64{2500, 4000}
	clsBand  = [2]float64{0.1, 0.25}
	ttfbBand = [2]float64{800, 1800}
)

// bandClass is the cell class of v against a band: ok, warn or bad.
func bandClass(v float64, b [2]float64) string {
	switch {
	case v > b[1]:
		return "bad"
	case v > b[0]:
		return "warn"
	}
	return "ok"
}

func fmtMs(ms int) string {
	if ms <= 0 {
		return "—"
	}
	if ms < 1000 {
		return fmt.Sprintf("%d ms", ms)
	}
	return fmt.Sprintf("%.1f s", float64(ms)/1000)
}

func fmtBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%d KB", b/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}

// uiLoadSection is the page load table, and its stat; ran is false when no
// page was read.
func uiLoadSection(d UIData) (Section, Stat, bool) {
	s := Section{ID: "load", Title: "Page load",
		Intro: "How each page loaded, read from the browser once it had settled and before anything else touched it. " +
			"The bands are Core Web Vitals' (LCP 2.5 s and 4 s, CLS 0.1 and 0.25, TTFB 0.8 s and 1.8 s). " +
			"The app runs on this machine: the timings compare pages with each other, not with production; layout shift and weight carry over. " +
			"A page a journey reached counts the step that opened it, not a load, and has no paint timings: the document it shows may be one an earlier step loaded."}
	t := Table{Columns: []string{"Page", "Measured", "TTFB", "FCP", "LCP", "Ready", "CLS", "Shifted most", "Requests (runtime)", "Transferred", "Weight"}}
	var ran bool
	var measured, poor, middling int
	var failed []string
	for _, p := range d.Pages {
		l := p.Load
		if l == nil {
			continue
		}
		ran = true
		if l.Error != "" {
			failed = append(failed, uiGroupLabel(p)+": "+l.Error)
			continue
		}
		measured++
		what := "page load"
		if l.Cold {
			what = "page load, empty cache"
		}
		switch {
		case l.Since == "step" && p.Via != "":
			what = strings.TrimPrefix(p.Via, "journey ")
		case l.Since == "step":
			what = "journey step"
		case p.Via != "":
			// A journey's first page: from the document load, through the
			// steps before it.
			what = strings.TrimPrefix(p.Via, "journey ") + ", from the page load"
		}
		cls := []string{"", "", "", "", "", "", bandClass(l.CLS, clsBand), "", "num", "num", "num"}
		worst := cls[6]
		if l.Since == "load" {
			if l.TTFBMs > 0 {
				cls[2] = bandClass(float64(l.TTFBMs), ttfbBand)
			}
			if l.LCPMs > 0 {
				cls[4] = bandClass(float64(l.LCPMs), lcpBand)
				worst = worse(worst, cls[4])
			}
		}
		switch worst {
		case "bad":
			poor++
		case "warn":
			middling++
		}
		lcp := fmtMs(l.LCPMs)
		if l.LCPMs > 0 && l.LCPWidget != "" {
			lcp += " (`" + l.LCPWidget + "`)"
		}
		var shifted []string
		for _, w := range l.ShiftWidgets {
			if w.Value < 0.0005 {
				continue // shows as 0.000
			}
			shifted = append(shifted, fmt.Sprintf("`%s` %.3f", w.Widget, w.Value))
		}
		row := []string{uiPageLabel(p), what, fmtMs(l.TTFBMs), fmtMs(l.FCPMs), lcp, fmtMs(l.ReadyMs),
			fmt.Sprintf("%.3f", l.CLS), strings.Join(shifted, ", "),
			fmt.Sprintf("%d (%d)", l.Requests, l.Xas), fmtBytes(l.TransferBytes), fmtBytes(l.WeightBytes)}
		if p.Via != "" {
			row[2], row[3], row[4], row[5] = "", "", "", ""
		}
		t.Rows = append(t.Rows, row)
		// Timings and CLS hold on one line, as numbers do.
		for _, ci := range []int{2, 3, 4, 5, 6} {
			cls[ci] = strings.TrimSpace(cls[ci] + " num")
		}
		t.Classes = append(t.Classes, cls)
	}
	if len(t.Rows) > 0 {
		s.Blocks = append(s.Blocks, t)
	} else {
		s.Blocks = append(s.Blocks, Para{Text: "No page could be read."})
	}
	if len(failed) > 0 {
		s.Blocks = append(s.Blocks, Para{Text: "Not read: " + strings.Join(failed, "; ") + "."})
	}
	st := Stat{Label: "page load, poor", Value: fmt.Sprint(poor),
		Note:   fmt.Sprintf("of %d read: LCP over 4 s or CLS over 0.25; %d needing improvement; on this machine, not production", measured, middling),
		Status: statusIf(false, poor+middling > 0)}
	return s, st, ran
}

// worse is the worse of two cell classes.
func worse(a, b string) string {
	rank := map[string]int{"": 0, "ok": 1, "warn": 2, "bad": 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}
