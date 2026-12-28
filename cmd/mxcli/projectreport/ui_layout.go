// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"sort"
	"strings"
)

// The layout part of `report ui` (docs/11-proposals/PROPOSAL_report_ui.md,
// Layer 3): each page is resized in place to each viewport width and its boxes
// read by cmd/mxcli/docker/uiprobe/layout.js. A finding is one check on one
// widget of one page, with the widths it was seen at.

// Layout checks, in the order the section lists them.
const (
	UILayoutHScroll  = "hscroll"  // the page is wider than the window
	UILayoutCut      = "cut"      // text cut off by a box that clips, without an ellipsis
	UILayoutCovered  = "covered"  // text painted over by another element
	UILayoutOverlap  = "overlap"  // two controls on top of each other
	UILayoutSmall    = "small"    // a target under 24×24 px with no room around it (WCAG 2.5.8)
	UILayoutSpill    = "spill"    // text running out of its box, still readable
	UILayoutTouching = "touching" // two buttons with no gap between them
	// ako/mxcli#2901: alignment.
	UILayoutMismatched = "mismatched" // the parts of an input group out of line
	UILayoutUnequal    = "unequal"    // repeated siblings in one row of unequal size
)

var uiLayoutOrder = []string{UILayoutHScroll, UILayoutCut, UILayoutCovered, UILayoutOverlap, UILayoutSmall, UILayoutSpill, UILayoutTouching, UILayoutMismatched, UILayoutUnequal}

// uiLayoutNames are the check names a reader sees.
var uiLayoutNames = map[string]string{
	UILayoutHScroll:    "horizontal scroll",
	UILayoutCut:        "cut off",
	UILayoutCovered:    "painted over",
	UILayoutOverlap:    "controls overlap",
	UILayoutSmall:      "small target",
	UILayoutSpill:      "spills out of its box",
	UILayoutTouching:   "buttons touch",
	UILayoutMismatched: "mismatched control group",
	UILayoutUnequal:    "unequal siblings",
}

// uiLayoutWarnOnly are the checks that are warnings: the content is still
// there to read or press, it just looks wrong. uiLayoutInfo are those of them
// that are information: usually content-driven, a matter of polish.
var uiLayoutWarnOnly = map[string]bool{UILayoutSpill: true, UILayoutTouching: true, UILayoutMismatched: true, UILayoutUnequal: true}

var uiLayoutInfo = map[string]bool{UILayoutUnequal: true}

// UILayout is the layout of one page at each width measured.
type UILayout struct {
	Widths   []int             `json:"widths"`
	Findings []UILayoutFinding `json:"findings,omitempty"`
	// Error is why the walk failed at some width; the widths it did run are
	// still in Findings.
	Error string `json:"error,omitempty"`
}

// UILayoutFinding is one check on one widget of a page. Widget is the
// mx-name-* widget, "a + b" for a pair, or the element when it has no name.
// Count is how many instances the worst width had (a list repeats a widget).
type UILayoutFinding struct {
	Check  string `json:"check"`
	Widget string `json:"widget"`
	Text   string `json:"text,omitempty"`
	Detail string `json:"detail"`
	Widths []int  `json:"widths"`
	Count  int    `json:"count"`
	// Fix is the advice for this finding where it depends on what was
	// measured (unequal siblings: height, width or both); empty means the
	// check's own advice.
	Fix string `json:"fix,omitempty"`
}

// UILayoutMerge folds per-width findings into one per check and widget, with
// the widths it appears at, widest first, and the largest count at any width.
func UILayoutMerge(widths []int, perWidth map[int][]UILayoutFinding) []UILayoutFinding {
	type key struct{ check, widget string }
	var order []key
	by := map[key]*UILayoutFinding{}
	ws := append([]int(nil), widths...)
	sort.Sort(sort.Reverse(sort.IntSlice(ws)))
	for _, w := range ws {
		n := map[key]int{}
		for _, f := range perWidth[w] {
			k := key{f.Check, f.Widget}
			n[k]++
			e := by[k]
			if e == nil {
				c := f
				c.Widths = nil
				c.Count = 0
				e = &c
				by[k] = e
				order = append(order, k)
			}
			if len(e.Widths) == 0 || e.Widths[len(e.Widths)-1] != w {
				e.Widths = append(e.Widths, w)
			}
		}
		for k, c := range n {
			if c > by[k].Count {
				by[k].Count = c
			}
		}
	}
	out := make([]UILayoutFinding, 0, len(order))
	for _, k := range order {
		out = append(out, *by[k])
	}
	rank := map[string]int{}
	for i, c := range uiLayoutOrder {
		rank[c] = i
	}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Check] < rank[out[j].Check] })
	return out
}

// uiLayoutKey is a layout finding's annotation key:
// layout:<page>:<check>:<widget>.
func uiLayoutKey(p UIPage, f UILayoutFinding) string {
	return "layout:" + nonEmpty(p.Name, "home") + ":" + f.Check + ":" + nonEmpty(f.Widget, "?")
}

// uiLayoutWidths is the widths any page was measured at, widest first.
func uiLayoutWidths(d UIData) []int {
	seen := map[int]bool{}
	var ws []int
	for _, p := range d.Pages {
		if p.Layout == nil {
			continue
		}
		for _, w := range p.Layout.Widths {
			if !seen[w] {
				seen[w] = true
				ws = append(ws, w)
			}
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ws)))
	return ws
}

// uiLayoutFix is what to do about a check.
var uiLayoutFix = map[string]string{
	UILayoutHScroll:    "Find the element named and let it shrink: a fixed width, a table or a long unbroken string is the usual cause. Atlas's `.table-responsive` scrolls a wide table inside its own box.",
	UILayoutCut:        "Let the box grow, wrap the text (`overflow-wrap: anywhere` for identifiers and URLs), or cut it with an ellipsis so the reader knows text is hidden.",
	UILayoutCovered:    "Part of the text is lost with no sign it is there. Let its box fit its column (a fixed width wider than the column is the usual cause), wrap the text (`overflow-wrap: anywhere`), or clip it with an ellipsis.",
	UILayoutOverlap:    "Give the floating element room: padding on the content the size of a fixed bar, or a margin between the controls.",
	UILayoutSmall:      "Make the target at least 24×24 CSS px, or keep 24 px of space around it (WCAG 2.5.8).",
	UILayoutSpill:      "Wrap the text in its box (`overflow-wrap: anywhere`), or give the box room for it.",
	UILayoutTouching:   "Put a gap between the buttons (Atlas's `spacing-outer-right` classes), or group them on purpose in a `btn-group`.",
	UILayoutMismatched: "Give the parts one height and let the group align them: the same size class on the button and the field, or `align-items: stretch` on the group rather than a fixed height on one part.",
	UILayoutUnequal:    uiUnequalFixHeight,
}

const (
	uiUnequalFixHeight = "Usually one has more content (a subtitle): stretch them to one height (`align-items: stretch`, `height: 100%` on the card in its column) or give them a shared `min-height`."
	uiUnequalFixWidth  = "Give them one width: equal columns (`flex: 1 1 0` or a `1fr` grid track, rather than a width from their content), or one fixed or minimum width."
)

// UIUnequalFix is the advice for unequal siblings that differ in height,
// in width, or in both (ako/mxcli#3302: height advice for cards that
// differed only in width).
func UIUnequalFix(height, width bool) string {
	switch {
	case height && width:
		return uiUnequalFixHeight + " " + uiUnequalFixWidth
	case width:
		return uiUnequalFixWidth
	}
	return uiUnequalFixHeight
}

// uiLayoutSection lists the layout findings, page by page, and returns how
// many are open, how many of those are problems rather than warnings, and the
// total.
func uiLayoutSection(d UIData, ann *Annotations) (Section, int, int, int) {
	ws := uiLayoutWidths(d)
	var wtxt []string
	for _, w := range ws {
		wtxt = append(wtxt, fmt.Sprint(w))
	}
	s := Section{ID: "layout", Title: "Layout",
		Intro: "Each page was resized in place to " + strings.Join(wtxt, ", ") + " CSS px wide and its element boxes read: text cut off or running out of its box, a page wider than the window, and controls that overlap, touch or are too small to hit, input groups whose parts are out of line, and repeated siblings in a row of unequal size. Most of these appear only at the phone width, or only with longer data than the test database has."}
	t := Table{Columns: []string{"Check", "Widget", "What", "Widths", "Fix", "Status"}}
	open, bad, total := 0, 0, 0
	var failed []string
	for _, p := range d.Pages {
		if p.Layout == nil {
			continue
		}
		if p.Layout.Error != "" {
			failed = append(failed, uiGroupLabel(p)+": "+p.Layout.Error)
		}
		for _, f := range p.Layout.Findings {
			total++
			key := uiLayoutKey(p, f)
			if !uiAccepted(ann, key) {
				open++
				if !uiLayoutWarnOnly[f.Check] {
					bad++
				}
			}
			uiLayoutRow(&t, ann, p, f, key, uiLayoutWarnOnly[f.Check], uiLayoutInfo[f.Check])
		}
	}
	if total == 0 {
		s.Blocks = []Block{Para{Text: "No layout defect was found on the measured pages at these widths."}}
	} else {
		s.Blocks = []Block{t}
	}
	if len(failed) > 0 {
		s.Blocks = append(s.Blocks, Callout{Kind: "warn", Text: "The layout walk failed on: " + strings.Join(failed, "; ") + "."})
	}
	return s, open, bad, total
}

// uiLayoutRow adds a layout finding's row to t under key; warn shows it open
// as a warning, not a failure, and info as information.
func uiLayoutRow(t *Table, ann *Annotations, p UIPage, f UILayoutFinding, key string, warn, info bool) {
	status, cls := uiStatus(ann, key)
	if warn && cls == "bad" {
		cls = "warn"
	}
	if info && cls == "warn" {
		cls = "info"
	}
	what := f.Detail
	if f.Text != "" {
		what = "“" + f.Text + "”: " + f.Detail
	}
	if f.Count > 1 {
		what += fmt.Sprintf(" (%d×)", f.Count)
	}
	var fw []string
	for _, w := range f.Widths {
		fw = append(fw, fmt.Sprint(w))
	}
	t.Rows = append(t.Rows, []string{uiLayoutNames[f.Check], "`" + nonEmpty(f.Widget, "?") + "`", what,
		strings.Join(fw, ", "), nonEmpty(f.Fix, uiLayoutFix[f.Check]), status})
	t.Classes = append(t.Classes, []string{"", "", "", "", "", cls})
	t.Groups = append(t.Groups, uiGroupLabel(p))
}

// uiStretchKey is the annotation key of what breaks only with longer text:
// stretch:<page>:<check>:<widget>, apart from the layout finding of the same
// widget, which is about today's text.
func uiStretchKey(p UIPage, f UILayoutFinding) string {
	return "stretch:" + nonEmpty(p.Name, "home") + ":" + f.Check + ":" + nonEmpty(f.Widget, "?")
}

// uiStretchBlocks lists, after the layout findings, what broke only once the
// page's text was 40% longer (`--stretch-text`): warnings, since it fits
// today. ran is false when no page was stretched.
func uiStretchBlocks(d UIData, ann *Annotations) (blocks []Block, open, total int, ran bool) {
	t := Table{Columns: []string{"Check", "Widget", "What", "Widths", "Fix", "Status"}}
	var failed []string
	for _, p := range d.Pages {
		if p.Stretched == nil {
			continue
		}
		ran = true
		if p.Stretched.Error != "" {
			failed = append(failed, uiGroupLabel(p)+": "+p.Stretched.Error)
		}
		for _, f := range p.Stretched.Findings {
			total++
			key := uiStretchKey(p, f)
			if !uiAccepted(ann, key) {
				open++
			}
			uiLayoutRow(&t, ann, p, f, key, true, uiLayoutInfo[f.Check])
		}
	}
	if !ran {
		return nil, 0, 0, false
	}
	intro := "Would break with longer text: every text on the page was made 40% longer in the browser (a translation, or a customer's name longer than the test data's), word by word, without a new place to break, and the layout walk run again at each width. Listed is only what broke then and not before, named by its text as it is; none of it is a defect today."
	if total == 0 {
		blocks = []Block{Para{Text: intro}, Para{Text: "Nothing broke with the text 40% longer."}}
	} else {
		blocks = []Block{Para{Text: intro}, t}
	}
	if len(failed) > 0 {
		blocks = append(blocks, Callout{Kind: "warn", Text: "Lengthening the text failed on: " + strings.Join(failed, "; ") + "."})
	}
	return blocks, open, total, true
}
