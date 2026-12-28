// SPDX-License-Identifier: Apache-2.0

package docker

import _ "embed"

// contrastWalkJS is the contrast walk of `mxcli report ui`: one function
// expression the page probe passes to page.evaluate. See the file's header for
// the rules it applies and the measurements behind them.
//
//go:embed uiprobe/contrast.js
var contrastWalkJS string

// paletteWalkJS is the palette walk: the theme's colour tokens and every colour
// the page paints that is not one of them. See the file's header.
//
//go:embed uiprobe/palette.js
var paletteWalkJS string

// layoutWalkJS is the layout walk: text cut off or spilling out of its box,
// horizontal scroll, and controls that overlap, touch or are too small, at
// one viewport width.
//
//go:embed uiprobe/layout.js
var layoutWalkJS string

// scoreWalkJS is the score walk: the measures behind the visual consistency
// score (palette by area, type and spacing against the theme's scales,
// typefaces, alignment, line length and height, density). The report keeps
// them as they are and scores them when it renders (projectreport.UIScoreMeasures).
//
//go:embed uiprobe/score.js
var scoreWalkJS string

// wcagWalkJS is the WCAG walk: accessible names, page language, links told
// apart by colour only, and heading structure, read from the loaded page.
//
//go:embed uiprobe/wcag.js
var wcagWalkJS string

// focusWalkJS is the focus walk: it tabs through the page and decides, from
// pixels, whether each control's focus shows, is faint or is covered. It runs
// in node, given the page, not in the page.
//
//go:embed uiprobe/focus.js
var focusWalkJS string

// evidenceJS takes the evidence crops: each finding's widget boxed and
// screenshotted, in the mode and at the width it was found in. It runs in
// node, last, given the page and the walks' results.
//
//go:embed uiprobe/evidence.js
var evidenceJS string

//go:embed uiprobe/pageshot.js
var pageShotJS string

// stretchJS is the lengthened-text pass: the layout walk again with the
// page's text 40% longer, keeping only what breaks then. It runs in node.
//
//go:embed uiprobe/stretch.js
var stretchJS string

// columnWalkJS is the column balance walk: tables whose needy column (cut
// or wrapping in most rows) sits next to columns using under half their
// width, at one viewport width.
//
//go:embed uiprobe/columns.js
var columnWalkJS string

// ColumnResult is the column balance walk at one width: the tables and
// columns measured, and each needy column with the idle ones beside it.
type ColumnResult struct {
	Width    int             `json:"width"`
	Tables   int             `json:"tables"`
	Columns  int             `json:"columns"`
	Findings []ColumnFinding `json:"findings"`
	Error    string          `json:"error,omitempty"`
}

// ColumnFinding is one needy column of a table (Widget): its values Cut in
// Cut of Rows rows, or wrapping to 3 lines or more in Wrapped of Rows; its
// content Width and Widest natural one-line value, px; the idle columns
// beside it, which free Freed px cut to their widest value; and what that
// buys: CutAfter rows still cut, or LinesAfter lines instead of Lines.
type ColumnFinding struct {
	Widget     string       `json:"widget"`
	Column     string       `json:"column"`
	Why        string       `json:"why"` // cut or wraps
	Rows       int          `json:"rows"`
	Width      int          `json:"width"`
	Widest     int          `json:"widest"`
	Idle       []ColumnIdle `json:"idle"`
	Freed      int          `json:"freed"`
	Cut        int          `json:"cut,omitempty"`
	CutAfter   int          `json:"cutAfter"`
	Wrapped    int          `json:"wrapped,omitempty"`
	Lines      int          `json:"lines,omitempty"`
	LinesAfter int          `json:"linesAfter,omitempty"`
}

// ColumnIdle is a column using under half its width: it needs Widest of
// its Width px, for its widest value or its header, whichever is wider.
type ColumnIdle struct {
	Column string `json:"column"`
	Width  int    `json:"width"`
	Widest int    `json:"widest"`
}

// EvidenceShot is one crop: the finding's key without its page
// ("contrast:<widget>", "layout:<check>:<widget>", "wcag:<check>:<widget>",
// "contrast-dark:<widget>", "darkmode:<widget>"), the mode and width it was
// taken at, and the PNG, base64.
type EvidenceShot struct {
	Key   string `json:"key"`
	Mode  string `json:"mode"`
	Width int    `json:"width"`
	PNG   string `json:"png"`
}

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

// PaletteResult is what the palette walk found on one page in one mode.
type PaletteResult struct {
	// Tokens counts the colour-valued custom properties on :root; 0 means the
	// theme declares no palette, and Off is then empty, not "everything".
	Tokens   int `json:"tokens"`
	Distinct int `json:"distinct"` // distinct colours among the tokens
	// Painted counts the distinct colours the page paints; Exact + Tint +
	// OffCount = Painted. Tint is a token's colour at another opacity.
	Painted  int             `json:"painted"`
	Exact    int             `json:"exact"`
	Tint     int             `json:"tint"`
	OffCount int             `json:"offCount"`
	Off      []PaletteColour `json:"off"`
	// Palette is the theme's colours, each with up to three token names.
	Palette []PaletteToken `json:"palette,omitempty"`
	Error   string         `json:"error,omitempty"`
}

// PaletteToken is one colour of the theme's palette and the tokens naming it.
type PaletteToken struct {
	Colour string   `json:"colour"` // #rrggbb
	Names  []string `json:"names"`
}

// PaletteColour is one colour off the palette: #rrggbb, with "@50%" for a
// translucent one, how often it is painted, as what, and a few examples with
// the declaration that set each.
type PaletteColour struct {
	Colour   string           `json:"colour"`
	Uses     int              `json:"uses"`
	Props    []string         `json:"props"` // color, background, border
	Examples []PaletteExample `json:"examples"`
}

// PaletteExample is one element painted with an off-palette colour.
type PaletteExample struct {
	Prop   string        `json:"prop"`
	Widget string        `json:"widget"`
	Tag    string        `json:"tag"`
	Source PaletteSource `json:"source"`
}

// PaletteSource is the declaration the browser applied: an inline style on the
// widget Widget, a stylesheet rule (Selector in Sheet, the path the app served
// it from), the browser's default, or unknown. Inherited is set when the text
// takes the colour from an ancestor.
type PaletteSource struct {
	Kind      string `json:"kind"` // inline, rule, default, unknown
	Widget    string `json:"widget,omitempty"`
	Selector  string `json:"selector,omitempty"`
	Sheet     string `json:"sheet,omitempty"`
	Value     string `json:"value,omitempty"`
	Inherited bool   `json:"inherited,omitempty"`
}

// LayoutResult is what the layout walk found on one page at one width. Each
// list is capped; Counts has the full numbers.
type LayoutResult struct {
	Width    int            `json:"width"`
	Texts    int            `json:"texts"`    // text runs measured
	Controls int            `json:"controls"` // controls measured
	HScroll  *LayoutHScroll `json:"hscroll,omitempty"`
	Cut      []LayoutText   `json:"cut"`
	Spill    []LayoutText   `json:"spill"`
	Covered  []LayoutText   `json:"covered"`
	Overlap  []LayoutPair   `json:"overlap"`
	Small    []LayoutTarget `json:"small"`
	Touching []LayoutPair   `json:"touching"`
	// Unequal and Mismatched are ako/mxcli#2901's alignment checks.
	Unequal    []LayoutUnequal `json:"unequal"`
	Mismatched []LayoutGroup   `json:"mismatched"`
	Counts     map[string]int  `json:"counts"`
	// Stretched is how many text runs the lengthened-text pass made longer.
	Stretched int    `json:"stretched,omitempty"`
	Error     string `json:"error,omitempty"`
}

// LayoutHScroll is a page wider than the window, with the element reaching
// furthest right.
type LayoutHScroll struct {
	ScrollWidth int `json:"scrollWidth"`
	ClientWidth int `json:"clientWidth"`
	Widest      *struct {
		Right  int    `json:"right"`
		Widget string `json:"widget"`
		Tag    string `json:"tag"`
	} `json:"widest,omitempty"`
}

// LayoutText is a text run cut off by the clipping ancestor By (Axis x or y,
// Px hidden), spilling Px out of the box Box, or painted over by Under (and
// then also spilling when Px > 0).
type LayoutText struct {
	Widget string `json:"widget"`
	Text   string `json:"text"`
	By     string `json:"by,omitempty"`
	Axis   string `json:"axis,omitempty"`
	Box    string `json:"box,omitempty"`
	Under  string `json:"under,omitempty"`
	Px     int    `json:"px"`
}

// LayoutPair is two controls that overlap (W×H px) or touch (Gap px apart).
type LayoutPair struct {
	A   string  `json:"a"`
	B   string  `json:"b"`
	W   int     `json:"w,omitempty"`
	H   int     `json:"h,omitempty"`
	Gap float64 `json:"gap,omitempty"`
}

// LayoutUnequal is N repeated siblings of one Kind in one row of the
// container Widget, MinH–MaxH px tall and, when they are boxes of boxes whose
// widths differ by a tenth of the widest or more, MinW–MaxW px wide (else
// both 0).
type LayoutUnequal struct {
	Widget string `json:"widget"`
	Kind   string `json:"kind"`
	N      int    `json:"n"`
	MinH   int    `json:"minH"`
	MaxH   int    `json:"maxH"`
	MinW   int    `json:"minW,omitempty"`
	MaxW   int    `json:"maxW,omitempty"`
}

// LayoutGroup is an input group, Widget, whose Parts are Heights px tall and
// whose top or bottom edges lie up to Edge px apart.
type LayoutGroup struct {
	Widget  string   `json:"widget"`
	Parts   []string `json:"parts"`
	Heights []int    `json:"heights"`
	Edge    int      `json:"edge"`
}

// LayoutTarget is a control under 24×24 CSS px with no room around it.
type LayoutTarget struct {
	Widget string `json:"widget"`
	Tag    string `json:"tag"`
	Text   string `json:"text"`
	W      int    `json:"w"`
	H      int    `json:"h"`
}
