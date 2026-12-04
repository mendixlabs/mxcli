// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"sort"
	"strings"
)

// The WCAG part of `report ui` beyond contrast (docs/11-proposals/
// PROPOSAL_report_ui.md, "WCAG beyond contrast"): what the loaded page shows
// without being interacted with, read by cmd/mxcli/docker/uiprobe/wcag.js.
// Each finding names its criterion, so the section reads as a partial WCAG
// audit with what it does not cover stated.

// WCAG checks.
const (
	UIWcagName        = "name"         // a control or image with no accessible name
	UIWcagLang        = "lang"         // <html lang> missing
	UIWcagLink        = "link"         // a link told apart by colour only
	UIWcagH1          = "h1"           // no level-1 heading, or more than one
	UIWcagHeadingSkip = "heading-skip" // a heading level skipped
	UIWcagFocus       = "focus"        // nothing shows a control has focus
	UIWcagFocusFaint  = "focus-faint"  // its focus indicator is under 3:1
	UIWcagFocusHidden = "focus-hidden" // covered entirely when it has focus
	UIWcagBoundary    = "boundary"     // a field's border and fill under 3:1
)

var uiWcagNames = map[string]string{
	UIWcagName:        "no accessible name",
	UIWcagLang:        "no page language",
	UIWcagLink:        "link by colour only",
	UIWcagH1:          "level-1 heading",
	UIWcagHeadingSkip: "heading level skipped",
	UIWcagFocus:       "focus not visible",
	UIWcagFocusFaint:  "focus faint",
	UIWcagFocusHidden: "focus hidden",
	UIWcagBoundary:    "field boundary faint",
}

// uiWcagWarnOnly are warnings, not failures: WCAG does not require headings
// (1.3.1), and how much of a focus indicator must reach 3:1 is the AAA
// criterion's measure (2.4.13), borrowed, not AA's. A faint field boundary
// is a failure of 1.4.11 by the letter, but Atlas's default input border is
// one (about 1.4:1), and as a failure it would make every Atlas form a
// readiness risk; it is reported as a warning by decision.
var uiWcagWarnOnly = map[string]bool{UIWcagH1: true, UIWcagHeadingSkip: true, UIWcagFocusFaint: true, UIWcagBoundary: true}

var uiWcagFix = map[string]string{
	UIWcagName:        "Give it a caption, a tooltip, a label or an alternative text",
	UIWcagLang:        "Set the app's languages; the client writes the user's language into `<html lang>`",
	UIWcagLink:        "Underline the link in running text, or make it differ from the text by 3:1",
	UIWcagH1:          "One heading at level 1 per page: the page's title",
	UIWcagHeadingSkip: "Use the next level down; style it with a class, not the level",
	UIWcagFocus:       "Do not remove the outline without a replacement: give `:focus-visible` an outline or ring at 3:1",
	UIWcagFocusFaint:  "Make the ring 2 px, in a colour 3:1 against what is around it",
	UIWcagFocusHidden: "Give the sticky bar room (`scroll-padding-top` its height), or move the control out from under the layer",
	UIWcagBoundary:    "Give the field a border at 3:1 against the background (Atlas: `$form-input-border-color`), or a fill that stands out by 3:1",
}

// uiWcagCriteria are the criteria the walk decides, in the order the
// coverage table lists them.
var uiWcagCriteria = []struct {
	id, name, checks string
	warnOnly, focus  bool
	focusChecks      string // checks, when the page was tabbed through
}{
	{"1.1.1", "Non-text content", "images with no name", false, false, ""},
	{"1.3.1", "Info and relationships", "heading structure (warnings)", true, false, ""},
	{"1.4.1", "Use of colour", "links in running text told apart by colour only", false, false, ""},
	{"1.4.11", "Non-text contrast", "field boundaries under 3:1 (warnings)", true, false, "field boundaries and focus indicators under 3:1 (warnings)"},
	{"2.4.7", "Focus visible", "controls whose focus changes nothing on screen", false, true, ""},
	{"2.4.11", "Focus not obscured (minimum)", "focused controls covered entirely", false, true, ""},
	{"3.1.1", "Language of page", "`<html lang>`", false, false, ""},
	{"3.3.2", "Labels or instructions", "form controls with no name", false, false, ""},
	{"4.1.2", "Name, role, value", "buttons, links and form controls with no name", false, false, ""},
}

// UIWcag is what the WCAG walk read on one page, in light mode.
type UIWcag struct {
	Lang     string          `json:"lang"`
	Findings []UIWcagFinding `json:"findings,omitempty"`
	Checked  struct {
		Controls  int `json:"controls"`
		Links     int `json:"links"`
		Headings  int `json:"headings"`
		Fields    int `json:"fields,omitempty"`
		Focusable int `json:"focusable,omitempty"`
	} `json:"checked"`
	Headings []int `json:"headings,omitempty"`
	// FocusWalked is the page tabbed through for the focus checks;
	// FocusError why that failed, FocusStopped where it stopped short.
	FocusWalked  bool   `json:"focusWalked,omitempty"`
	FocusError   string `json:"focusError,omitempty"`
	FocusStopped string `json:"focusStopped,omitempty"`
	// Error is why the walk failed on this page.
	Error string `json:"error,omitempty"`
}

// UIWcagFinding is one check on one widget. Criterion is the WCAG success
// criterion, or a comma-separated pair; Count is how many instances a list
// repeated.
type UIWcagFinding struct {
	Check     string `json:"check"`
	Criterion string `json:"criterion"`
	Widget    string `json:"widget"`
	Tag       string `json:"tag,omitempty"`
	Text      string `json:"text,omitempty"`
	Detail    string `json:"detail"`
	Count     int    `json:"count"`
}

// uiWcagKey is a finding's annotation key: wcag:<page>:<check>:<widget>.
func uiWcagKey(p UIPage, f UIWcagFinding) string {
	return "wcag:" + nonEmpty(p.Name, "home") + ":" + f.Check + ":" + nonEmpty(f.Widget, "?")
}

// uiWcagOn reports a run with the WCAG walk.
func uiWcagOn(d UIData) bool {
	for _, p := range d.Pages {
		if p.Wcag != nil {
			return true
		}
	}
	return false
}

// uiWcagSection lists the findings by page, then which criteria were decided
// and on how many pages each failed. It returns the open failures, the open
// warnings, the pages with no open failure and the pages walked.
func uiWcagSection(d UIData, ann *Annotations) (s Section, open, warn, clean, walked int) {
	s = Section{ID: "wcag", Title: "WCAG beyond contrast",
		Intro: "Each page, as loaded in light mode, read for what WCAG lets a tool decide without interacting: an accessible name on every button, link, form control and image; the page's language; links in running text told apart by more than colour; and the heading structure. Then the page is tabbed through: each control that takes focus must show it, at 3:1, and not be covered while it has it. Each finding names its criterion."}
	t := Table{Columns: []string{"Criterion", "Check", "Widget", "What", "Fix", "Status"}}
	failedOn := map[string]map[string]bool{} // criterion → pages with an open failure
	var errs, short []string
	focusOn := false
	for _, p := range d.Pages {
		if p.Wcag == nil {
			continue
		}
		if p.Wcag.Error != "" {
			errs = append(errs, uiGroupLabel(p)+": "+p.Wcag.Error)
			continue
		}
		walked++
		if p.Wcag.FocusWalked {
			focusOn = true
		}
		if p.Wcag.FocusError != "" {
			errs = append(errs, uiGroupLabel(p)+" (tabbing through it): "+p.Wcag.FocusError)
		}
		if p.Wcag.FocusStopped != "" {
			short = append(short, uiGroupLabel(p)+": "+p.Wcag.FocusStopped)
		}
		pageFails := 0
		for _, f := range p.Wcag.Findings {
			key := uiWcagKey(p, f)
			status, cls := uiStatus(ann, key)
			if !uiAccepted(ann, key) {
				if uiWcagWarnOnly[f.Check] {
					warn++
				} else {
					open++
					pageFails++
					for _, c := range strings.Split(f.Criterion, ",") {
						c = strings.TrimSpace(c)
						if failedOn[c] == nil {
							failedOn[c] = map[string]bool{}
						}
						failedOn[c][uiGroupLabel(p)] = true
					}
				}
			}
			if uiWcagWarnOnly[f.Check] && cls == "bad" {
				cls = "warn"
			}
			what := f.Detail
			if f.Text != "" {
				what = "“" + f.Text + "”: " + f.Detail
			}
			if f.Count > 1 {
				what += fmt.Sprintf(" (%d×)", f.Count)
			}
			t.Rows = append(t.Rows, []string{f.Criterion, uiWcagNames[f.Check], "`" + nonEmpty(f.Widget, "?") + "`", what, uiWcagFix[f.Check], status})
			t.Classes = append(t.Classes, []string{"", "", "", "", "", cls})
			t.Groups = append(t.Groups, uiGroupLabel(p))
		}
		if pageFails == 0 {
			clean++
		}
	}
	if len(t.Rows) > 0 {
		s.Blocks = append(s.Blocks, t)
	}
	cov := Table{Columns: []string{"Criterion", "What is checked", "Pages failing"}}
	for _, c := range uiWcagCriteria {
		if c.focus && !focusOn {
			continue
		}
		var pages []string
		for pg := range failedOn[c.id] {
			pages = append(pages, pg)
		}
		sort.Strings(pages)
		cell, cls := "none", "ok"
		if len(pages) > 0 {
			cell, cls = strings.Join(pages, ", "), "bad"
		}
		if c.warnOnly {
			cell, cls = "warnings only", ""
		}
		checks := c.checks
		if focusOn && c.focusChecks != "" {
			checks = c.focusChecks
		}
		cov.Rows = append(cov.Rows, []string{c.id + " " + c.name, checks, cell})
		cov.Classes = append(cov.Classes, []string{"", "", cls})
	}
	verdict := fmt.Sprintf("No automatic WCAG failure was found on %d of %d pages. That says only that these checks found nothing, never that a page is accessible.", clean, walked)
	if clean == 0 && walked > 0 {
		verdict = fmt.Sprintf("Each of the %d pages walked has at least one automatic WCAG failure.", walked)
	}
	notCovered := "Not covered, and to be checked by a person: whether a name, label or alternative text is meaningful; the focus order; keyboard operation beyond moving focus; the boundary of a control other than a text field (a button, a checkbox); captions and audio description; error suggestions; timing and motion; and anything inside a flow rather than on a page (a dialog an action opens, a wizard)."
	if !focusOn {
		notCovered = strings.Replace(notCovered, "the focus order;", "focus (the page was not tabbed through);", 1)
	}
	s.Blocks = append(s.Blocks, Para{Text: verdict}, cov, Para{Text: notCovered})
	if len(short) > 0 {
		s.Blocks = append(s.Blocks, Para{Text: "Tabbing stopped short on: " + strings.Join(short, "; ") + ". Controls past that point were not checked for focus."})
	}
	if len(errs) > 0 {
		s.Blocks = append(s.Blocks, Para{Text: "The walk failed on: " + strings.Join(errs, "; ") + "."})
	}
	return s, open, warn, clean, walked
}
