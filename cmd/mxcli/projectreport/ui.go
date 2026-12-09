// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"sort"
	"strings"
)

// The `report ui` kind (docs/11-proposals/PROPOSAL_report_ui.md,
// ako/mxcli#2808): every page the app can open by URL is loaded in the running
// app, and every visible text run is measured against WCAG AA with the
// contrast walk in cmd/mxcli/docker/uiprobe/contrast.js, in light mode and then
// in dark mode on the same loaded page. A colour that does not follow the mode
// is a finding of its own; a theme with no dark mode is said to have none. A
// page that cannot be opened by URL is listed as not checked, with why — never
// as passed.

// UIData is what `report ui` collected.
type UIData struct {
	BaseURL string `json:"baseUrl"`
	// SignedInAs is who the pages were loaded as; empty for anonymous.
	SignedInAs string `json:"signedInAs,omitempty"`
	// Modes are the colour modes measured: light, and dark unless the run was
	// light only. Empty reads as light (a report from before dark mode).
	Modes []string `json:"modes,omitempty"`
	Pages []UIPage `json:"pages"`
	// Mask is the selectors painted over in the page screenshots (--mask).
	Mask []string `json:"mask,omitempty"`
	// Baseline is this run against an earlier one (--baseline).
	Baseline *UIBaseline `json:"baseline,omitempty"`
	// ScoreWeights is each score part's weight (--score-weights): a part not
	// named weighs 1, and 0 is off. Nil is equal weights.
	ScoreWeights map[string]float64 `json:"scoreWeights,omitempty"`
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
	// Via is where a page with no URL to load was measured: the journey and
	// step that had it open (`--journeys-cmd`), or the widget and page that
	// opened it as a pop-up (`--dialogs`).
	Via string `json:"via,omitempty"`

	// The light-mode result, inline in the JSON.
	UIModeResult
	// Dark is the same page switched to dark mode, when that was measured.
	Dark *UIModeResult `json:"dark,omitempty"`
	// Layout is the page's layout at each viewport width, in light mode.
	Layout *UILayout `json:"layout,omitempty"`
	// Stretched is what the layout walk found only with the page's text 40%
	// longer (`--stretch-text`): a prediction, listed apart from Layout.
	Stretched *UILayout `json:"stretched,omitempty"`
	// Columns is the column balance of the page's tables at each width.
	Columns *UIColumns `json:"columns,omitempty"`
	// Score is what the score walk measured, in light mode at the probe's
	// window; the parts are scored when the report is rendered.
	Score *UIScoreMeasures `json:"score,omitempty"`
	// Wcag is what the WCAG walk read beyond contrast, in light mode.
	Wcag *UIWcag `json:"wcag,omitempty"`
	// Advisory is the advisory measures of the page's first screen.
	Advisory *UIAdvisory `json:"advisory,omitempty"`
	// Evidence is the screenshot crops of the page's findings, failures
	// first; EvidenceSkipped the findings past --evidence, EvidenceError why
	// the crops failed.
	Evidence        []UIShot `json:"evidence,omitempty"`
	EvidenceSkipped int      `json:"evidenceSkipped,omitempty"`
	EvidenceError   string   `json:"evidenceError,omitempty"`
	// Load is how the page loaded, read before the walks.
	Load *UILoad `json:"load,omitempty"`
	// Shot is the page's screenshot file, relative to the folder --snapshot
	// wrote; set only in that folder's ui.json.
	Shot string `json:"shot,omitempty"`
}

// UIShot is one crop: the finding's annotation key, the mode and width it was
// taken at, and the PNG, base64. It is evidence for the finding, never the
// finding.
type UIShot struct {
	Key   string `json:"key"`
	Mode  string `json:"mode"`
	Width int    `json:"width"`
	PNG   string `json:"png"`
}

// uiEvidence is the gallery of the crops whose key starts with one of
// prefixes, in page order; ok is false when there are none.
func uiEvidence(d UIData, prefixes ...string) (g Gallery, ok bool) {
	g.Caption = "Screenshots, the finding boxed in magenta:"
	for _, p := range d.Pages {
		for _, sh := range p.Evidence {
			for _, pre := range prefixes {
				if strings.HasPrefix(sh.Key, pre) && sh.PNG != "" {
					g.Shots = append(g.Shots, Shot{Src: "data:image/png;base64," + sh.PNG,
						Caption: fmt.Sprintf("`%s` · %s, %d px", sh.Key, sh.Mode, sh.Width), Alt: "screenshot of " + sh.Key})
					break
				}
			}
		}
	}
	return g, len(g.Shots) > 0
}

// withEvidence appends the gallery of the section's crops, when there are any.
func withEvidence(s Section, d UIData, prefixes ...string) Section {
	if g, ok := uiEvidence(d, prefixes...); ok {
		s.Blocks = append(s.Blocks, g)
	}
	return s
}

// UIModeResult is what one colour mode of a page measured.
type UIModeResult struct {
	Checked   int              `json:"checked"` // visible text runs examined
	Passed    int              `json:"passed"`
	Failures  []UIContrast     `json:"failures,omitempty"`
	Failed    int              `json:"failed"` // may exceed len(Failures): the probe caps the list
	Undecided []UIContrastText `json:"undecided,omitempty"`
	// UndecidedCount may exceed len(Undecided) for the same reason.
	UndecidedCount int            `json:"undecidedCount"`
	Skipped        map[string]int `json:"skipped,omitempty"`
	// Changed counts the text runs whose colours differ from light mode, in
	// the dark result: 0 on every page means the theme has no dark mode.
	Changed int `json:"changed,omitempty"`
	// HardCoded lists the text runs one of whose colours did not follow the
	// mode, in the dark result; HardCodedCount may exceed it (the probe caps).
	HardCoded      []UIHardCoded `json:"hardCoded,omitempty"`
	HardCodedCount int           `json:"hardCodedCount,omitempty"`
	// Palette compares the page's colours with the theme's tokens.
	Palette *UIPalette `json:"palette,omitempty"`
	// PaletteError is why the palette walk could not be read on this page.
	PaletteError string `json:"paletteError,omitempty"`
}

// UIHardCoded is a text run whose text colour stayed put while its background
// changed with the mode (Stayed "text"), or the other way round ("background").
type UIHardCoded struct {
	UIContrastText
	Stayed      string  `json:"stayed"`
	LightFG     string  `json:"lightFg"`
	LightGround string  `json:"lightGround"`
	DarkFG      string  `json:"darkFg"`
	DarkGround  string  `json:"darkGround"`
	Ratio       float64 `json:"ratio"` // in dark mode
	Need        float64 `json:"need"`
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
	"A page that needs a parameter, or has no URL, is measured where a journey opens it (`--journeys-cmd`): the journey's step logger hands the probe the Playwright page it holds, and once that page has settled the same walks run on it as it stands, with the data the journey put there. Each page is measured once, where it is first opened; a page the probe also opened by URL keeps that result. The walks that act on a page are left out for these pages — the focus walk (a control that loses focus can run an on-leave microflow) and `--stretch-text` — and so is the baseline screenshot; the window size, colour scheme, `theme-dark` and scroll position are put back before the journey goes on.",
	"Page load (`--load`): once a page has settled, before any walk touches it, the browser's own timing is read: time to first byte, first and largest contentful paint (with the widget that painted it), from the navigation entry and a buffered `PerformanceObserver`; when it was ready, the later of its last request and its last change of text; layout shift by the Core Web Vitals rule (the largest window of shifts under 1 s apart and at most 5 s long, shifts just after input left out), shared among the widgets that moved by their area; and its requests, runtime calls (`/xas/`), bytes transferred with the cache as the run left it, and weight (every response's encoded size). A page a journey reached counts only what happened since the journey probe's previous call, which every step makes, measured page or not: the step that opened it. A journey's first call has no previous one and counts from the document load.",
	"Each page is measured in light mode, then switched to dark mode where it stands — `prefers-color-scheme: dark` and `theme-dark` on `<html>`, with transitions stopped — and measured again: the same data in both modes, and no second sign-in. Each text run is compared with itself across the two modes. When no colour changes on any page, the theme has no dark mode, and the report says so instead of counting dark mode as passed.",
	"Every visible text run is measured against WCAG 2.x AA: 4.5:1, or 3:1 for large text (at least 24 px, or 18.66 px bold). A glyph of an icon font (Material Icons or Symbols, Glyphicons, Font Awesome, Atlas) is non-text and needs 3:1 (WCAG 1.4.11).",
	"The whole page is measured, not only what fits the window: text below the fold of a scrolling area counts.",
	"The text colour and the background are taken as the browser paints them: the element's ancestors are composited in order, including partly transparent backgrounds and `opacity`, which is applied to the whole group as the browser does. Backgrounds hidden under an opaque one do not count. Text in a fixed or absolutely positioned element is measured over what is painted under it on screen, not over the box it was written in; off screen, it is not decided.",
	"A gradient behind text is decided from its colour stops: every combination of stops and the midpoints between them is tried, and the worst ratio is reported.",
	"Layout: each page is resized in place to each width (a reflow, not a reload: the same data at every width) and its element boxes read. Text is cut off when part of it lies outside an ancestor that clips without scrolling and without an ellipsis; text entirely outside is hidden on purpose (a collapsed menu) and skipped. Vertically, text is measured by its font size, not its taller line box. Text spills when it runs past the nearest ancestor that draws a background or border; the page itself is not such a box. A bar fixed to the bottom overlaps a control only if it still covers it with the page scrolled to its end; one at the top, at the start. A target under 24×24 px is reported only when a 24 px circle on its centre meets another target (WCAG 2.5.8's spacing exception); links inside a sentence and controls the browser draws unstyled are exempt.",
	"Visual consistency: each page is scored in light mode, at the probe's window, from eight parts, each 0–100 and shown with what it measured: palette (the share of the painted area, on an 8 px grid, in a theme colour token), type scale (the share of text, by characters, on the theme's `--font-size-*` scale; without one, 6 sizes or fewer), typefaces (2 families, 3 weights or fewer), spacing (the share of margins, paddings and gaps on the `--spacing-*` scale; equal side margins are centring and not counted), alignment (per container of two or more blocks, the columns its children form over the lines their content starts, centres or ends on, edges within 1 px merged and a line 1–3 px from another counted again; a child spanning the container aligns with any line), line length (paragraphs — text that wraps, of 90 characters or more — at 45–75 characters a line), line height (paragraphs at 1.4 × their size or more) and density (text, images, controls and boxes that draw covering 30–60% of the first screen). A banded part scores 100 inside its band and falls linearly to 0 at twice its upper bound, or at zero. A part with nothing to measure is left out, not given full marks; the page score is the mean of the rest. Icon-font glyphs count as content, not text.",
	"WCAG beyond contrast: each page, in light mode, is read without being interacted with. Every visible button, link, form control and image must have an accessible name (1.1.1, 4.1.2, 3.3.2), computed from the common subset of the accessible-name algorithm: `aria-labelledby`, `aria-label`, a label (`for=` or wrapping), `alt`, the text inside (with `aria-hidden` parts left out), `title`, `placeholder`. An `<img alt=\"\">` without a role is decorative and skipped; the Image widget's `<img alt=\"\" role=\"img\">` is not, since the role cancels the decorative reading. `<html lang>` must be set (3.1.1). A link in running text with no underline, no border and the weight of the text around it must differ from that text by 3:1 (1.4.1). Headings are checked for one level 1 and no level skipped, as warnings: WCAG does not require headings (1.3.1). A text field, select or text area must show its boundary: the best of its border sides and its fill must reach 3:1 against the ancestors' background colours behind it, a warning when not (1.4.11). A bare field inside a box that draws the boundary (an icon beside it, a themed search bar) is measured by the box; a field over a background image is not decided; disabled and read-only fields are exempt. Reflow (1.4.10): the page is narrowed to 320 CSS px and must not scroll sideways; a table that scrolls in its own box is allowed. Text spacing (1.4.12): at each layout width the layout walk runs twice, without and with WCAG's overrides (line height 1.5, letter spacing 0.12 em, word spacing 0.16 em, 2 em after a paragraph); text cut off or painted over only with them is a failure. Then focus: the page is tabbed through from the top, until focus comes back to the first control or leaves the page. Each control that takes focus is captured focused and blurred, over its box and 16 px around it (a field's ring is often its wrapper's); no changed pixel is a failure (2.4.7), and a change that reaches 3:1 against what was there on fewer pixels than half a 1 px line around the control is a warning (1.4.11; half, because a ring at a fractional position is smoothed over several rows of pixels). A focused control none of five points across which is itself is covered (2.4.11).",
	"Column balance: at each layout width, every HTML table and ARIA grid (Data Grid 2) with two rows or more is read column by column, over its first 50 rows. A cell's width is its content box; its natural width that of a hidden clone beside it with nothing allowed to wrap or clip, so it has the same fonts; it is cut when it or anything in it ends in an ellipsis or a line clamp that hides text; its lines are the distinct line boxes of its text. A column is needy when half its rows or more are cut, or wrap to 3 lines or more; a sibling is idle when its widest value and its header (filters left out) need under half its width, and cutting it to that frees 24 px or more. A column with nothing in it (Data Grid 2's settings column) is neither. A needy column next to idle ones is listed with what giving it the freed width buys: the rows still cut, or the lines its values would take, each value's one-line width divided by the new width. The clones are removed before anything else runs.",
	"Longer text (`--stretch-text`): after the layout walk, at each width, every visible text node is made 40% longer, each word repeating its own letters (\"Name\" becomes \"NameNa\"), so it gains no place to break; text in an icon font, in SVG, scripts and styles, and input values are left alone. The layout walk runs before and after; a finding after whose check and widget were not found before is listed, with the text as it was. The text is put back before any other walk runs.",
	"Screenshots (`--evidence`, 8 per page by default, 0 for none): after every walk, each finding's widget is found on the page by its name (and within it, the text the finding quotes), scrolled into view, boxed in magenta and captured with 24 px around it, at most 720×400, in the mode and at the width the finding was made in. Failures come before warnings; the rest are counted. Text that fails in both modes and looks the same in both gets one crop. A screenshot is evidence for its finding and decides nothing.",
	"Advisory measures, beside the score and not part of it: each page's first screen (1280×720, light mode, unmasked) is screenshotted last. Colourfulness is Hasler & Süsstrunk's M = √(σrg² + σyb²) + 0.3·√(μrg² + μyb²) over every pixel (rg = R − G, yb = (R + G)/2 − B), named by their nearest band. Visual complexity is the leaf count of a quadtree: a block splits in four while its luminance's standard deviation is over 4 (of 255) and it is larger than 8 px. Content is every pixel that differs visibly (pixelmatch's threshold) from the commonest colour; balance is Ngo, Teo & Byrne's 1 − (|BMv| + |BMh|)/2, each axis's weights (pixels × distance from the centre line) differing over the larger, and symmetry the share of content whose mirror across the vertical centre line is content too.",
	"Baseline (`--snapshot`, `--baseline`): each page is screenshotted last, in light mode, 1280 px wide, every scrolling box at its start and the window made as tall as the tallest one's content (at most 6000 px), with `--mask` selectors painted grey. Pages are matched by URL. Two screenshots are compared as pixelmatch does: a pixel is changed when its colour moves more than 0.1 of the YIQ range, which antialiasing by the same browser does not reach; area one page has and the other not is changed. Changed pixels in touching 16 px cells are one region; the three largest per page are cropped before and after. The scores are recomputed from both runs' measures, so an annotation counts on both sides.",
	"Pop-ups (`--dialogs`): each pop-up page a measured page can open without running logic is opened from that page: the page is loaded afresh in light mode, settles, the button is clicked, and the dialog (`.mx-window.mx-window-active`) settles too. Every child of the body that does not hold the dialog or its underlay is hidden, so only the dialog is measured, in both modes, by the same walks except the focus walk and `--stretch-text`; its load is the click's. Each pop-up is opened once, from the first page in this list that can open it without a flow, else through one. Through a flow (`--dialog-flows`), the dialog's DOM does not name its page, so its header (its close button left out) must equal the page's title in the model, spaces collapsed; a title with a parameter is not compared. A flow that opens no dialog, or one with another title (a message, another branch), leaves the page not checked, with what opened.",
	"The calculation matches axe-core's colour-contrast rule to two decimals on every text run axe decides (measured on two Mendix 11.16 apps before this report was built); unlike axe, it also decides text over gradients.",
}

var UILimits = []string{
	"Dark mode is the theme's: `prefers-color-scheme: dark` and the `theme-dark` class, set on the loaded page. A dark mode switched by the app itself (a toggle that loads another stylesheet) is not reached.",
	"The visual consistency score is not a measure of beauty, and a number from one app says little about another. Parts have equal weights unless `--score-weights` sets them; the defaults and the bands are from typography practice and published studies, not calibrated against designers' ratings of Mendix apps. Dark mode and other widths are not scored; its trend is against a baseline (`--baseline`) only. The advisory measures read the first screen only, at one size, and their complexity is this report's quadtree rule: compare its counts between pages of one app, not with published figures.",
	"Layout is checked in light mode, at the widths given, with the data the database has now. Text that fits today breaks with longer data; a page measured with short test data has not been shown to fit production data. `--stretch-text` lengthens the text uniformly, which a translation does not: a word that grows more than 40% can still break where nothing was found, and a finding is keyed by check and widget, so a second text breaking in a widget that already broke is not listed again. Column balance reads HTML tables and ARIA grids (Data Grid 2), the first 50 rows of each; rows of cards in a list view or gallery are not tables to it. Its estimate of the lines saved divides each value's one-line width by the new width, which ignores where words break.",
	"Pop-ups (`--dialogs`) are found in the model's MDL: a button or link on a measured page, in a snippet it uses or in its layout's snippets, whose action only shows the page or creates an object and shows it. A create runs the entity's event handlers, as the tests and performance reports' journeys write data: run it against a dev or test app. A button that calls a microflow or nanoflow is clicked only with `--dialog-flows`, and only when the flow itself shows exactly one page, a pop-up: a page shown from a sub-flow, or one of two a flow can show, is not planned. The flow runs, and does whatever it does — data, other systems. A pop-up opened only by a flow that is not clicked stays not checked, with the button and the flag; one whose buttons are only on pages not measured, or on another pop-up, names them and why, as does one whose button's page failed. One whose button sits in the layout itself or appears only once data is there (a button in a data grid row with no rows) stays not checked too. An object a create button makes is never committed: the dialog is closed with Escape or its close button.",
	"Pages that need a parameter, or have no URL, are listed as not checked unless a journey opens them: they are opened from other pages, and this report does not click through the app itself. A page reached by a journey is measured with what that journey did before it and is not tabbed through. A page in a pop-up that a journey reached is measured as the whole document, the page behind it included, and requests still open from the journey's step when the probe starts are not waited for.",
	"WCAG beyond contrast covers eleven criteria in part, by what the page shows unprompted and as it is tabbed through. A name the algorithm subset cannot compute (CSS-generated content, a shadow root) reads as missing. Whether a name is meaningful, the focus order, keyboard use beyond Tab and anything in a dialog an action opens are not checked: a page with no finding has passed these checks, not WCAG. Text resized to 200 % (1.4.4) is not checked: the browser zooms the page, which is reflow at 640 px, and has no text-only zoom.",
	"A finding whose widget is not on the page by name, or has no size, has no screenshot; a page has the first `--evidence` of its findings, failures first. Screenshots are only in the HTML report (and the JSON, base64); Markdown says how many there are.",
	"A baseline comparison says what changed, never whether it is right. Data that differs between the runs (a counter, today's date, a generated id) reads as changed unless it is masked; the comparison is as stable as the database it ran on. The screenshot is one width in light mode, and content past 6000 px is cut off.",
	"Page load is measured on the machine the report runs on, one page after another in one browser: the timings rank pages, they do not predict production, where latency and bandwidth are not localhost's. The first page loads the client into an empty cache and is marked so; every later page is served the client from the cache, so its transfer is far below its weight. Paint timings are not read for a page a journey reached: a drawer or pop-up keeps the URL of the document under it, and LCP stops being reported at the first input. Interaction to Next Paint needs input this report does not give. A journey page counts its step's requests only while the browser keeps their timings: the probe raises the buffer to 2000 at its first call, and what a long journey dropped before that is not counted.",
	"Text over an image (`url()`), a conic gradient, a CSS filter or a blend mode is listed as not decided, never as passed.",
	"Not measured: hidden text, text clipped entirely out of view by a box that does not scroll (a collapsed menu, a carousel's other slides), and inactive controls, which WCAG exempts. Mendix marks an inactive link with the `disabled` class, which counts.",
	"Placeholder text and the text inside input fields are not text runs and are not measured yet. Borders are measured for text fields (their boundary) and focus rings (by the focus walk); the boundary of any other control, a button, a checkbox, a chart, is not.",
	"A translucent sticky header is measured with the page scrolled to the top; what scrolls under it later can change its ground.",
	"Each page is measured as one role sees it with the data it has now: a list that is empty in this database is not measured with rows.",
}

// uiMode is one colour mode of one page, as the render walks them.
type uiMode struct {
	name string // "light" or "dark"
	r    *UIModeResult
}

// uiModes returns the measured modes of a page, light first. Dark is left out
// when the theme has none: its walk repeats light's and would count every
// failure twice.
func uiModes(p UIPage, darkOn bool) []uiMode {
	ms := []uiMode{{"light", &p.UIModeResult}}
	if darkOn && p.Dark != nil {
		ms = append(ms, uiMode{"dark", p.Dark})
	}
	return ms
}

// uiDarkState says what dark mode came to: "measured", "none" (it was
// measured and no colour changed on any page: the theme has no dark mode) or
// "" (not measured).
func uiDarkState(d UIData) string {
	measured, changed := false, 0
	for _, p := range d.Pages {
		if p.Dark != nil {
			measured = true
			changed += p.Dark.Changed
		}
	}
	switch {
	case !measured:
		return ""
	case changed == 0:
		return "none"
	}
	return "measured"
}

// RenderUI renders the report.
func RenderUI(env *Envelope, ann *Annotations) (Doc, error) {
	var d UIData
	if err := env.Decode(&d); err != nil {
		return Doc{}, err
	}
	dark := uiDarkState(d)
	darkOn := dark == "measured"
	var checked, notChecked, failedPages, texts, fails, open, undecided, pagesWithFails, hard, hardOpen int
	failsBy := map[string]int{}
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
		undecided += p.UndecidedCount
		pageFails := 0
		for _, m := range uiModes(p, darkOn) {
			fails += m.r.Failed
			failsBy[m.name] += m.r.Failed
			pageFails += m.r.Failed
			for _, f := range m.r.Failures {
				if !uiAccepted(ann, uiKey(m.name, p, f.Widget)) {
					open++
				}
			}
			// Failures past the probe's cap carry no widget, so they cannot
			// have been accepted.
			open += m.r.Failed - len(m.r.Failures)
			if m.name == "dark" {
				hard += m.r.HardCodedCount
				hardOpen += m.r.HardCodedCount - len(m.r.HardCoded)
				for _, h := range m.r.HardCoded {
					if !uiAccepted(ann, uiHardKey(p, h.Widget)) {
						hardOpen++
					}
				}
			}
		}
		if pageFails > 0 {
			pagesWithFails++
		}
	}

	who := "anonymously"
	if d.SignedInAs != "" {
		who = "as " + d.SignedInAs
	}
	modes := "light mode"
	switch dark {
	case "measured":
		modes = "light and dark mode"
	case "none":
		modes = "light mode (the theme has no dark mode)"
	}
	doc := Doc{Title: "UI quality", Subtitle: "Contrast, dark mode, palette, layout, WCAG beyond contrast and visual consistency in the running app"}
	doc.Lede = fmt.Sprintf("%s of %s measured %s in %s: %s below WCAG AA on %s, %s.",
		count(checked, "page", "pages"), count(len(d.Pages), "page", "pages"), who, modes,
		count(fails, "text run", "text runs"), count(pagesWithFails, "page", "pages"),
		count(undecided, "text run not decided", "text runs not decided"))
	failNote := fmt.Sprintf("of %d below AA", fails)
	if darkOn {
		failNote = fmt.Sprintf("of %d below AA: %d in light mode, %d in dark", fails, failsBy["light"], failsBy["dark"])
	}
	doc.Stats = []Stat{
		{Label: "pages measured", Value: fmt.Sprint(checked), Note: fmt.Sprintf("of %d; %d not checked, %d failed to load", len(d.Pages), notChecked, failedPages),
			Status: statusIf(false, failedPages > 0)},
		{Label: "text runs measured", Value: fmt.Sprint(texts)},
		{Label: "below AA, open", Value: fmt.Sprint(open), Note: failNote, Status: statusIf(open > 0, false)},
	}
	switch dark {
	case "measured":
		doc.Stats = append(doc.Stats, Stat{Label: "not following dark mode, open", Value: fmt.Sprint(hardOpen),
			Note: fmt.Sprintf("of %d: a colour that stays put while the other changes", hard), Status: statusIf(false, hardOpen > 0)})
	case "none":
		doc.Stats = append(doc.Stats, Stat{Label: "dark mode", Value: "none", Note: "no colour changed when the page was switched to dark", Status: "warn"})
	}
	palState := uiPaletteState(d)
	var palSec Section
	if palState != "" {
		var palOpen, palTotal int
		palSec, palOpen, palTotal = uiPaletteSection(d, ann, darkOn, palState)
		if palState == "measured" {
			tokens := 0
			for _, p := range d.Pages {
				if p.Palette != nil && p.Palette.Tokens > tokens {
					tokens = p.Palette.Tokens
				}
			}
			doc.Stats = append(doc.Stats, Stat{Label: "colours off the palette, open", Value: fmt.Sprint(palOpen),
				Note: fmt.Sprintf("of %d distinct colours; the theme declares %d colour tokens", palTotal, tokens), Status: statusIf(false, palOpen > 0)})
		} else {
			doc.Stats = append(doc.Stats, Stat{Label: "palette", Value: "none", Note: "the theme declares no colour tokens", Status: "warn"})
		}
	}
	var laySec Section
	layOn := len(uiLayoutWidths(d)) > 0
	if layOn {
		var layOpen, layBad, layTotal int
		laySec, layOpen, layBad, layTotal = uiLayoutSection(d, ann)
		var ws []string
		for _, w := range uiLayoutWidths(d) {
			ws = append(ws, fmt.Sprint(w))
		}
		doc.Stats = append(doc.Stats, Stat{Label: "layout findings, open", Value: fmt.Sprint(layOpen),
			Note:   fmt.Sprintf("of %d, at %s px wide; %d cut off, overlapping, too small or scrolling sideways", layTotal, strings.Join(ws, ", "), layBad),
			Status: statusIf(layBad > 0, layOpen > layBad)})
		if blocks, sOpen, sTotal, ran := uiStretchBlocks(d, ann); ran {
			laySec.Blocks = append(laySec.Blocks, blocks...)
			doc.Stats = append(doc.Stats, Stat{Label: "would break with longer text, open", Value: fmt.Sprint(sOpen),
				Note:   fmt.Sprintf("of %d found with every text 40%% longer; fits today", sTotal),
				Status: statusIf(false, sOpen > 0)})
		}
		if blocks, cOpen, cTotal, cTables, ran := uiColumnsBlocks(d, ann); ran {
			laySec.Blocks = append(laySec.Blocks, blocks...)
			doc.Stats = append(doc.Stats, Stat{Label: "columns to rebalance, open", Value: fmt.Sprint(cOpen),
				Note: fmt.Sprintf("of %d, in %s measured; information", cTotal, count(cTables, "table", "tables"))})
		}
	}
	var scoreSec Section
	scoreOn := uiScoreOn(d)
	if scoreOn {
		var mean, lo, hi float64
		var n int
		scoreSec, mean, lo, hi, n = uiScoreSection(d, ann)
		if n > 0 {
			note := fmt.Sprintf("mean of %s, %.0f–%.0f; information, not a verdict", count(n, "page", "pages"), lo, hi)
			doc.Stats = append(doc.Stats, Stat{Label: "visual consistency", Value: fmt.Sprintf("%.0f", mean), Note: note})
		}
	}
	var wcagSec Section
	wcagOn := uiWcagOn(d)
	if wcagOn {
		var wOpen, wWarn, wClean, wWalked int
		wcagSec, wOpen, wWarn, wClean, wWalked = uiWcagSection(d, ann)
		clean := fmt.Sprintf("none on %d of %d pages", wClean, wWalked)
		if wClean == 0 && wWalked > 0 {
			clean = "on every page"
		}
		doc.Stats = append(doc.Stats, Stat{Label: "WCAG failures, open", Value: fmt.Sprint(wOpen),
			Note:   fmt.Sprintf("names, language, colour-only links, field boundaries, reflow, text spacing, focus; %s; %s", clean, count(wWarn, "warning", "warnings")),
			Status: statusIf(wOpen > 0, wWarn > 0)})
	}
	doc.Stats = append(doc.Stats, Stat{Label: "not decided", Value: fmt.Sprint(undecided), Note: "text over an image, a filter or a blend mode", Status: statusIf(false, undecided > 0)})

	doc.Sections = append(doc.Sections, withEvidence(uiFailureSection(d, ann, darkOn), d, "contrast:", "contrast-dark:"))
	if dark != "" {
		doc.Sections = append(doc.Sections, withEvidence(uiDarkSection(d, ann, dark), d, "darkmode:"))
	}
	if palState != "" {
		doc.Sections = append(doc.Sections, palSec)
	}
	if layOn {
		doc.Sections = append(doc.Sections, withEvidence(laySec, d, "layout:"))
	}
	if wcagOn {
		doc.Sections = append(doc.Sections, withEvidence(wcagSec, d, "wcag:"))
	}
	if scoreOn {
		doc.Sections = append(doc.Sections, scoreSec)
	}
	if sec, st, ran := uiLoadSection(d); ran {
		doc.Sections = append(doc.Sections, sec)
		doc.Stats = append(doc.Stats, st)
	}
	if d.Baseline != nil {
		sec, st := uiBaselineSection(d, ann)
		doc.Sections = append(doc.Sections, sec)
		doc.Stats = append(doc.Stats, st)
	}
	doc.Sections = append(doc.Sections, uiUndecidedSection(d, darkOn), uiPagesSection(d, darkOn))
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

// uiKey is the annotation key of a contrast failure: contrast:<page>:<widget>
// in light mode, contrast-dark:<page>:<widget> in dark, the page being "home"
// for the root when its name is not known.
func uiKey(mode string, p UIPage, widget string) string {
	prefix := "contrast:"
	if mode == "dark" {
		prefix = "contrast-dark:"
	}
	return prefix + nonEmpty(p.Name, "home") + ":" + nonEmpty(widget, "?")
}

// uiHardKey is the annotation key of a colour that does not follow the mode.
func uiHardKey(p UIPage, widget string) string {
	return "darkmode:" + nonEmpty(p.Name, "home") + ":" + nonEmpty(widget, "?")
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

// uiStatus is a finding's status cell: the annotation's status and note, or
// open, then the key to annotate it with.
func uiStatus(ann *Annotations, key string) (string, string) {
	status := "open"
	if n, ok := ann.Get(key); ok {
		status = joinNote(nonEmpty(n.Status, "open"), n.Note, "")
	}
	cls := "bad"
	if uiAccepted(ann, key) {
		cls = "ok"
	}
	return status + " · `" + key + "`", cls
}

func uiFailureSection(d UIData, ann *Annotations, darkOn bool) Section {
	s := Section{ID: "contrast", Title: "Text below WCAG AA",
		Intro: "Each row is one text run, named by the widget it is in. The colours are as painted, after transparency and opacity. Fix it in the theme, not on the widget: a colour set inline stays wrong in the other colour mode (lint rule DESIGN002)."}
	cols := []string{"Widget", "Text", "Ratio", "Needs", "Text colour", "Background", "Status"}
	if darkOn {
		cols = append([]string{cols[0], "Mode"}, cols[1:]...)
	}
	t := Table{Columns: cols}
	more := 0
	for _, p := range d.Pages {
		for _, m := range uiModes(p, darkOn) {
			fs := append([]UIContrast(nil), m.r.Failures...)
			sort.SliceStable(fs, func(i, j int) bool { return fs[i].Ratio < fs[j].Ratio })
			for _, f := range fs {
				status, cls := uiStatus(ann, uiKey(m.name, p, f.Widget))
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
				row := []string{"`" + nonEmpty(f.Widget, f.Tag) + "`", text, fmt.Sprintf("%.2f:1", f.Ratio), need, "`" + f.FG + "`", ground, status}
				classes := []string{"", "", cls, "", "", "", ""}
				if darkOn {
					row = append([]string{row[0], m.name}, row[1:]...)
					classes = append(classes, "")
				}
				t.Rows = append(t.Rows, row)
				t.Classes = append(t.Classes, classes)
				t.Groups = append(t.Groups, uiGroupLabel(p))
			}
			more += m.r.Failed - len(m.r.Failures)
		}
	}
	if len(t.Rows) == 0 {
		s.Blocks = []Block{Para{Text: "No measured text is below WCAG AA."}}
		return s
	}
	if darkOn {
		// The ratio cell moved one column right with the Mode column.
		for i := range t.Classes {
			t.Classes[i] = []string{"", "", "", t.Classes[i][2], "", "", "", ""}
		}
	}
	s.Blocks = []Block{t}
	if more > 0 {
		s.Blocks = append(s.Blocks, Callout{Kind: "warn", Text: fmt.Sprintf("%d more text run(s) below AA are counted but not listed: the probe lists at most 200 per page and mode.", more)})
	}
	return s
}

// uiDarkSection lists the colours that do not follow dark mode, or says the
// theme has no dark mode at all.
func uiDarkSection(d UIData, ann *Annotations, dark string) Section {
	s := Section{ID: "dark-mode", Title: "Colours that do not follow dark mode",
		Intro: "Each page was switched to dark mode in place (`prefers-color-scheme: dark` and `theme-dark` on `<html>`, the two ways an mxcli theme turns dark) and every text run compared with itself in light mode. A row is a text run whose background changed while its text colour stayed exactly the same, or the other way round: a colour set as a literal instead of a theme token. It is a finding even where the contrast still passes, because the next change to the theme makes it fail."}
	if dark == "none" {
		s.Title = "Dark mode"
		s.Intro = "Each page was switched to dark mode in place (`prefers-color-scheme: dark` and `theme-dark` on `<html>`, the two ways an mxcli theme turns dark) and every text run compared with itself in light mode."
		s.Blocks = []Block{Callout{Kind: "warn", Text: "The theme has no dark mode: no text colour or background changed on any page when it was switched to dark. Dark mode is not measured, and nothing here means it passes. An app whose users can choose dark mode needs a theme that defines it."}}
		return s
	}
	t := Table{Columns: []string{"Widget", "Text", "Stays put", "Light", "Dark", "Dark ratio", "Status"}}
	more := 0
	for _, p := range d.Pages {
		if p.Dark == nil {
			continue
		}
		for _, h := range p.Dark.HardCoded {
			status, cls := uiStatus(ann, uiHardKey(p, h.Widget))
			stays := "text colour `" + h.DarkFG + "`"
			if h.Stayed == "background" {
				stays = "background `" + h.DarkGround + "`"
			}
			ratioCls := "ok"
			if h.Ratio < h.Need {
				ratioCls = "bad"
			}
			t.Rows = append(t.Rows, []string{"`" + nonEmpty(h.Widget, h.Tag) + "`", h.Text, stays,
				"`" + h.LightFG + "` on `" + h.LightGround + "`", "`" + h.DarkFG + "` on `" + h.DarkGround + "`",
				fmt.Sprintf("%.2f:1", h.Ratio), status})
			t.Classes = append(t.Classes, []string{"", "", "", "", "", ratioCls, cls})
			t.Groups = append(t.Groups, uiGroupLabel(p))
		}
		more += p.Dark.HardCodedCount - len(p.Dark.HardCoded)
	}
	if len(t.Rows) == 0 {
		s.Blocks = []Block{Para{Text: "Every measured text run follows dark mode: where its background changed, so did its text colour."}}
		return s
	}
	s.Blocks = []Block{t}
	if more > 0 {
		s.Blocks = append(s.Blocks, Callout{Kind: "warn", Text: fmt.Sprintf("%d more text run(s) that do not follow the mode are counted but not listed: the probe lists at most 200 per page.", more)})
	}
	return s
}

func uiUndecidedSection(d UIData, darkOn bool) Section {
	s := Section{ID: "undecided", Title: "Text not decided",
		Intro: "The background behind these text runs is an image, or is changed by a filter or a blend mode, so its colour cannot be read from the page. Check them by eye, or give the text a solid background."}
	t := Table{Columns: []string{"Widget", "Text", "Why"}}
	if darkOn {
		t.Columns = []string{"Widget", "Mode", "Text", "Why"}
	}
	for _, p := range d.Pages {
		// A text run undecided in both modes is one row: the image behind it
		// does not change with the mode.
		type key struct{ w, t string }
		var order []key
		rows := map[key][]string{}
		why := map[key]string{}
		for _, m := range uiModes(p, darkOn) {
			for _, u := range m.r.Undecided {
				k := key{nonEmpty(u.Widget, u.Tag), u.Text}
				if _, ok := rows[k]; !ok {
					order = append(order, k)
					why[k] = strings.Join(u.Why, ", ")
				}
				rows[k] = append(rows[k], m.name)
			}
		}
		for _, k := range order {
			row := []string{"`" + k.w + "`", k.t, why[k]}
			if darkOn {
				row = []string{"`" + k.w + "`", strings.Join(rows[k], ", "), k.t, why[k]}
			}
			t.Rows = append(t.Rows, row)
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

func uiPagesSection(d UIData, darkOn bool) Section {
	s := Section{ID: "pages", Title: "Pages",
		Intro: "Every page in the app. Not checked is not passed: a page that needs a parameter, or has no URL, is reached from another page, and its text has not been measured unless a journey opened it (`--journeys-cmd`)."}
	cols := []string{"Page", "URL", "Status", "Text runs", "Below AA", "Not decided"}
	if darkOn {
		cols = []string{"Page", "URL", "Status", "Text runs", "Below AA, light", "Below AA, dark", "Not following dark", "Not decided"}
	}
	t := Table{Columns: cols}
	for _, p := range d.Pages {
		status := p.Status
		if p.Reason != "" {
			status += ": " + p.Reason
		}
		failed, hard := p.Failed, 0
		if darkOn && p.Dark != nil {
			failed += p.Dark.Failed
			hard = p.Dark.HardCodedCount
		}
		cls := ""
		switch {
		case p.Status == UIPageFailed:
			cls = "bad"
		case p.Status == UIPageNotChecked:
			cls = "warn"
		case failed > 0:
			cls = "bad"
		case hard > 0:
			cls = "warn"
		default:
			cls = "ok"
		}
		cells := make([]string, len(cols))
		cells[0], cells[2] = uiPageLabel(p), status
		if p.URL != "" {
			cells[1] = "`" + p.URL + "`"
		} else if p.Via != "" {
			cells[1] = "reached by " + p.Via
		}
		if p.Status == UIPageChecked {
			cells[3], cells[4] = fmt.Sprint(p.Checked), fmt.Sprint(p.Failed)
			if darkOn {
				if p.Dark != nil {
					cells[5], cells[6] = fmt.Sprint(p.Dark.Failed), fmt.Sprint(p.Dark.HardCodedCount)
				}
				cells[7] = fmt.Sprint(p.UndecidedCount)
			} else {
				cells[5] = fmt.Sprint(p.UndecidedCount)
			}
		}
		t.Rows = append(t.Rows, cells)
		classes := make([]string, len(cols))
		classes[2] = cls
		t.Classes = append(t.Classes, classes)
	}
	s.Blocks = []Block{t}
	if p := uiEvidenceNote(d); p != "" {
		s.Blocks = append(s.Blocks, Para{Text: p})
	}
	return s
}

// uiEvidenceNote says how many findings have a crop, how many were left out
// by --evidence, and which pages' crops failed; "" when crops were not taken.
func uiEvidenceNote(d UIData) string {
	var shots, skipped int
	var failed []string
	for _, p := range d.Pages {
		shots += len(p.Evidence)
		skipped += p.EvidenceSkipped
		if p.EvidenceError != "" {
			failed = append(failed, uiPageLabel(p)+" ("+p.EvidenceError+")")
		}
	}
	if shots == 0 && skipped == 0 && len(failed) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s a screenshot in the HTML report, the widget boxed in magenta", count(shots, "finding has", "findings have"))
	if skipped > 0 {
		fmt.Fprintf(&b, "; %d more were left out, failures kept before warnings (raise `--evidence` for more)", skipped)
	}
	b.WriteString(". A screenshot is evidence for its finding, not the finding.")
	if len(failed) > 0 {
		b.WriteString(" The screenshots could not be taken on " + strings.Join(failed, ", ") + ".")
	}
	return b.String()
}
