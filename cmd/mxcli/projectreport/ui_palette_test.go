// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, body := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSCSSIndex_FindsTheFileThatWritesAColour(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"theme/web/_app.scss":                    ".dots .dot { background: #EF4444; }",
		"theme/web/custom-variables.scss":        "$accent: #123;",
		"themesource/datawidgets/web/_grid.scss": ".pager { color: rgb(255, 136, 0); }",
		"themesource/datawidgets/web/_x.css":     ".not-scss { color: #abcdef; }",
		"theme/web/_alpha.scss":                  ".veil { background: rgba(0,0,0,.5); }",
	})
	ix := NewSCSSIndex(dir)
	for colour, want := range map[string]string{
		"#ef4444":     "theme/web/_app.scss",
		"#112233":     "theme/web/custom-variables.scss", // written as #123
		"#ff8800":     "themesource/datawidgets/web/_grid.scss",
		"#000000@50%": "theme/web/_alpha.scss",
		"#abcdef":     "", // only in a .css file, which the theme does not compile
	} {
		got := strings.Join(ix.Find(colour), ",")
		if got != want {
			t.Errorf("Find(%s) = %q, want %q", colour, got, want)
		}
	}
	for path, want := range map[string]string{
		"themesource/datawidgets/web/_grid.scss": "datawidgets",
		"theme/web/_app.scss":                    "",
	} {
		if got := scssModule(path); got != want {
			t.Errorf("scssModule(%s) = %q, want %q", path, got, want)
		}
	}
}

func TestNearestToken_NamesTheClosestPaletteColour(t *testing.T) {
	pal := []UIPaletteToken{{Colour: "#264ae5", Names: []string{"--brand-primary"}}, {Colour: "#14181f", Names: []string{"--font-color-default"}}, {Colour: "#ffffff", Names: []string{"--bg-color"}}}
	tok, d := nearestToken("#2a4ee0", pal)
	if tok.Names[0] != "--brand-primary" || d > 8 {
		t.Errorf("nearest to #2a4ee0 = %+v at %.1f", tok, d)
	}
	// The Lab maths, pinned: black to white is ΔE 100 in CIE76.
	if _, d := nearestToken("#000000", []UIPaletteToken{{Colour: "#ffffff", Names: []string{"--w"}}}); d < 99.9 || d > 100.1 {
		t.Errorf("ΔE(black, white) = %.2f, want 100", d)
	}
	if tok, _ := nearestToken("#fafafa", pal); tok.Names[0] != "--bg-color" {
		t.Errorf("nearest to #fafafa = %+v", tok)
	}
}

func TestRenderUI_ColoursOffThePalette(t *testing.T) {
	pal := []UIPaletteToken{{Colour: "#264ae5", Names: []string{"--brand-primary"}}, {Colour: "#c9c9c9", Names: []string{"--gray-light"}}}
	inline := UIPaletteColour{Colour: "#c8c8c8", Uses: 2, Props: []string{"color"}, Examples: []UIPaletteExample{
		{Prop: "color", Widget: "txtHint", Tag: "span", Source: UIPaletteSource{Kind: "inline", Widget: "ctnHint", Value: "#c8c8c8", Inherited: true}}}}
	module := UIPaletteColour{Colour: "#ff8800", Uses: 5, Props: []string{"border"}, Examples: []UIPaletteExample{
		{Prop: "border", Widget: "dgOrders", Tag: "div", Source: UIPaletteSource{Kind: "rule", Selector: ".widget-datagrid .pager", Sheet: "/theme.compiled.css", Value: "#ff8800",
			Files: []string{"themesource/datawidgets/web/_grid.scss"}}}}}
	widget := UIPaletteColour{Colour: "#0595db", Uses: 1, Props: []string{"background"}, Examples: []UIPaletteExample{
		{Prop: "background", Widget: "swOn", Tag: "div", Source: UIPaletteSource{Kind: "rule", Selector: ".widget-switch-btn-wrapper.checked", Sheet: "/dist/widgets.css", Value: "#0595db"}}}}
	// One rule painting two widgets: two examples, one place to fix it.
	dot := UIPaletteSource{Kind: "rule", Selector: ".dots .dot:nth-child(1)", Sheet: "/theme.compiled.css", Value: "#ef4444", Files: []string{"theme/web/_app.scss"}}
	project := UIPaletteColour{Colour: "#ef4444", Uses: 2, Props: []string{"background"}, Examples: []UIPaletteExample{
		{Prop: "background", Widget: "dot1", Tag: "div", Source: withWidget(dot, "dots1")},
		{Prop: "background", Widget: "dot1", Tag: "div", Source: withWidget(dot, "dots2")}}}
	page := func(name, url string, light, dark []UIPaletteColour) UIPage {
		return UIPage{Name: name, URL: url, Status: UIPageChecked,
			UIModeResult: UIModeResult{Checked: 1, Passed: 1, Palette: &UIPalette{Tokens: 400, Distinct: 2, Painted: 30, OffCount: len(light), Off: light, Palette: pal}},
			Dark:         &UIModeResult{Checked: 1, Passed: 1, Changed: 1, Palette: &UIPalette{Tokens: 400, Distinct: 2, Painted: 30, OffCount: len(dark), Off: dark, Palette: pal}}}
	}
	d := UIData{Modes: []string{"light", "dark"}, Pages: []UIPage{
		page("Shop.Home", "/", []UIPaletteColour{inline, project}, []UIPaletteColour{inline}),
		page("Shop.Orders", "/p/orders", []UIPaletteColour{module, widget, inline}, nil),
	}}
	ann := &Annotations{Items: map[string]Note{"palette:#ef4444": {Status: "accepted", Note: "traffic-light dots are decoration"}}}
	doc, out := renderUIMarkdown(t, d, ann)
	stat := map[string]Stat{}
	for _, s := range doc.Stats {
		stat[s.Label] = s
	}
	// Four distinct colours, counted once across pages and modes; one accepted.
	if s := stat["colours off the palette, open"]; s.Value != "3" || !strings.Contains(s.Note, "of 4") {
		t.Errorf("palette stat: %+v", s)
	}
	for _, want := range []string{
		"`#c8c8c8`", "inline style on `ctnHint`", "inherited", "light, dark", "2 pages",
		"nearest token `--gray-light`",
		"`.widget-datagrid .pager`", "module `datawidgets`", "themesource/datawidgets/web/_grid.scss",
		"a pluggable widget's own CSS", "`/dist/widgets.css`",
		"`theme/web/_app.scss`",
		"accepted: traffic-light dots are decoration · `palette:#ef4444`",
		"DESIGN002",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	if n := strings.Count(out, "rule `.dots .dot:nth-child(1)`"); n != 1 {
		t.Errorf("one rule painting two widgets is one place to fix: named %d times", n)
	}
	// The colour used most widely comes first.
	if strings.Index(out, "`#c8c8c8`") > strings.Index(out, "`#ff8800`") {
		t.Errorf("rows are ordered by how many pages use the colour")
	}
}

func TestRenderUI_ThemeWithoutTokensHasNoPaletteToCheck(t *testing.T) {
	d := UIData{Modes: []string{"light"}, Pages: []UIPage{{Name: "Shop.Home", URL: "/", Status: UIPageChecked,
		UIModeResult: UIModeResult{Checked: 1, Passed: 1, Palette: &UIPalette{Tokens: 0, Painted: 5}}}}}
	doc, out := renderUIMarkdown(t, d, nil)
	for _, s := range doc.Stats {
		if s.Label == "colours off the palette, open" {
			t.Errorf("no palette, no count: %+v", s)
		}
	}
	if !strings.Contains(out, "declares no colour tokens") {
		t.Errorf("the page says the palette could not be checked")
	}
}

func withWidget(s UIPaletteSource, w string) UIPaletteSource {
	s.Widget = w
	return s
}
