// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"sort"
	"strings"
)

// The `report ui` kind (docs/11-proposals/PROPOSAL_report_ui.md,
// ako/mxcli#2808). This first slice is the contrast check in light mode: every
// page the app can open by URL is loaded in the running app, and every visible
// text run is measured against WCAG AA with the contrast walk in
// cmd/mxcli/docker/uiprobe/contrast.js. A page that cannot be opened by URL is
// listed as not checked, with why — never as passed.

// UIData is what `report ui` collected.
type UIData struct {
	BaseURL string `json:"baseUrl"`
	// SignedInAs is who the pages were loaded as; empty for anonymous.
	SignedInAs string `json:"signedInAs,omitempty"`
	// Mode is the colour mode the pages were rendered in.
	Mode  string   `json:"mode"`
	Pages []UIPage `json:"pages"`
}

// Page statuses.
const (
	UIPageChecked    = "checked"     // loaded and measured
	UIPageNotChecked = "not checked" // not loaded: Reason says why
	UIPageFailed     = "failed"      // loaded, but not measurable: Reason says why
)

// UIPage is one page of the app and what happened to it.
type UIPage struct {
	// Name is the page's qualified name; for the home page (Home), the page
	// the navigation opens, "" when it is a microflow or unknown.
	Name   string `json:"name"`
	Home   bool   `json:"home,omitempty"` // loaded at the app root, "/"
	URL    string `json:"url,omitempty"`  // path relative to the app root
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`

	Checked   int              `json:"checked"` // visible text runs examined
	Passed    int              `json:"passed"`
	Failures  []UIContrast     `json:"failures,omitempty"`
	Failed    int              `json:"failed"` // may exceed len(Failures): the probe caps the list
	Undecided []UIContrastText `json:"undecided,omitempty"`
	// UndecidedCount may exceed len(Undecided) for the same reason.
	UndecidedCount int            `json:"undecidedCount"`
	Skipped        map[string]int `json:"skipped,omitempty"`
}

// UIContrastText names one text run: the widget it is in (the nearest
// mx-name-* class), its element and the start of its text.
type UIContrastText struct {
	Widget string   `json:"widget"`
	Tag    string   `json:"tag"`
	Text   string   `json:"text"`
	Why    []string `json:"why,omitempty"`
}

// UIContrast is a text run below the AA ratio for its size.
type UIContrast struct {
	UIContrastText
	Ratio    float64 `json:"ratio"`
	Need     float64 `json:"need"`
	Large    bool    `json:"large"`
	Icon     bool    `json:"icon,omitempty"` // an icon font glyph: WCAG 1.4.11, 3:1
	FG       string  `json:"fg"`
	Ground   string  `json:"ground"`
	Gradient bool    `json:"gradient"`
	Px       float64 `json:"px"`
	Weight   int     `json:"weight"`
}

// UIPagePlan lists the app's pages and decides which can be checked: a page
// with a URL and no parameters is loaded at /p/<url>; one that needs a
// parameter, or has no URL, cannot be opened on its own and is listed as not
// checked. The home page is always first, loaded at "/", named after the web
// navigation's home page when that is a page; it is not listed again. Pages
// excluded from the project are left out.
func UIPagePlan(q Querier) ([]UIPage, error) {
	ps, err := rows(q, `SELECT QualifiedName, COALESCE(URL, '') AS URL, COALESCE(ParameterCount, 0) AS P
		FROM pages_data WHERE COALESCE(Excluded, 0) = 0 ORDER BY QualifiedName`)
	if err != nil {
		return nil, err
	}
	home := ""
	if nav, err := rows(q, `SELECT COALESCE(HomePage, '') AS H, COALESCE(HomePageType, '') AS T
		FROM navigation_profiles_data WHERE COALESCE(IsNative, 0) = 0 ORDER BY ProfileName`); err == nil {
		for _, n := range nav {
			if n["H"] != "" && !strings.Contains(strings.ToLower(n["T"]), "microflow") {
				home = n["H"]
				break
			}
		}
	}
	plan := []UIPage{{Name: home, Home: true, URL: "/", Status: UIPageChecked}}
	for _, p := range ps {
		if home != "" && p["QualifiedName"] == home {
			continue
		}
		pg := UIPage{Name: p["QualifiedName"]}
		switch {
		case atoi(p["P"]) > 0:
			pg.Status, pg.Reason = UIPageNotChecked, "needs a page parameter, so it cannot be opened on its own"
		case strings.TrimSpace(p["URL"]) == "":
			pg.Status, pg.Reason = UIPageNotChecked, "has no URL; it is reached only through navigation or another page"
		default:
			pg.Status = UIPageChecked
			pg.URL = "/p/" + strings.TrimPrefix(strings.TrimSpace(p["URL"]), "/")
		}
		plan = append(plan, pg)
	}
	return plan, nil
}

// UIMethod and UILimits are the page's method and limits sections.
var UIMethod = []string{
	"Each page that can be opened by URL is loaded in the running app, in one browser session, and measured once it has settled: no request to the app open for half a second, no progress indicator, and its text unchanged (the same wait as `mxcli playwright check`).",
	"Every visible text run is measured against WCAG 2.x AA: 4.5:1, or 3:1 for large text (at least 24 px, or 18.66 px bold). A glyph of an icon font (Material Icons or Symbols, Glyphicons, Font Awesome, Atlas) is non-text and needs 3:1 (WCAG 1.4.11).",
	"The whole page is measured, not only what fits the window: text below the fold of a scrolling area counts.",
	"The text colour and the background are taken as the browser paints them: the element's ancestors are composited in order, including partly transparent backgrounds and `opacity`, which is applied to the whole group as the browser does. Backgrounds hidden under an opaque one do not count.",
	"A gradient behind text is decided from its colour stops: every combination of stops and the midpoints between them is tried, and the worst ratio is reported.",
	"The calculation matches axe-core's colour-contrast rule to two decimals on every text run axe decides (measured on two Mendix 11.16 apps before this report was built); unlike axe, it also decides text over gradients.",
}

var UILimits = []string{
	"Light mode only. Dark mode, colours outside the theme palette and layout checks are later parts of this report (docs/11-proposals/PROPOSAL_report_ui.md).",
	"Pages that need a parameter, or have no URL, are listed as not checked: they are opened from other pages, and this report does not click through the app.",
	"Text over an image (`url()`), a conic gradient, a CSS filter or a blend mode is listed as not decided, never as passed.",
	"Not measured: hidden text, text clipped entirely out of view by a box that does not scroll (a collapsed menu, a carousel's other slides), and inactive controls, which WCAG exempts. Mendix marks an inactive link with the `disabled` class, which counts.",
	"Placeholder text and the text inside input fields are not text runs and are not measured yet. Neither are icons, borders or focus rings (WCAG's 3:1 for non-text contrast).",
	"A translucent sticky header is measured with the page scrolled to the top; what scrolls under it later can change its ground.",
	"Each page is measured as one role sees it with the data it has now: a list that is empty in this database is not measured with rows.",
}

// RenderUI renders the report.
func RenderUI(env *Envelope, ann *Annotations) (Doc, error) {
	var d UIData
	if err := env.Decode(&d); err != nil {
		return Doc{}, err
	}
	var checked, notChecked, failedPages, texts, fails, open, undecided, pagesWithFails int
	for _, p := range d.Pages {
		switch p.Status {
		case UIPageChecked:
			checked++
		case UIPageNotChecked:
			notChecked++
		case UIPageFailed:
			failedPages++
		}
		texts += p.Checked
		fails += p.Failed
		undecided += p.UndecidedCount
		if p.Failed > 0 {
			pagesWithFails++
		}
		for _, f := range p.Failures {
			if !uiAccepted(ann, uiKey(p, f.Widget)) {
				open++
			}
		}
		// Failures past the probe's cap carry no widget, so they cannot have
		// been accepted.
		open += p.Failed - len(p.Failures)
	}

	who := "anonymously"
	if d.SignedInAs != "" {
		who = "as " + d.SignedInAs
	}
	doc := Doc{Title: "UI quality", Subtitle: "Text contrast in the running app"}
	doc.Lede = fmt.Sprintf("%s of %s measured %s in %s mode: %s below WCAG AA on %s, %s.",
		count(checked, "page", "pages"), count(len(d.Pages), "page", "pages"), who, nonEmpty(d.Mode, "light"),
		count(fails, "text run", "text runs"), count(pagesWithFails, "page", "pages"),
		count(undecided, "text run not decided", "text runs not decided"))
	doc.Stats = []Stat{
		{Label: "pages measured", Value: fmt.Sprint(checked), Note: fmt.Sprintf("of %d; %d not checked, %d failed to load", len(d.Pages), notChecked, failedPages),
			Status: statusIf(false, failedPages > 0)},
		{Label: "text runs measured", Value: fmt.Sprint(texts)},
		{Label: "below AA, open", Value: fmt.Sprint(open), Note: fmt.Sprintf("of %d below AA", fails), Status: statusIf(open > 0, false)},
		{Label: "not decided", Value: fmt.Sprint(undecided), Note: "text over an image, a filter or a blend mode", Status: statusIf(false, undecided > 0)},
	}

	doc.Sections = append(doc.Sections, uiFailureSection(d, ann), uiUndecidedSection(d), uiPagesSection(d))
	return Frame(env, ann, doc), nil
}

func uiPageLabel(p UIPage) string {
	switch {
	case p.Home && p.Name != "":
		return "`" + p.Name + "` (home page, `/`)"
	case p.Home:
		return "home page (`/`)"
	}
	return "`" + p.Name + "`"
}

// uiGroupLabel is the page as a table's group header, which is plain text.
func uiGroupLabel(p UIPage) string {
	return strings.ReplaceAll(uiPageLabel(p), "`", "")
}

// uiKey is the annotation key of a failure: contrast:<page>:<widget>, the page
// being "home" for the root when its name is not known.
func uiKey(p UIPage, widget string) string {
	return "contrast:" + nonEmpty(p.Name, "home") + ":" + nonEmpty(widget, "?")
}

// uiAccepted reports an annotation that accepts or fixes a finding.
func uiAccepted(ann *Annotations, key string) bool {
	n, ok := ann.Peek(key)
	if !ok {
		return false
	}
	switch strings.ToLower(n.Status) {
	case "accepted", "fixed", "wontfix", "ok":
		return true
	}
	return false
}

func uiFailureSection(d UIData, ann *Annotations) Section {
	s := Section{ID: "contrast", Title: "Text below WCAG AA",
		Intro: "Each row is one text run, named by the widget it is in. The colours are as painted, after transparency and opacity. Fix it in the theme, not on the widget: a colour set inline stays wrong in the other colour mode (lint rule DESIGN002)."}
	t := Table{Columns: []string{"Widget", "Text", "Ratio", "Needs", "Text colour", "Background", "Status"}}
	more := 0
	for _, p := range d.Pages {
		fs := append([]UIContrast(nil), p.Failures...)
		sort.SliceStable(fs, func(i, j int) bool { return fs[i].Ratio < fs[j].Ratio })
		for _, f := range fs {
			key := uiKey(p, f.Widget)
			status := "open"
			if n, ok := ann.Get(key); ok {
				status = joinNote(nonEmpty(n.Status, "open"), n.Note, "")
			}
			need := fmt.Sprintf("%.1f:1", f.Need)
			text := f.Text
			switch {
			case f.Icon:
				// The text of an icon glyph is its ligature name, not what
				// the user reads.
				need += " (icon)"
				text = "icon `" + f.Text + "`"
			case f.Large:
				need += " (large)"
			}
			ground := "`" + f.Ground + "`"
			if f.Gradient {
				ground += " (worst point of a gradient)"
			}
			t.Rows = append(t.Rows, []string{"`" + nonEmpty(f.Widget, f.Tag) + "`", text, fmt.Sprintf("%.2f:1", f.Ratio), need,
				"`" + f.FG + "`", ground, status + " · `" + key + "`"})
			cls := "bad"
			if uiAccepted(ann, key) {
				cls = "ok"
			}
			t.Classes = append(t.Classes, []string{"", "", cls, "", "", "", ""})
			t.Groups = append(t.Groups, uiGroupLabel(p))
		}
		more += p.Failed - len(p.Failures)
	}
	if len(t.Rows) == 0 {
		s.Blocks = []Block{Para{Text: "No measured text is below WCAG AA."}}
		return s
	}
	s.Blocks = []Block{t}
	if more > 0 {
		s.Blocks = append(s.Blocks, Callout{Kind: "warn", Text: fmt.Sprintf("%d more text run(s) below AA are counted but not listed: the probe lists at most 200 per page.", more)})
	}
	return s
}

func uiUndecidedSection(d UIData) Section {
	s := Section{ID: "undecided", Title: "Text not decided",
		Intro: "The background behind these text runs is an image, or is changed by a filter or a blend mode, so its colour cannot be read from the page. Check them by eye, or give the text a solid background."}
	t := Table{Columns: []string{"Widget", "Text", "Why"}}
	for _, p := range d.Pages {
		for _, u := range p.Undecided {
			t.Rows = append(t.Rows, []string{"`" + nonEmpty(u.Widget, u.Tag) + "`", u.Text, strings.Join(u.Why, ", ")})
			t.Groups = append(t.Groups, uiGroupLabel(p))
		}
	}
	if len(t.Rows) == 0 {
		s.Blocks = []Block{Para{Text: "Every measured text run was decided."}}
		return s
	}
	s.Blocks = []Block{t}
	return s
}

func uiPagesSection(d UIData) Section {
	s := Section{ID: "pages", Title: "Pages",
		Intro: "Every page in the app. Not checked is not passed: a page that needs a parameter, or has no URL, is reached from another page, and its text has not been measured."}
	t := Table{Columns: []string{"Page", "URL", "Status", "Text runs", "Below AA", "Not decided"}}
	for _, p := range d.Pages {
		status := p.Status
		if p.Reason != "" {
			status += ": " + p.Reason
		}
		cls := ""
		switch {
		case p.Status == UIPageFailed:
			cls = "bad"
		case p.Status == UIPageNotChecked:
			cls = "warn"
		case p.Failed > 0:
			cls = "bad"
		default:
			cls = "ok"
		}
		cells := []string{uiPageLabel(p), "", status, "", "", ""}
		if p.URL != "" {
			cells[1] = "`" + p.URL + "`"
		}
		if p.Status == UIPageChecked {
			cells[3], cells[4], cells[5] = fmt.Sprint(p.Checked), fmt.Sprint(p.Failed), fmt.Sprint(p.UndecidedCount)
		}
		t.Rows = append(t.Rows, cells)
		t.Classes = append(t.Classes, []string{"", "", cls, "", "", ""})
	}
	s.Blocks = []Block{t}
	return s
}
