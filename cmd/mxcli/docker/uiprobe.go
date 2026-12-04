// SPDX-License-Identifier: Apache-2.0

package docker

import _ "embed"

// contrastWalkJS is the contrast walk of `mxcli report ui`: one function
// expression the page probe passes to page.evaluate. See the file's header for
// the rules it applies and the measurements behind them.
//
//go:embed uiprobe/contrast.js
var contrastWalkJS string

// ContrastResult is what the contrast walk found on one page.
type ContrastResult struct {
	// Checked counts the visible text runs examined; Passed + FailedCount +
	// UncheckedCount = Checked.
	Checked        int               `json:"checked"`
	Passed         int               `json:"passed"`
	Failed         []ContrastFailure `json:"failed"`
	FailedCount    int               `json:"failedCount"`
	Unchecked      []ContrastSample  `json:"unchecked"`
	UncheckedCount int               `json:"uncheckedCount"`
	// Skipped counts text that is not measured at all: hidden, clipped
	// entirely out of view, an inactive control (WCAG exempts it), or empty.
	Skipped map[string]int `json:"skipped"`
	// Error is set when the walk itself threw: the page was not measured.
	Error string `json:"error,omitempty"`
}

// ContrastSample names one text run: the Mendix widget it is in (the nearest
// mx-name-* class), its element and the start of its text.
type ContrastSample struct {
	Widget string   `json:"widget"`
	Tag    string   `json:"tag"`
	Text   string   `json:"text"`
	Why    []string `json:"why,omitempty"`
}

// ContrastFailure is a text run below the WCAG AA ratio for its size.
type ContrastFailure struct {
	ContrastSample
	Ratio float64 `json:"ratio"`
	Need  float64 `json:"need"`
	Large bool    `json:"large"`
	// Icon is a glyph of an icon font: non-text (WCAG 1.4.11), so 3:1.
	Icon     bool    `json:"icon,omitempty"`
	FG       string  `json:"fg"`     // the text colour as painted, #rrggbb
	Ground   string  `json:"ground"` // the background as painted, #rrggbb
	Gradient bool    `json:"gradient"`
	Px       float64 `json:"px"`
	Weight   int     `json:"weight"`
}
