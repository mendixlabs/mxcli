// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

func TestRenderUI_Wcag(t *testing.T) {
	home := &UIWcag{Lang: "en-US", Headings: []int{1, 2, 3}, Findings: []UIWcagFinding{
		{Check: UIWcagName, Criterion: "1.1.1", Widget: "imgHero", Tag: "img", Detail: "an image with no accessible name", Count: 1},
		{Check: UIWcagName, Criterion: "4.1.2", Widget: "btnEdit", Tag: "button", Detail: "a button with no accessible name", Count: 12},
		{Check: UIWcagName, Criterion: "4.1.2, 3.3.2", Widget: "txtQty", Tag: "input", Detail: "a textbox with no accessible name", Count: 1},
		{Check: UIWcagLink, Criterion: "1.4.1", Widget: "lnkTerms", Tag: "a", Text: "terms", Detail: "told apart by colour only, at 1.20:1", Count: 1},
	}}
	menu := &UIWcag{Lang: "en-US", Headings: []int{1, 3}, Findings: []UIWcagFinding{
		{Check: UIWcagHeadingSkip, Criterion: "1.3.1", Widget: "hdrPizzas", Tag: "h3", Detail: "h1 is followed by h3", Count: 1},
	}}
	clean := &UIWcag{Lang: "en-US", Headings: []int{1}}
	page := func(name, url string, w *UIWcag) UIPage {
		return UIPage{Name: name, URL: url, Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 3, Passed: 3}, Wcag: w}
	}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{
		page("Shop.Home", "/", home), page("Shop.Menu", "/p/menu", menu), page("Shop.Track", "/p/track", clean),
		{Name: "Shop.Edit", Status: UIPageNotChecked, Reason: "needs a parameter"},
	}}
	ann := &Annotations{Items: map[string]Note{"wcag:Shop.Home:link:lnkTerms": {Status: "accepted", Note: "underlined on hover"}}}
	doc, out := renderUIMarkdown(t, d, ann)

	var stat Stat
	for _, s := range doc.Stats {
		if s.Label == "WCAG failures, open" {
			stat = s
		}
	}
	// Three open failures (the image, the button, the field); the link is accepted; the
	// heading skip is a warning, not a failure, so the menu page has none.
	if stat.Value != "3" || stat.Status != "bad" || !strings.Contains(stat.Note, "1 warning") || !strings.Contains(stat.Note, "none on 2 of 3 pages") {
		t.Errorf("WCAG stat: %+v", stat)
	}
	var sec Section
	for _, s := range doc.Sections {
		if s.ID == "wcag" {
			sec = s
		}
	}
	if sec.Title == "" {
		t.Fatalf("no WCAG section")
	}
	for _, want := range []string{
		"## WCAG beyond contrast", "`wcag:Shop.Home:name:btnEdit`", "(12×)", "1.4.1",
		"accepted: underlined on hover", "`wcag:Shop.Menu:heading-skip:hdrPizzas`",
		"No automatic WCAG failure was found on 2 of 3 pages", "never that a page is accessible",
		"focus order", // named under not covered
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	// The coverage table: a criterion fails on the pages with an open failure
	// under it; an accepted finding and a warning fail nothing.
	for _, row := range []string{
		"| 1.1.1 Non-text content | images with no name | Shop.Home",
		"| 4.1.2 Name, role, value | buttons, links and form controls with no name | Shop.Home",
		"| 3.3.2 Labels or instructions | form controls with no name | Shop.Home",
		"| 1.4.1 Use of colour | links in running text told apart by colour only | none |",
		"| 3.1.1 Language of page | `<html lang>` | none |",
		"| 1.3.1 Info and relationships | heading structure (warnings) | warnings only |",
	} {
		if !strings.Contains(out, row) {
			t.Errorf("the coverage table has no row %q", row)
		}
	}
	if strings.Contains(strings.ToLower(out), "is accessible") && !strings.Contains(out, "never that a page is accessible") {
		t.Errorf("a clean result read as accessible")
	}
}

// A report from before the WCAG walk has no tile and no section.
func TestRenderUI_WithoutWcagSaysNothingAboutIt(t *testing.T) {
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{{Name: "Shop.Home", URL: "/", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}}}}
	doc, _ := renderUIMarkdown(t, d, nil)
	for _, s := range doc.Sections {
		if s.ID == "wcag" {
			t.Errorf("a WCAG section without a WCAG run")
		}
	}
	for _, s := range doc.Stats {
		if strings.HasPrefix(s.Label, "WCAG") {
			t.Errorf("a WCAG tile without a WCAG run")
		}
	}
}

// When every page walked fails, the section says so rather than "none on 0".
func TestRenderUI_WcagEveryPageFails(t *testing.T) {
	w := &UIWcag{Lang: "", Findings: []UIWcagFinding{{Check: UIWcagLang, Criterion: "3.1.1", Widget: "html", Detail: "no language", Count: 1}}}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{
		{Name: "Shop.Home", URL: "/", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}, Wcag: w},
		{Name: "Shop.Menu", URL: "/p/menu", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}, Wcag: w},
	}}
	doc, out := renderUIMarkdown(t, d, nil)
	if !strings.Contains(out, "Each of the 2 pages walked has at least one automatic WCAG failure") || strings.Contains(out, "0 of 2") {
		t.Errorf("every page failing:\n%s", out)
	}
	for _, s := range doc.Stats {
		if s.Label == "WCAG failures, open" && (s.Value != "2" || strings.Contains(s.Note, "none on")) {
			t.Errorf("WCAG stat: %+v", s)
		}
	}
}

// A walk that failed on a page says so; the page is not counted clean.
func TestRenderUI_WcagWalkError(t *testing.T) {
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{
		{Name: "Shop.Home", URL: "/", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}, Wcag: &UIWcag{Error: "boom"}},
	}}
	_, out := renderUIMarkdown(t, d, nil)
	if !strings.Contains(out, "boom") || strings.Contains(out, "No automatic WCAG failure was found on 1 of 1") {
		t.Errorf("a failed walk: %s", out)
	}
}

// The focus checks: a failure under 2.4.7 and 2.4.11, a faint ring as a
// warning under 1.4.11, and a walk that stopped short or failed, said so.
func TestRenderUI_WcagFocus(t *testing.T) {
	home := &UIWcag{Lang: "en", Headings: []int{1}, FocusWalked: true, FocusStopped: "stopped after 120 controls", Findings: []UIWcagFinding{
		{Check: UIWcagFocus, Criterion: "2.4.7", Widget: "grepInput", Tag: "input", Detail: "nothing on screen changes when it takes focus", Count: 1},
		{Check: UIWcagFocusFaint, Criterion: "1.4.11", Widget: "btnSave", Tag: "button", Detail: "its focus indicator reaches 3:1 on 0 px", Count: 3},
		{Check: UIWcagFocusHidden, Criterion: "2.4.11", Widget: "btnUnder", Tag: "button", Detail: "covered entirely by headerBar when it has focus", Count: 1},
	}}
	menu := &UIWcag{Lang: "en", Headings: []int{1}, FocusError: "Target closed"}
	page := func(name, url string, w *UIWcag) UIPage {
		return UIPage{Name: name, URL: url, Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}, Wcag: w}
	}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{page("Shop.Home", "/", home), page("Shop.Menu", "/p/menu", menu)}}
	doc, out := renderUIMarkdown(t, d, nil)
	for _, s := range doc.Stats {
		if s.Label == "WCAG failures, open" && (s.Value != "2" || !strings.Contains(s.Note, "1 warning")) {
			t.Errorf("WCAG stat: %+v", s)
		}
	}
	for _, want := range []string{
		"`wcag:Shop.Home:focus:grepInput`", "`wcag:Shop.Home:focus-faint:btnSave`", "`wcag:Shop.Home:focus-hidden:btnUnder`",
		"| 2.4.7 Focus visible | controls whose focus changes nothing on screen | Shop.Home",
		"| 2.4.11 Focus not obscured (minimum) | focused controls covered entirely | Shop.Home",
		"| 1.4.11 Non-text contrast | field boundaries and focus indicators under 3:1 (warnings) | warnings only |",
		"Tabbing stopped short on: Shop.Home",
		"Shop.Menu (tabbing through it): Target closed",
		"the focus order;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
}

// A run without the tabbing has no focus rows, and says focus was not
// checked.
func TestRenderUI_WcagWithoutFocus(t *testing.T) {
	w := &UIWcag{Lang: "en", Headings: []int{1}}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{{Name: "Shop.Home", URL: "/", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}, Wcag: w}}}
	_, out := renderUIMarkdown(t, d, nil)
	if strings.Contains(out, "| 2.4.7 Focus visible") || strings.Contains(out, "| 2.4.11 Focus") || !strings.Contains(out, "focus (the page was not tabbed through)") ||
		!strings.Contains(out, "| 1.4.11 Non-text contrast | field boundaries under 3:1 (warnings) | warnings only |") {
		t.Errorf("without the focus walk:\n%s", out)
	}
}

// A faint field boundary is a warning: listed with its fix and key, counted
// in the warnings and not in the failures.
func TestRenderUI_WcagBoundary(t *testing.T) {
	w := &UIWcag{Lang: "en", Headings: []int{1}, Findings: []UIWcagFinding{
		{Check: UIWcagBoundary, Criterion: "1.4.11", Widget: "txtNumber", Tag: "input", Detail: "its border and fill reach 1.40:1 against what is behind it at best", Count: 2},
	}}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{{Name: "Shop.Track", URL: "/p/track", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}, Wcag: w}}}
	doc, out := renderUIMarkdown(t, d, nil)
	found := false
	for _, s := range doc.Stats {
		if s.Label == "WCAG failures, open" {
			found = true
			if s.Value != "0" || !strings.Contains(s.Note, "1 warning") {
				t.Errorf("WCAG stat: %+v", s)
			}
		}
	}
	if !found {
		t.Errorf("no WCAG stat: %+v", doc.Stats)
	}
	for _, want := range []string{"`wcag:Shop.Track:boundary:txtNumber`", "field boundary faint", "1.40:1", "3:1 against the background"} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	if strings.Contains(out, "the contrast of a field's or button's boundary") {
		t.Errorf("a field's boundary is checked now; the not-covered text still says it is not")
	}
}

// Reflow and text spacing are failures with their criteria, fixes and keys;
// their coverage rows appear only when a page was checked for them, and a
// failed run says so.
func TestRenderUI_WcagLayoutCriteria(t *testing.T) {
	home := &UIWcag{Lang: "en", Headings: []int{1}, Findings: []UIWcagFinding{
		{Check: UIWcagReflow, Criterion: "1.4.10", Widget: "ctnWide", Tag: "div", Detail: "the page scrolls sideways at 320 px: 600 px wide in a 320 px window", Count: 1},
		{Check: UIWcagSpacing, Criterion: "1.4.12", Widget: "bannerLong", Text: "Payments are simulated", Detail: "fits at the default spacing; with WCAG's text-spacing overrides it is cut off by 'bannerTxt' (at 768 px)", Count: 1},
	}}
	home.Checked.Reflow, home.Checked.Spacing = 1, 3
	menu := &UIWcag{Lang: "en", Headings: []int{1}, LayoutError: "Target closed"}
	page := func(name, url string, w *UIWcag) UIPage {
		return UIPage{Name: name, URL: url, Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 1, Passed: 1}, Wcag: w}
	}
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{page("Shop.Home", "/", home), page("Shop.Menu", "/p/menu", menu)}}
	doc, out := renderUIMarkdown(t, d, nil)
	for _, s := range doc.Stats {
		if s.Label == "WCAG failures, open" && s.Value != "2" {
			t.Errorf("WCAG stat: %+v", s)
		}
	}
	for _, want := range []string{
		"`wcag:Shop.Home:reflow:ctnWide`", "`wcag:Shop.Home:spacing:bannerLong`",
		"| 1.4.10 Reflow | pages that scroll sideways at 320 px | Shop.Home",
		"| 1.4.12 Text spacing | text cut off or painted over once WCAG's text-spacing overrides are set | Shop.Home",
		"Shop.Menu (reflow and text spacing): Target closed",
		"Remove the fixed width", "no reflow at 320 px", "lost at wider text spacing",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}

	// A run from before these checks claims nothing for them.
	old := &UIWcag{Lang: "en", Headings: []int{1}}
	_, out = renderUIMarkdown(t, UIData{Modes: []string{"light"}, Pages: []UIPage{page("Shop.Home", "/", old)}}, nil)
	if strings.Contains(out, "| 1.4.10 Reflow") || strings.Contains(out, "| 1.4.12 Text spacing") {
		t.Errorf("a run without the layout criteria lists them as checked:\n%s", out)
	}
}
