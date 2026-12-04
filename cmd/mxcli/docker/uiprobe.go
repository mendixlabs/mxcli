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
	// Changed, HardCoded and HardCodedCount are set on the dark-mode walk only,
	// which compares each text run with itself in light mode on the same page.
	// Changed counts the runs whose text colour or background differs between
	// the modes: 0 means the theme has no dark mode, not that it passes.
	Changed        int         `json:"changed,omitempty"`
	HardCoded      []HardCoded `json:"hardCoded,omitempty"`
	HardCodedCount int         `json:"hardCodedCount,omitempty"`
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

// HardCoded is a text run one of whose colours does not follow the colour
// mode: its background flips while its text colour stays put ("text"), or the
// other way round ("background"). It is found whether or not the contrast
// happens to pass — the next theme change makes it fail.
type HardCoded struct {
	ContrastSample
	Stayed      string  `json:"stayed"` // "text" or "background": the side that did not follow
	LightFG     string  `json:"lightFg"`
	LightGround string  `json:"lightGround"`
	DarkFG      string  `json:"darkFg"`
	DarkGround  string  `json:"darkGround"`
	Ratio       float64 `json:"ratio"` // in dark mode
	Need        float64 `json:"need"`
}
