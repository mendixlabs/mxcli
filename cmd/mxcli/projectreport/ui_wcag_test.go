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
	if stat.Value != "3" || stat.Status != "bad" || !strings.Contains(stat.Note, "1 heading warning") || !strings.Contains(stat.Note, "none on 2 of 3 pages") {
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
