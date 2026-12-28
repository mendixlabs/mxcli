// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
	"github.com/spf13/cobra"
)

var reportUICmd = newReportKindCmd(reportKindSpec{
	name:  "ui",
	short: "Contrast, dark mode and palette of every page in the running app",
	long: `Load every page of a running app that can be opened by URL and measure the
contrast of each visible text run against WCAG AA (4.5:1, or 3:1 for large
text), with the colours as the browser paints them: partly transparent
backgrounds, opacity and gradients included.

Each page is measured in light mode, then switched to dark mode where it stands
(prefers-color-scheme: dark and theme-dark on <html>) and measured again. A
text run whose background changes while its text colour stays put — or the
other way round — is listed as not following dark mode, even where its
contrast passes. A theme with no dark mode is reported as having none, not as
passing. --mode light measures light mode only.

Every colour a page paints (text, backgrounds, borders) is compared with the
theme's palette: the colour-valued custom properties on :root, in each mode. A
colour that is not a token is traced to the declaration the browser applied —
an inline style on a widget, a rule of the project theme, a rule of a theme
module (themesource/<module>), or a pluggable widget's own CSS — with the fix
for that source and the nearest token.

The app must be running (mxcli run --local). Pages are found in the model: the
home page, then each page with a URL and no parameter at /p/<url>. A page that
needs a parameter or has no URL is listed as not checked, with why — unless
--journeys-cmd runs journeys that open it: each step that logs its pages calls
the probe ($MXCLI_UI_PROBE), and the page is measured where it stands, once.
A pop-up page is opened from a measured page whose button or link only shows
it, or creates an object and shows it (running the entity's event handlers):
the button is clicked and the dialog measured alone, then closed with nothing
saved (--dialogs=false skips it). --dialog-flows also clicks a button that
calls a microflow or nanoflow showing the pop-up: the flow runs, so use it on a
dev or test app.
Text over an image, a filter or a blend mode is listed as not decided, never as
passed.

Before any of that, each page's load is read from the browser (--load=false
skips it): TTFB, first and largest contentful paint, when it was ready, layout
shift (CLS) and the widgets that moved, requests and runtime calls, bytes
transferred and the page's weight — banded as Core Web Vitals. The app runs on
this machine, so the timings rank pages rather than predict production. A page
a journey reached counts the step that opened it.

Sign-in is as 'mxcli playwright check': --role R for the project's demo user
with that user role, --user/--password, or with only -p a demo user (an
administrator first). One browser session measures every page.

Each page is then resized in place to each --widths (1280, 768 and 390 CSS px
by default) and its boxes read: text cut off by a box that clips it without an
ellipsis, text running out of its box (worse when a neighbour paints over it),
a page wider than the window, controls that overlap (a fixed bar only when no
scrolling frees what it covers), buttons that touch, targets under 24×24
px with no room around them (WCAG 2.5.8), the joined parts of an input group
out of line (a warning), and repeated siblings in one row of unequal size
(information). --layout=false skips it.
Tables and data grids are read for column balance at each width too: a
column cut with an ellipsis or wrapping to 3 lines in most rows next to
columns using under half their width, and what giving it their width buys.
It is information; --columns=false skips it.
--stretch-text then makes every text 40% longer in the browser (each word
repeats its own letters, so it gains no place to break) and reruns the checks
at each width: what breaks only then is listed apart, as what would break
with longer data or a translation.

Each page is also scored for visual consistency, 0-100, in light mode at the
window's width: palette, type scale, typefaces, spacing, alignment, line
length, line height and density, each part with what it measured and what to
change. It is information, never a verdict. Parts weigh the same unless
--score-weights says otherwise (palette=2,density=0: 0 is off); it applies to
--from too, so a saved run can be re-scored. Beside it are the advisory
measures of the first screen: colourfulness, visual complexity, balance and
symmetry, values with no score. --score=false skips both.

Each page is also read, in light mode, for the WCAG criteria a tool decides
without interacting: buttons, links, form controls and images with no
accessible name (1.1.1, 4.1.2, 3.3.2), no <html lang> (3.1.1), links in running
text told apart by colour only (1.4.1), and the headings (1.3.1, warnings).
Then it is tabbed through: a control whose focus changes nothing on screen
(2.4.7), whose focus indicator is under 3:1 (1.4.11, a warning), or which is
covered entirely while it has focus (2.4.11). --focus=false skips the tabbing;
--wcag=false skips it all.

In the HTML report each finding is shown too: its widget boxed in magenta and
cropped, in the mode and at the width it was found, under its section and
captioned with its annotation key. --evidence N caps it at N a page (default 8,
failures first; 0 for none). A screenshot is evidence and decides nothing.

To follow the app between releases, save a run with --snapshot <dir> (its
JSON and a full screenshot of each page, light mode, 1280 px wide, as tall as
its content) and compare a later run with --baseline <dir>: each page's
screenshot pixel by pixel, the changed areas shown before and after, and its
score by part. A change is a prompt to look, never a failure. --mask paints
over what changes every run (a date, a counter, a generated id); give the same
--mask to both runs.

This is part of the UI report (docs/11-proposals/PROPOSAL_report_ui.md).

Annotation keys, with status accepted, fixed or open and a note (the page
"home" for the root when its name is not known):
  contrast:<page>:<widget>       below AA in light mode
  contrast-dark:<page>:<widget>  below AA in dark mode
  darkmode:<page>:<widget>       a colour that does not follow dark mode
  palette:<#rrggbb>              a colour outside the theme palette
  layout:<page>:<check>:<widget> a layout finding; check is hscroll, cut,
                                 covered, overlap, small, spill, touching,
                                 mismatched or unequal
  stretch:<page>:<check>:<widget> what breaks only with longer text
  columns:<page>:<widget>:<column> a table column to rebalance
  wcag:<page>:<check>:<widget>   a WCAG finding beyond contrast; check is name,
                                 lang, link, h1, heading-skip, boundary,
                                 reflow, spacing, focus, focus-faint or
                                 focus-hidden
  score:<part>:<page>            take a part out of a page's score; part is
                                 palette, type, typefaces, spacing, alignment,
                                 line-length, line-height or density`,
	example: `  mxcli run --local --detach -p app.mpr
  mxcli report ui -p app.mpr -o ui.html
  mxcli report ui -p app.mpr --role User --format json -o ui.json
  mxcli report ui --from ui.json --annotations ui-notes.yaml -o ui.html
  mxcli report ui -p app.mpr --mask .mx-name-clock --snapshot docs/reports/ui-v1.4 -o ui.html
  mxcli report ui -p app.mpr --mask .mx-name-clock --baseline docs/reports/ui-v1.4 -o ui.html
  mxcli report ui -p app.mpr --pages /p/menu,/p/checkout -o ui.md
  mxcli report ui -p app.mpr --journeys-cmd "npx playwright test journeys/" -o ui.html`,
	flags: func(cmd *cobra.Command) {
		cmd.Flags().String("base-url", "http://localhost:8080", "App URL (default: the port of a live 'mxcli run --local' for -p, else APP_PORT in .docker/.env)")
		cmd.Flags().String("mode", "both", "Colour modes to measure: both (light, then dark on the same page) or light")
		cmd.Flags().Bool("layout", true, "Check the layout of each page at each of --widths")
		cmd.Flags().Bool("score", true, "Score each page's visual consistency")
		cmd.Flags().Bool("wcag", true, "Check each page for WCAG failures beyond contrast: accessible names, page language, links told apart by colour only, headings, field boundaries, reflow at 320 px, text spacing, focus")
		cmd.Flags().Bool("focus", true, "With --wcag, tab through each page: focus visible, at 3:1, and not covered")
		cmd.Flags().Int("evidence", 8, "Screenshot up to this many findings per page, each widget boxed, failures first, into the HTML report (0: none)")
		cmd.Flags().String("snapshot", "", "Save this run as a baseline in this folder: ui.json and a screenshot of each page")
		cmd.Flags().String("baseline", "", "Compare with a run saved by --snapshot in this folder: each page's screenshot and score")
		cmd.Flags().StringSlice("mask", nil, "Paint over elements matching these CSS selectors in the page screenshots (what changes every run: a date, a counter)")
		cmd.Flags().StringSlice("score-weights", nil, "Weight score parts, part=weight (palette=2,density=0): unnamed parts weigh 1, 0 is off; also applies with --from")
		cmd.Flags().Bool("dialogs", true, "Also open each pop-up page a measured page can open without running logic (a button that only shows it, or creates an object and shows it), and measure the dialog alone")
		cmd.Flags().Bool("dialog-flows", false, "With --dialogs, also click a button that calls a microflow or nanoflow showing a pop-up page: the flow runs, and can change data or call other systems, so use it on a dev or test app")
		cmd.Flags().Bool("load", true, "Read how each page loaded, before measuring it: TTFB, FCP, LCP, when it was ready, layout shift (CLS), requests and bytes; a page a journey reached counts its step")
		cmd.Flags().Bool("columns", true, "With --layout, read each table and data grid for a column cut or wrapping in most rows next to columns that use under half their width")
		cmd.Flags().Bool("stretch-text", false, "Also make every text 40% longer in the browser and rerun the layout checks: what would break with longer data or a translation")
		cmd.Flags().IntSlice("widths", []int{1280, 768, 390}, "Viewport widths (CSS px) for the layout checks: desktop, tablet and phone by default")
		cmd.Flags().StringSlice("pages", nil, "Measure only these paths (comma-separated, e.g. /p/menu,/), instead of every page the model can open")
		cmd.Flags().String("role", "", "Sign in as the project's demo user with this user role")
		cmd.Flags().String("user", "", "Sign in as this user")
		cmd.Flags().String("password", "", "Password for --user")
		cmd.Flags().Duration("wait", time.Duration(docker.DefaultPageWaitMs)*time.Millisecond, "Longest a page may keep loading after it mounts before it is measured")
		cmd.Flags().String("journeys-cmd", "", "Also run these journeys (via sh -c) and measure each page with no URL where a step opens it; the step logger calls require($MXCLI_UI_PROBE).probe(page, pages, {journey, step})")
	},
	collect: collectUIReport,
	prepare: func(cmd *cobra.Command, env *projectreport.Envelope) error {
		if !cmd.Flags().Changed("score-weights") {
			return nil
		}
		specs, _ := cmd.Flags().GetStringSlice("score-weights")
		return uiSetScoreWeights(env, specs)
	},
	render: projectreport.RenderUI,
})

func init() {
	reportCmd.AddCommand(reportUICmd)
}

func collectUIReport(cmd *cobra.Command, projectPath string) (*projectreport.Envelope, error) {
	user, _ := cmd.Flags().GetString("user")
	password, _ := cmd.Flags().GetString("password")
	role, _ := cmd.Flags().GetString("role")
	wait, _ := cmd.Flags().GetDuration("wait")
	only, _ := cmd.Flags().GetStringSlice("pages")
	mode, _ := cmd.Flags().GetString("mode")
	if mode != "both" && mode != "light" {
		return nil, fmt.Errorf("--mode is both or light, not %q", mode)
	}
	dark := mode == "both"
	var widths []int
	if on, _ := cmd.Flags().GetBool("layout"); on {
		widths, _ = cmd.Flags().GetIntSlice("widths")
		for _, w := range widths {
			if w < 200 || w > 4000 {
				return nil, fmt.Errorf("--widths: %d px is not a viewport width", w)
			}
		}
	}
	columns, _ := cmd.Flags().GetBool("columns")
	columns = columns && len(widths) > 0
	stretch, _ := cmd.Flags().GetBool("stretch-text")
	if stretch && len(widths) == 0 {
		return nil, fmt.Errorf("--stretch-text reruns the layout checks: it needs --layout")
	}
	score, _ := cmd.Flags().GetBool("score")
	wcag, _ := cmd.Flags().GetBool("wcag")
	focus, _ := cmd.Flags().GetBool("focus")
	evidence, _ := cmd.Flags().GetInt("evidence")
	load, _ := cmd.Flags().GetBool("load")
	snapshot, _ := cmd.Flags().GetString("snapshot")
	baseline, _ := cmd.Flags().GetString("baseline")
	mask, _ := cmd.Flags().GetStringSlice("mask")
	var earlier *uiBaselineRun
	if baseline != "" {
		// Read before the app is measured: a wrong folder fails at once.
		var err error
		if earlier, err = readUIBaseline(baseline); err != nil {
			return nil, err
		}
	}
	if user != "" && role != "" {
		return nil, fmt.Errorf("--user and --role are alternatives; pass one")
	}
	journeys, _ := cmd.Flags().GetString("journeys-cmd")
	if journeys != "" && len(only) > 0 {
		return nil, fmt.Errorf("--journeys-cmd measures the pages the model has; --pages lists paths instead")
	}

	dialogs, _ := cmd.Flags().GetBool("dialogs")
	dialogFlows, _ := cmd.Flags().GetBool("dialog-flows")
	if dialogFlows && !dialogs {
		return nil, fmt.Errorf("--dialog-flows opens pop-ups; it needs --dialogs")
	}
	var plan []projectreport.UIPage
	var dialogPlan map[string][]projectreport.UIDialogTarget
	if len(only) > 0 {
		for _, p := range only {
			pg := projectreport.UIPage{Name: p, URL: p, Status: projectreport.UIPageChecked}
			if p == "/" || p == "" {
				pg = projectreport.UIPage{Home: true, URL: "/", Status: projectreport.UIPageChecked}
			}
			plan = append(plan, pg)
		}
	} else {
		modes := []string{"full"}
		if dialogs {
			// The pop-ups' buttons are read from the pages' MDL.
			modes = append(modes, "source")
		}
		exec, cleanup, err := openReportCatalog(projectPath, modes...)
		if err != nil {
			return nil, err
		}
		plan, err = projectreport.UIPagePlan(exec.Catalog())
		if err == nil && dialogs {
			dialogPlan, err = projectreport.UIDialogPlan(exec.Catalog(), plan, dialogFlows)
		}
		cleanup()
		if err != nil {
			return nil, err
		}
	}

	shots := map[int]*docker.PageShot{} // plan index → its screenshot
	shotWhy := map[int]string{}
	var targets []string
	var idx []int // plan index of each target
	var targetDialogs [][]docker.DialogTarget
	for i, p := range plan {
		if p.Status == projectreport.UIPageChecked {
			targets = append(targets, p.URL)
			idx = append(idx, i)
			var ds []docker.DialogTarget
			for _, d := range dialogPlan[p.Name] {
				ds = append(ds, docker.DialogTarget{Widget: d.Widget, Page: d.Page, Flow: d.Flow, Title: d.Title})
			}
			targetDialogs = append(targetDialogs, ds)
		}
	}
	base := checkBaseURL(cmd, projectPath)
	d := projectreport.UIData{BaseURL: base, Modes: []string{"light"}}
	if dark {
		d.Modes = append(d.Modes, "dark")
	}
	if len(targets) > 0 {
		res, err := docker.RunPageCheck(docker.PageCheckOptions{
			BaseURL: base, Targets: targets, ProjectPath: projectPath,
			User: user, Password: password, Role: role,
			// A page with a console error or a warning banner still rendered,
			// and its text is measured; the verdict lines go to stderr as
			// progress, since stdout may carry the report.
			Spec:     docker.CheckSpec{AllowConsoleErrors: true},
			Contrast: true, ColorScheme: "light", Dark: dark, Palette: true, Layout: widths, Score: score, Wcag: wcag, Focus: focus, Evidence: evidence,
			PageShot: snapshot != "" || baseline != "", PageMask: mask, FirstScreen: score,
			StretchText: stretch, Columns: columns, Load: load,
			WaitMs: int(wait.Milliseconds()), TargetDialogs: targetDialogs,
			Stdout: os.Stderr, Stderr: os.Stderr,
		})
		if err != nil {
			return nil, err
		}
		scss := projectreport.NewSCSSIndex(filepath.Dir(projectPath))
		for j, s := range res.Signals {
			uiApplySignals(&plan[idx[j]], s, res.Fails[j], scss)
			if s.PageShot != nil {
				shots[idx[j]] = s.PageShot
			} else if s.PageShotError != "" {
				shotWhy[idx[j]] = "the screenshot failed: " + s.PageShotError
			}
			if s.SignedInAs != "" {
				d.SignedInAs = s.SignedInAs
			}
		}
		for j, s := range res.Signals {
			for _, w := range uiApplyDialogProbes(plan, plan[idx[j]].Name, s.Dialogs, scss) {
				fmt.Fprintln(os.Stderr, "Warning: "+w)
			}
		}
		uiDialogOpenerFailed(plan, dialogPlan)
	}
	if journeys != "" {
		probes, err := runUIJourneys(journeys, docker.ProbeOptions{
			Contrast: true, Dark: dark, Palette: true, Layout: widths, Score: score, Wcag: wcag,
			Evidence: evidence, FirstScreen: score, Columns: columns, Load: load, WaitMs: int(wait.Milliseconds()),
		})
		if err != nil {
			return nil, err
		}
		for _, w := range uiApplyJourneyProbes(plan, probes, projectreport.NewSCSSIndex(filepath.Dir(projectPath))) {
			fmt.Fprintln(os.Stderr, "Warning: "+w)
		}
	}
	d.Pages = plan
	d.Mask = mask
	if earlier != nil {
		d.Baseline = earlier.compare(d, shots, shotWhy)
	}
	if snapshot != "" {
		if err := writeUISnapshot(snapshot, reportProjectName(projectPath), d, shots); err != nil {
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "Saved the baseline in %s\n", snapshot)
	}
	return projectreport.NewEnvelope("ui", reportProjectName(projectPath), reportNow(), version, d,
		projectreport.UIMethod, projectreport.UILimits, nil)
}

// uiApplySignals records one page's probe result. A page counts as measured
// when its own content was on screen and the walk ran: not the sign-in form,
// not a page the user was refused, not somewhere else, not still loading.
func uiApplySignals(p *projectreport.UIPage, s docker.PageSignals, fails []string, scss *projectreport.SCSSIndex) {
	c := s.Contrast
	switch {
	case s.NeedsLogin(), s.AccessDenied(), s.Unsettled, s.Status >= 400, s.WrongPage(), c == nil, c.Error != "",
		s.ContrastDark != nil && s.ContrastDark.Error != "":
		p.Status = projectreport.UIPageFailed
		reason := strings.Join(fails, "; ")
		if c != nil && c.Error != "" {
			reason = strings.TrimPrefix(reason+"; ", "; ") + "the contrast walk failed: " + c.Error
		}
		if s.ContrastDark != nil && s.ContrastDark.Error != "" {
			reason = strings.TrimPrefix(reason+"; ", "; ") + "the dark-mode walk failed: " + s.ContrastDark.Error
		}
		if reason == "" {
			reason = "the page could not be measured"
		}
		p.Reason = reason
		return
	}
	p.UIModeResult = uiModeResult(c)
	if len(s.Layout) > 0 {
		p.Layout = uiLayout(s.Layout)
	}
	p.Stretched = uiStretched(s)
	p.Columns = uiColumns(s.Columns)
	p.Score = uiScore(s.Score)
	p.Advisory = uiAdvisory(s)
	p.Wcag = uiWcag(s.Wcag)
	p.Load = uiLoad(s.Load)
	p.Evidence, p.EvidenceSkipped, p.EvidenceError = uiEvidence(p.Name, s)
	p.Palette, p.PaletteError = uiPalette(s.Palette, scss)
	if s.ContrastDark != nil {
		r := uiModeResult(s.ContrastDark)
		r.Palette, r.PaletteError = uiPalette(s.PaletteDark, scss)
		p.Dark = &r
	}
}

// uiEvidence is the page's crops, each keyed as its finding is annotated: the
// probe keys them <kind>:<rest>, the report <kind>:<page>:<rest>.
func uiEvidence(page string, s docker.PageSignals) ([]projectreport.UIShot, int, string) {
	var shots []projectreport.UIShot
	if page == "" {
		page = "home"
	}
	for _, e := range s.Evidence {
		kind, rest, ok := strings.Cut(e.Key, ":")
		if !ok {
			continue
		}
		shots = append(shots, projectreport.UIShot{Key: kind + ":" + page + ":" + rest, Mode: e.Mode, Width: e.Width, PNG: e.PNG})
	}
	return shots, s.EvidenceSkipped, s.EvidenceError
}

// uiAdvisory is the advisory measures of the page's first screen; nil when
// it was not taken.
func uiAdvisory(s docker.PageSignals) *projectreport.UIAdvisory {
	if s.FirstScreen == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(s.FirstScreen)
	if err != nil {
		return &projectreport.UIAdvisory{Error: "the screenshot: " + err.Error()}
	}
	a, err := projectreport.UIAdvisoryMeasures(raw)
	if err != nil {
		return &projectreport.UIAdvisory{Error: "the screenshot: " + err.Error()}
	}
	return &a
}

// uiPalette is one mode's palette walk as the report keeps it, each rule
// source given the project SCSS files that write its colour. A walk that
// failed is left out rather than read as "no colour off the palette".
func uiPalette(r *docker.PaletteResult, scss *projectreport.SCSSIndex) (*projectreport.UIPalette, string) {
	if r == nil {
		return nil, ""
	}
	if r.Error != "" {
		return nil, r.Error
	}
	out := &projectreport.UIPalette{Tokens: r.Tokens, Distinct: r.Distinct, Painted: r.Painted, Exact: r.Exact, Tint: r.Tint, OffCount: r.OffCount}
	for _, t := range r.Palette {
		out.Palette = append(out.Palette, projectreport.UIPaletteToken{Colour: t.Colour, Names: t.Names})
	}
	for _, c := range r.Off {
		pc := projectreport.UIPaletteColour{Colour: c.Colour, Uses: c.Uses, Props: c.Props}
		for _, e := range c.Examples {
			src := projectreport.UIPaletteSource{Kind: e.Source.Kind, Widget: e.Source.Widget, Selector: e.Source.Selector,
				Sheet: e.Source.Sheet, Value: e.Source.Value, Inherited: e.Source.Inherited}
			if src.Kind == "rule" && !strings.Contains(src.Sheet, "widgets") {
				src.Files = scss.Find(c.Colour)
			}
			pc.Examples = append(pc.Examples, projectreport.UIPaletteExample{Prop: e.Prop, Widget: e.Widget, Tag: e.Tag, Source: src})
		}
		out.Off = append(out.Off, pc)
	}
	return out, ""
}

// uiModeResult is one colour mode's walk as the report keeps it.
func uiModeResult(c *docker.ContrastResult) projectreport.UIModeResult {
	r := projectreport.UIModeResult{Checked: c.Checked, Passed: c.Passed, Failed: c.FailedCount, UndecidedCount: c.UncheckedCount,
		Skipped: c.Skipped, Changed: c.Changed, HardCodedCount: c.HardCodedCount}
	for _, f := range c.Failed {
		r.Failures = append(r.Failures, projectreport.UIContrast{
			UIContrastText: projectreport.UIContrastText{Widget: f.Widget, Tag: f.Tag, Text: f.Text},
			Ratio:          f.Ratio, Need: f.Need, Large: f.Large, Icon: f.Icon, FG: f.FG, Ground: f.Ground,
			Gradient: f.Gradient, Px: f.Px, Weight: f.Weight,
		})
	}
	for _, u := range c.Unchecked {
		r.Undecided = append(r.Undecided, projectreport.UIContrastText{Widget: u.Widget, Tag: u.Tag, Text: u.Text, Why: u.Why})
	}
	for _, h := range c.HardCoded {
		r.HardCoded = append(r.HardCoded, projectreport.UIHardCoded{
			UIContrastText: projectreport.UIContrastText{Widget: h.Widget, Tag: h.Tag, Text: h.Text},
			Stayed:         h.Stayed, LightFG: h.LightFG, LightGround: h.LightGround, DarkFG: h.DarkFG, DarkGround: h.DarkGround,
			Ratio: h.Ratio, Need: h.Need,
		})
	}
	return r
}

// uiSetScoreWeights records the score weights in the report's data, so the
// JSON says which weights its page was scored with and --from can re-score a
// saved run. The rest of the data is kept as it is.
func uiSetScoreWeights(env *projectreport.Envelope, specs []string) error {
	w, err := projectreport.ParseUIScoreWeights(specs)
	if err != nil {
		return err
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return err
	}
	if len(w) == 0 {
		delete(data, "scoreWeights")
	} else if data["scoreWeights"], err = json.Marshal(w); err != nil {
		return err
	}
	env.Data, err = json.Marshal(data)
	return err
}

// uiColumns is the column walk at each width as column balance findings;
// nil when it was not run.
func uiColumns(cs []docker.ColumnResult) *projectreport.UIColumns {
	if len(cs) == 0 {
		return nil
	}
	out := &projectreport.UIColumns{}
	per := map[int][]projectreport.UIColumnFinding{}
	var errs []string
	for _, c := range cs {
		out.Widths = append(out.Widths, c.Width)
		if c.Error != "" {
			errs = append(errs, fmt.Sprintf("%d px: %s", c.Width, c.Error))
			continue
		}
		out.Tables = max(out.Tables, c.Tables)
		for _, f := range c.Findings {
			u := projectreport.UIColumnFinding{Widget: f.Widget, Column: f.Column, Why: f.Why, Rows: f.Rows, Width: f.Width,
				Widest: f.Widest, Freed: f.Freed, Count: f.Cut, After: f.CutAfter}
			if f.Why == "wraps" {
				u.Count, u.Lines, u.After = f.Wrapped, f.Lines, f.LinesAfter
			}
			for _, i := range f.Idle {
				u.Idle = append(u.Idle, projectreport.UIColumnIdle{Column: i.Column, Width: i.Width, Needs: i.Widest})
			}
			per[c.Width] = append(per[c.Width], u)
		}
	}
	out.Findings = projectreport.UIColumnsMerge(out.Widths, per)
	out.Error = strings.Join(errs, "; ")
	return out
}

// uiStretched is what the layout walk found only with the text 40% longer,
// as layout findings; nil when it was not run.
func uiStretched(s docker.PageSignals) *projectreport.UILayout {
	switch {
	case s.StretchError != "":
		return &projectreport.UILayout{Error: s.StretchError}
	case len(s.LayoutStretched) > 0:
		return uiLayout(s.LayoutStretched)
	}
	return nil
}

// uiLayout turns the layout walk at each width into findings, one per check
// and widget with the widths it was seen at.
func uiLayout(ls []docker.LayoutResult) *projectreport.UILayout {
	out := &projectreport.UILayout{}
	per := map[int][]projectreport.UILayoutFinding{}
	var errs []string
	for _, l := range ls {
		out.Widths = append(out.Widths, l.Width)
		if l.Error != "" {
			errs = append(errs, fmt.Sprintf("%d px: %s", l.Width, l.Error))
			continue
		}
		var fs []projectreport.UILayoutFinding
		add := func(check, widget, text, detail string) {
			fs = append(fs, projectreport.UILayoutFinding{Check: check, Widget: widget, Text: text, Detail: detail})
		}
		if h := l.HScroll; h != nil {
			widget, detail := "page", fmt.Sprintf("the page is %d px wide in a %d px window", h.ScrollWidth, h.ClientWidth)
			if h.Widest != nil {
				widget = h.Widest.Widget
				if widget == "" {
					widget = h.Widest.Tag
				}
				detail += fmt.Sprintf("; it reaches %d px", h.Widest.Right)
			}
			add(projectreport.UILayoutHScroll, widget, "", detail)
		}
		for _, c := range l.Cut {
			edge := "at the side"
			if c.Axis == "y" {
				edge = "at the top or bottom"
			}
			add(projectreport.UILayoutCut, c.Widget, c.Text, fmt.Sprintf("%d px cut off %s by `%s`, with no ellipsis", c.Px, edge, c.By))
		}
		for _, c := range l.Covered {
			if c.Px > 0 {
				add(projectreport.UILayoutCovered, c.Widget, c.Text, fmt.Sprintf("runs %d px out of `%s`, under `%s`", c.Px, c.Box, c.Under))
			} else {
				add(projectreport.UILayoutCovered, c.Widget, c.Text, fmt.Sprintf("painted over by `%s`", c.Under))
			}
		}
		for _, s := range l.Spill {
			add(projectreport.UILayoutSpill, s.Widget, s.Text, fmt.Sprintf("runs %d px out of `%s`", s.Px, s.Box))
		}
		for _, o := range l.Overlap {
			add(projectreport.UILayoutOverlap, o.A+" + "+o.B, "", fmt.Sprintf("overlap by %d×%d px", o.W, o.H))
		}
		for _, s := range l.Small {
			w := s.Widget
			if w == "" {
				w = s.Tag
			}
			add(projectreport.UILayoutSmall, w, s.Text, fmt.Sprintf("%d×%d px, too close to another target", s.W, s.H))
		}
		for _, t := range l.Touching {
			add(projectreport.UILayoutTouching, t.A+" + "+t.B, "", fmt.Sprintf("%.0f px apart", t.Gap))
		}
		for _, m := range l.Mismatched {
			add(projectreport.UILayoutMismatched, m.Widget, "", uiMismatchedDetail(m))
		}
		for _, u := range l.Unequal {
			add(projectreport.UILayoutUnequal, u.Widget, "", uiUnequalDetail(u))
			fs[len(fs)-1].Fix = projectreport.UIUnequalFix(u.MaxH-u.MinH > 2, u.MaxW-u.MinW > 2)
		}
		per[l.Width] = fs
	}
	out.Findings = projectreport.UILayoutMerge(out.Widths, per)
	out.Error = strings.Join(errs, "; ")
	return out
}

// uiMismatchedDetail says how an input group's parts are out of line.
func uiMismatchedDetail(m docker.LayoutGroup) string {
	var parts, hs []string
	for i, p := range m.Parts {
		parts = append(parts, "`"+p+"`")
		if i < len(m.Heights) {
			hs = append(hs, fmt.Sprint(m.Heights[i]))
		}
	}
	d := strings.Join(parts, ", ") + ": " + strings.Join(hs, ", ") + " px tall"
	if m.Edge > 1 {
		d += fmt.Sprintf(", edges up to %d px apart", m.Edge)
	}
	return d
}

// uiUnequalDetail says how repeated siblings differ.
func uiUnequalDetail(u docker.LayoutUnequal) string {
	d := fmt.Sprintf("%d × `%s` in one row", u.N, u.Kind)
	if u.MaxH-u.MinH > 2 {
		d += fmt.Sprintf(", %d–%d px tall", u.MinH, u.MaxH)
	}
	if u.MaxW-u.MinW > 2 {
		d += fmt.Sprintf(", %d–%d px wide", u.MinW, u.MaxW)
	}
	return d
}

// uiScore reads the score walk's measures; nil when the walk was not run. A
// result the report cannot read is the walk failing, and says so.
// uiWcag is the WCAG walk's findings as the report keeps them; nil when the
// walk was not run.
func uiWcag(raw json.RawMessage) *projectreport.UIWcag {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var w projectreport.UIWcag
	if err := json.Unmarshal(raw, &w); err != nil {
		return &projectreport.UIWcag{Error: "unreadable findings: " + err.Error()}
	}
	return &w
}

func uiScore(raw json.RawMessage) *projectreport.UIScoreMeasures {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var m projectreport.UIScoreMeasures
	if err := json.Unmarshal(raw, &m); err != nil {
		return &projectreport.UIScoreMeasures{Error: "unreadable measures: " + err.Error()}
	}
	return &m
}

// uiLoad is the page's load reading as the report keeps it.
func uiLoad(l *docker.PageLoad) *projectreport.UILoad {
	if l == nil {
		return nil
	}
	out := &projectreport.UILoad{Since: l.Since, TTFBMs: l.TTFBMs, FCPMs: l.FCPMs, LCPMs: l.LCPMs, LCPWidget: l.LCPWidget,
		ReadyMs: l.ReadyMs, CLS: l.CLS, Requests: l.Requests, Xas: l.Xas, TransferBytes: l.TransferBytes,
		WeightBytes: l.WeightBytes, Cold: l.Cold, Error: l.Error}
	for _, w := range l.ShiftWidgets {
		out.ShiftWidgets = append(out.ShiftWidgets, projectreport.UIShift{Widget: w.Widget, Value: w.Value})
	}
	return out
}
