// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"strings"
	"testing"
)

func TestUIPagePlan_PagesThatCannotBeOpenedAreNotChecked(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO pages_data (Id, Name, QualifiedName, ModuleName, URL, ParameterCount, Excluded) VALUES
		('1', 'Menu', 'Shop.Menu', 'Shop', 'menu', 0, 0),
		('2', 'Order_Edit', 'Shop.Order_Edit', 'Shop', 'order', 1, 0),
		('3', 'Popup', 'Shop.Popup', 'Shop', '', 0, 0),
		('4', 'Old', 'Shop.Old', 'Shop', 'old', 0, 1),
		('5', 'Home', 'Shop.Home', 'Shop', '', 0, 0)`)
	f.exec(`INSERT INTO navigation_profiles_data (ProfileName, Kind, IsNative, HomePage, HomePageType) VALUES
		('Responsive', 'Responsive', 0, 'Shop.Home', 'Page'),
		('Native', 'NativePhone', 1, 'Shop.NativeHome', 'Page')`)
	plan, err := UIPagePlan(f.cat)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]UIPage{}
	for _, p := range plan {
		got[p.Name] = p
	}
	if plan[0].Name != "Shop.Home" || !plan[0].Home || plan[0].URL != "/" || plan[0].Status != UIPageChecked {
		t.Errorf("the web navigation's home page comes first, checked at /: %+v", plan[0])
	}
	for _, p := range plan[1:] {
		if p.Name == "Shop.Home" {
			t.Errorf("the home page is measured at / and not listed again as not checked: %+v", p)
		}
	}
	if p := got["Shop.Menu"]; p.Status != UIPageChecked || p.URL != "/p/menu" {
		t.Errorf("a page with a URL and no parameter is loaded at /p/<url>: %+v", p)
	}
	if p := got["Shop.Order_Edit"]; p.Status != UIPageNotChecked || !strings.Contains(p.Reason, "parameter") {
		t.Errorf("a page that needs a parameter is not checked, and says why: %+v", p)
	}
	if p := got["Shop.Popup"]; p.Status != UIPageNotChecked || !strings.Contains(p.Reason, "no URL") {
		t.Errorf("a page without a URL is not checked, and says why: %+v", p)
	}
	if _, ok := got["Shop.Old"]; ok {
		t.Errorf("an excluded page is not part of the app")
	}
}

func uiEnvelope(t *testing.T, d UIData) *Envelope {
	t.Helper()
	env, err := NewEnvelope("ui", "Shop", "2026-12-04 10:00", "test", d, UIMethod, UILimits, nil)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func TestRenderUI_CountsOpenFailuresAndListsWhatWasNotChecked(t *testing.T) {
	d := UIData{BaseURL: "http://localhost:8080", Modes: []string{"light"}, Pages: []UIPage{
		{Name: "Shop.Home", Home: true, URL: "/", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 20, Passed: 17, Failed: 3,
			Failures: []UIContrast{
				{UIContrastText: UIContrastText{Widget: "dtHint", Tag: "span", Text: "Prices exclude tax"}, Ratio: 3.27, Need: 4.5, FG: "#6e6e6e", Ground: "#1a1a1a"},
				{UIContrastText: UIContrastText{Widget: "brandLabel", Tag: "span", Text: "Brand"}, Ratio: 4.1, Need: 4.5, FG: "#ff6600", Ground: "#ffffff"},
				{UIContrastText: UIContrastText{Widget: "ovenIcon", Tag: "span", Text: "local_fire_department"}, Ratio: 2.41, Need: 3, Icon: true, FG: "#6e6e6e", Ground: "#353535"},
			}}},
		// The probe lists at most 200 failures; the rest are counted.
		{Name: "Shop.Menu", URL: "/p/menu", Status: UIPageChecked, UIModeResult: UIModeResult{Checked: 300, Failed: 205, Failures: nil, UndecidedCount: 1,
			Undecided: []UIContrastText{{Widget: "ctnHero", Tag: "h1", Text: "Fresh today", Why: []string{"background image"}}}}},
		{Name: "Shop.Order_Edit", Status: UIPageNotChecked, Reason: "needs a page parameter, so it cannot be opened on its own"},
		{Name: "Shop.Broken", URL: "/p/broken", Status: UIPageFailed, Reason: "1 console error(s)"},
	}}
	ann := &Annotations{Items: map[string]Note{"contrast:Shop.Home:brandLabel": {Status: "accepted", Note: "brand orange, approved by design"}}}
	doc, err := RenderUI(uiEnvelope(t, d), ann)
	if err != nil {
		t.Fatal(err)
	}
	stat := map[string]Stat{}
	for _, s := range doc.Stats {
		stat[s.Label] = s
	}
	// 3 + 205 below AA; the accepted one is not open.
	if s := stat["below AA, open"]; s.Value != "207" || !strings.Contains(s.Note, "of 208") || s.Status != "bad" {
		t.Errorf("open failures: %+v", s)
	}
	if s := stat["pages measured"]; s.Value != "2" || !strings.Contains(s.Note, "of 4; 1 not checked, 1 failed to load") {
		t.Errorf("pages measured: %+v", s)
	}
	var md bytes.Buffer
	if err := Render(&md, "markdown", doc); err != nil {
		t.Fatal(err)
	}
	out := md.String()
	for _, want := range []string{
		"contrast:Shop.Home:dtHint", "3.27:1", "#6e6e6e",
		// An icon glyph is named as one, with the non-text minimum.
		"icon `local_fire_department`", "3.0:1 (icon)",
		"accepted: brand orange, approved by design",
		"205 more text run(s) below AA are counted but not listed",
		"ctnHero", "background image",
		"needs a page parameter",
		"failed: 1 console error(s)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	// A group header is plain text: a code mark there is printed literally.
	for _, sec := range doc.Sections {
		for _, b := range sec.Blocks {
			tb, ok := b.(Table)
			if !ok {
				continue
			}
			for _, g := range tb.Groups {
				if strings.Contains(g, "`") {
					t.Errorf("group header %q carries a code mark", g)
				}
			}
		}
	}
	// The worst first within a page.
	if strings.Index(out, "dtHint") > strings.Index(out, "brandLabel") {
		t.Errorf("failures are listed worst first")
	}
	if strings.Contains(out, "Annotations that matched nothing") {
		t.Errorf("the accepted key matched a failure, so it is not stale")
	}
}

// renderUIMarkdown renders d as markdown, with ann.
func renderUIMarkdown(t *testing.T, d UIData, ann *Annotations) (Doc, string) {
	t.Helper()
	doc, err := RenderUI(uiEnvelope(t, d), ann)
	if err != nil {
		t.Fatal(err)
	}
	var md bytes.Buffer
	if err := Render(&md, "markdown", doc); err != nil {
		t.Fatal(err)
	}
	return doc, md.String()
}

func TestRenderUI_DarkMode(t *testing.T) {
	lit := UIContrastText{Widget: "lblHint", Tag: "span", Text: "Prices exclude tax"}
	d := UIData{Modes: []string{"light", "dark"}, Pages: []UIPage{
		{Name: "Shop.Home", Home: true, URL: "/", Status: UIPageChecked,
			UIModeResult: UIModeResult{Checked: 10, Passed: 10},
			Dark: &UIModeResult{Checked: 10, Passed: 8, Failed: 2, Changed: 9,
				Failures: []UIContrast{
					{UIContrastText: lit, Ratio: 1.6, Need: 4.5, FG: "#333333", Ground: "#121212"},
					{UIContrastText: UIContrastText{Widget: "cardTitle", Tag: "h3", Text: "Margherita"}, Ratio: 1.2, Need: 3, Large: true, FG: "#e8e8e8", Ground: "#ffffff"},
				},
				HardCodedCount: 2,
				HardCoded: []UIHardCoded{
					{UIContrastText: lit, Stayed: "text", LightFG: "#333333", LightGround: "#f4f6f8", DarkFG: "#333333", DarkGround: "#121212", Ratio: 1.6, Need: 4.5},
					{UIContrastText: UIContrastText{Widget: "cardTitle", Tag: "h3", Text: "Margherita"}, Stayed: "background", LightFG: "#14181f", LightGround: "#ffffff", DarkFG: "#e8e8e8", DarkGround: "#ffffff", Ratio: 1.2, Need: 3},
				}}},
	}}
	// The dark failure is accepted under its own key; the light key for the
	// same widget does not reach it.
	ann := &Annotations{Items: map[string]Note{"contrast-dark:Shop.Home:cardTitle": {Status: "accepted", Note: "fixed in the next theme"}}}
	doc, out := renderUIMarkdown(t, d, ann)
	stat := map[string]Stat{}
	for _, s := range doc.Stats {
		stat[s.Label] = s
	}
	if s := stat["below AA, open"]; s.Value != "1" || !strings.Contains(s.Note, "0 in light mode, 2 in dark") {
		t.Errorf("below AA: %+v", s)
	}
	if s := stat["not following dark mode, open"]; s.Value != "2" || !strings.Contains(s.Note, "of 2") {
		t.Errorf("not following dark mode: %+v", s)
	}
	if !strings.Contains(doc.Lede, "light and dark mode") {
		t.Errorf("lede: %q", doc.Lede)
	}
	for _, want := range []string{
		"contrast-dark:Shop.Home:lblHint", "darkmode:Shop.Home:lblHint", "darkmode:Shop.Home:cardTitle",
		"text colour `#333333`", "background `#ffffff`",
		"`#333333` on `#f4f6f8`", "`#333333` on `#121212`",
		"| Below AA, dark |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	if strings.Contains(out, "Annotations that matched nothing") {
		t.Errorf("the dark key matched its failure, so it is not stale")
	}
}

func TestRenderUI_ThemeWithoutDarkModeIsNotDarkModePasses(t *testing.T) {
	fail := []UIContrast{{UIContrastText: UIContrastText{Widget: "lblHint", Text: "x"}, Ratio: 3, Need: 4.5, FG: "#888888", Ground: "#ffffff"}}
	// The dark walk saw exactly what the light walk saw: nothing changed.
	d := UIData{Modes: []string{"light", "dark"}, Pages: []UIPage{
		{Name: "Shop.Home", Home: true, URL: "/", Status: UIPageChecked,
			UIModeResult: UIModeResult{Checked: 5, Passed: 4, Failed: 1, Failures: fail},
			Dark:         &UIModeResult{Checked: 5, Passed: 4, Failed: 1, Failures: fail, Changed: 0}},
	}}
	doc, out := renderUIMarkdown(t, d, nil)
	stat := map[string]Stat{}
	for _, s := range doc.Stats {
		stat[s.Label] = s
	}
	if s := stat["dark mode"]; s.Value != "none" {
		t.Errorf("dark mode stat: %+v", s)
	}
	// Dark's walk repeats light's: its failure is not counted twice.
	if s := stat["below AA, open"]; s.Value != "1" {
		t.Errorf("below AA counts each failure once: %+v", s)
	}
	if !strings.Contains(doc.Lede, "the theme has no dark mode") {
		t.Errorf("lede: %q", doc.Lede)
	}
	for _, want := range []string{"The theme has no dark mode", "nothing here means it passes"} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	if strings.Contains(out, "contrast-dark:") || strings.Contains(out, "Below AA, dark") {
		t.Errorf("no dark results are shown for a theme without dark mode")
	}
}

// ako/mxcli#2894: a page measured where a journey opened it says which.
func TestRenderUI_PageReachedByAJourney(t *testing.T) {
	d := UIData{BaseURL: "http://localhost:8080", Modes: []string{"light"}, Pages: []UIPage{
		{Name: "Shop.Order_Edit", Status: UIPageChecked, Via: "journey Order, step edit", UIModeResult: UIModeResult{Checked: 4}},
		{Name: "Shop.Lonely", Status: UIPageNotChecked, Reason: "needs a page parameter, so it cannot be opened on its own; no journey opened it"},
	}}
	_, md := renderUIMarkdown(t, d, nil)
	mustContain(t, md, "| reached by journey Order, step edit | checked |", "no journey opened it")
}
