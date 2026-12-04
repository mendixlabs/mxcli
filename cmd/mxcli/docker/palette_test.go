// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"sort"
	"strings"
	"testing"
)

// paletteFixture declares a palette as custom properties on :root — what
// Atlas 3 and an mxcli theme publish — and paints colours four ways: from a
// token (on palette), a token at half opacity (on palette: a tint), and three
// literals the theme does not declare, set inline on a container whose text
// inherits it, in a rule of the page's own stylesheet, and in a widget's
// separately served stylesheet. The badge's background has two rules; the more
// specific one wins, and is the one named. A color-mix() token is on the palette.
const paletteFixture = `<!doctype html><html><head>
<link rel="stylesheet" href="/widgets/fancy.css">
<style>
:root { --brand: #264ae5; --text: #14181f; --ground: #f4f6f8; --spacing: 8px;
  --brand-hover: color-mix(in srgb, var(--brand), #000000 10%);
  --line: color-mix(in srgb, #000000, #cccccc 50%); }
body { margin: 0; background: var(--ground); color: var(--text); font: 14px sans-serif; }
.mx-name-badge { background: #abcdef; }
span.badge { background: #123456; color: #ffffff; }
</style></head><body><div class="mx-page">
<div class="mx-name-ctnBrand" style="background: var(--brand); color: var(--ground)">Brand button</div>
<div class="mx-name-btnHover" style="background: var(--brand-hover); color: var(--ground)">Atlas 3 hover token</div>
<div class="mx-name-ctnRuled" style="border: 1px solid #666666">A literal #666666, which --line computes to</div>
<div class="mx-name-ctnTint" style="background: rgba(38, 74, 229, 0.5)">Brand at half opacity</div>
<div class="mx-name-ctnInline" style="color: #c8c8c8"><span class="mx-name-txtInherits">Inherits an inline grey</span></div>
<span class="badge mx-name-badge">Badge</span>
<div class="fancy mx-name-wdFancy">Widget with its own colour</div>
</div></body></html>`

const paletteWidgetCSS = `.fancy { border: 1px solid #ff8800; }`

const noTokensFixture = `<!doctype html><html><head><style>
body { margin: 0; background: #ffffff; color: #222222; font: 14px sans-serif; }
</style></head><body><div class="mx-page"><div class="mx-name-ctnOnly">A theme with no tokens</div></div></body></html>`

func TestPaletteWalk_OffPaletteColoursAndWhereTheyAreSet(t *testing.T) {
	srv := serveFixturesTyped(t, map[string]fixture{
		"/pal":               {"text/html", paletteFixture},
		"/widgets/fancy.css": {"text/css", paletteWidgetCSS},
		"/notokens":          {"text/html", noTokensFixture},
	})
	sigs, err := ProbePages(ProbeOptions{
		Pages:   []PageTarget{{URL: srv.URL + "/pal"}, {URL: srv.URL + "/notokens"}},
		Palette: true, ColorScheme: "light", WaitMs: 2000,
	})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	pal := sigs[0].Palette
	if pal == nil || pal.Error != "" {
		t.Fatalf("no palette result: %+v", pal)
	}
	// --spacing is not a colour; the other five are. --brand-hover and
	// --line are color-mix(), which the browser computes as color(srgb …),
	// not rgb(): Atlas 3 declares 180 of these. The literal #666666 border is
	// rgb() and --line is color(srgb 0.4 …), the same colour: on the palette.
	// The planted off-palette list below is what fails if it is not.
	if pal.Tokens != 5 {
		t.Errorf("colour tokens = %d, want 5", pal.Tokens)
	}
	var off []string
	by := map[string]PaletteColour{}
	for _, c := range pal.Off {
		off = append(off, c.Colour)
		by[c.Colour] = c
	}
	sort.Strings(off)
	// #c8c8c8 text, #123456 badge ground, #ffffff badge text, #ff8800 border.
	if got, want := strings.Join(off, " "), "#123456 #c8c8c8 #ff8800 #ffffff"; got != want {
		t.Errorf("off-palette = %q, want %q", got, want)
	}
	if pal.Tint == 0 {
		t.Errorf("a token at half opacity is on the palette, as a tint: %+v", pal)
	}
	want := map[string]struct{ kind, widget, sheet, selector, prop string }{
		// The text inherits the colour; the source is the container's inline style.
		"#c8c8c8": {"inline", "ctnInline", "", "", "color"},
		"#123456": {"rule", "badge", "", "span.badge", "background"},
		"#ff8800": {"rule", "wdFancy", "/widgets/fancy.css", ".fancy", "border"},
	}
	for colour, w := range want {
		c, ok := by[colour]
		if !ok || len(c.Examples) == 0 {
			t.Errorf("%s: no example", colour)
			continue
		}
		e := c.Examples[0]
		if e.Prop != w.prop || e.Source.Kind != w.kind || e.Source.Widget != w.widget || !strings.HasSuffix(e.Source.Sheet, w.sheet) || e.Source.Selector != w.selector {
			t.Errorf("%s: example %+v, want %+v", colour, e, w)
		}
	}
	// The badge carries two off-palette colours, text and background: each
	// is attributed, though both are one element.
	if c, ok := by["#ffffff"]; !ok || len(c.Examples) == 0 || c.Examples[0].Source.Kind != "rule" || c.Examples[0].Source.Selector != "span.badge" {
		t.Errorf("#ffffff on the badge: %+v", c)
	}
	if s := by["#c8c8c8"].Examples[0].Source; !s.Inherited {
		t.Errorf("#c8c8c8 reaches the text by inheritance: %+v", s)
	}

	// A theme that declares no colour tokens has no palette to check against.
	if np := sigs[1].Palette; np == nil || np.Tokens != 0 || len(np.Off) != 0 {
		t.Errorf("no tokens: nothing is off a palette that does not exist: %+v", np)
	}
}
