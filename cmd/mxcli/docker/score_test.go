// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// scoreFixture plants what each part of the score counts against, next to its
// control: a theme with colour, type and spacing tokens; a background off the
// palette; text off the type scale and a margin off the spacing scale; a
// container whose content starts at 0, 2 and 10 px (a near miss and a ragged
// edge) beside one whose content starts at one edge, and a card whose image is
// full-bleed; a paragraph of 45-75 characters a line at 1.5 beside one of
// ~130 at 1.2; a second family and weight. Controls: a block centred by
// equal side margins (centring, not spacing), and a tile whose first row
// starts with an icon glyph, aligned with the value under it (a glyph is
// content to align, not text in a third family).
const scoreFixture = `<!doctype html><html><head><style>
:root { --ground: #ffffff; --ink: #222222; --brand: #2243ce;
  --font-size-default: 14px; --font-size-large: 18px;
  --spacing-small: 8px; --spacing-medium: 16px; }
html, body { margin: 0; }
body { background: var(--ground); color: var(--ink); font: 14px/1.5 Arial, sans-serif; }
p, div { margin: 0; }
.mx-page { background: var(--ground); }
.blk { margin-bottom: var(--spacing-medium); }
.hero { background: #ff00ff; height: 100px; width: 200px; }
.small13 { font-size: 13px; }
.off { margin-bottom: 13px; }
.measure { width: 380px; }
.wide { width: 1000px; line-height: 1.2; }
.mono { font-family: 'Courier New', monospace; font-weight: 700; }
.card { padding: var(--spacing-small); width: 300px; background: var(--brand); color: var(--ground); }
.card img { display: block; margin: 0 calc(-1 * var(--spacing-small)); width: 316px; height: 40px; }
</style></head><body><div class="mx-page">
<div class="blk hero mx-name-hero"></div>
<div class="blk small13 mx-name-txtSmall">Planted: text at 13 px, off the 14 and 18 px scale</div>
<div class="off mx-name-ctnOff">Planted: a 13 px margin, off the 8 and 16 px scale</div>
<div class="blk mx-name-ctnPull" style="margin-top: -5px">Planted: pulled up 5 px, off the scale by its size</div>
<div class="blk mx-name-ragged"><div>Planted: content at 0 px</div><div style="position: relative; left: 2px">two pixels in, a near miss</div><div style="position: relative; left: 10px">ten pixels in</div></div>
<div class="blk mx-name-aligned"><div>Control: content at 0 px</div><div>also at 0 px</div><div>and here</div></div>
<div class="blk card mx-name-card"><div>Control: a card whose image</div><img alt="" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"><div>runs edge to edge</div></div>
<p class="blk measure mx-name-measure">Control: a paragraph set at a comfortable measure, so that each of its lines holds somewhere between forty-five and seventy-five characters, with a line height of one and a half times its size.</p>
<p class="blk wide mx-name-wide">Planted: a paragraph a thousand pixels wide with a cramped line height, so its lines run to well over a hundred characters each and the eye loses its place going back to the start of the next line, which is what the measure guards against.</p>
<p class="blk"><span class="mono mx-name-code">a second family</span></p>
<div class="blk mx-name-title" style="width: 90px; line-height: 1.2">Control: a short title that wraps</div>
<div class="blk"><div class="mx-name-centred" style="width: calc(100% - 2px); margin-left: auto; margin-right: auto">Control: centred, by 1 px either side</div></div>
<div class="blk mx-name-tile"><div><span style="font-family: 'Material Symbols Outlined'">rocket_launch</span> DEPLOYED</div><div>38</div></div>
</div></body></html>`

func TestScoreWalk_MeasuresEachPlantedDefectAndNotItsControl(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/score": scoreFixture})
	sigs, err := ProbePages(ProbeOptions{
		Pages: []PageTarget{{URL: srv.URL + "/score"}},
		Score: true, ColorScheme: "light", WaitMs: 2000,
	})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	var m struct {
		FontScale  []float64 `json:"fontScale"`
		SpaceScale []float64 `json:"spaceScale"`
		Tokens     int       `json:"tokens"`
		Palette    struct {
			Cells, OnCells int
			Off            []struct{ Colour string }
		} `json:"palette"`
		Type struct {
			Chars, OnChars int
			Sizes          []struct {
				Px float64
				On bool
			}
		} `json:"type"`
		Faces struct {
			Families, Weights []struct{ Name string }
		} `json:"faces"`
		LineLength struct {
			Chars, InBand int
			Worst         []struct{ Widget string }
		} `json:"lineLength"`
		LineHeight struct {
			Chars, OK int
			Worst     []struct{ Widget string }
		} `json:"lineHeight"`
		Spacing struct {
			Values, OnValues int
			Off              []struct{ Px float64 }
		} `json:"spacing"`
		Alignment struct {
			Containers, Columns, Lines, Near int
			Worst                            []struct {
				Widget string
				Near   int
				At     []int
			}
		} `json:"alignment"`
		Density struct{ Cells, Total int } `json:"density"`
		Error   string                     `json:"error"`
	}
	if len(sigs[0].Score) == 0 {
		t.Fatalf("no score measures")
	}
	if err := json.Unmarshal(sigs[0].Score, &m); err != nil || m.Error != "" {
		t.Fatalf("measures: %v %s\n%s", err, m.Error, sigs[0].Score)
	}
	raw := string(sigs[0].Score)

	// The scales are the theme's tokens, resolved to px.
	if got := floats(m.FontScale); got != "14 18" {
		t.Errorf("font scale = %s, want 14 18", got)
	}
	if got := floats(m.SpaceScale); got != "8 16" {
		t.Errorf("spacing scale = %s, want 8 16", got)
	}
	// Palette: the magenta hero is off; the white page, the brand card and the
	// ink text are tokens.
	if len(m.Palette.Off) != 1 || m.Palette.Off[0].Colour != "#ff00ff" || m.Palette.OnCells == 0 || m.Palette.OnCells >= m.Palette.Cells {
		t.Errorf("palette: %+v", m.Palette)
	}
	// Type: 13 px is off the scale, 14 px on it.
	var off []string
	for _, s := range m.Type.Sizes {
		if !s.On {
			off = append(off, floats([]float64{s.Px}))
		}
	}
	if strings.Join(off, " ") != "13" || m.Type.OnChars == 0 || m.Type.OnChars >= m.Type.Chars {
		t.Errorf("type: %+v", m.Type)
	}
	// Spacing: the 13 px margin and the -5 px one (by its size); not the 8
	// and 16 px ones, not the image's
	// negative 8 px margins (on the scale), and not the centred block's
	// equal side margins.
	var sp []string
	for _, o := range m.Spacing.Off {
		sp = append(sp, floats([]float64{o.Px}))
	}
	if sort.Strings(sp); strings.Join(sp, " ") != "13 5" {
		t.Errorf("spacing off = %+v, want 13 and 5 px", m.Spacing.Off)
	}
	// Typefaces: Arial and Courier New; 400 and 700 — not the icon font.
	if len(m.Faces.Families) != 2 || len(m.Faces.Weights) != 2 {
		t.Errorf("faces: %+v", m.Faces)
	}
	// Alignment: the ragged container, its lines at 0, 2 and 10 px with one
	// near miss; not the aligned one, not the card with a full-bleed image,
	// not the tile whose header starts with an icon.
	if len(m.Alignment.Worst) != 1 || m.Alignment.Worst[0].Widget != "ragged" || m.Alignment.Worst[0].Near != 1 ||
		ints(m.Alignment.Worst[0].At) != "0 2 10" {
		t.Errorf("alignment worst = %+v, want ragged at 0 2 10 with one near miss", m.Alignment.Worst)
	}
	// Line length and height: the wide paragraph, not the measured one, and
	// not a short title that wraps (not a paragraph).
	if len(m.LineLength.Worst) != 1 || m.LineLength.Worst[0].Widget != "wide" || m.LineLength.InBand == 0 {
		t.Errorf("line length: %+v", m.LineLength)
	}
	if len(m.LineHeight.Worst) != 1 || m.LineHeight.Worst[0].Widget != "wide" || m.LineHeight.OK == 0 {
		t.Errorf("line height: %+v", m.LineHeight)
	}
	// Density: the page's own region draws a background but is not an
	// object on the page.
	if m.Density.Total == 0 || m.Density.Cells == 0 || m.Density.Cells >= m.Density.Total {
		t.Errorf("density: %+v", m.Density)
	}
	if t.Failed() {
		t.Logf("measures: %s", raw)
	}
}

func floats(xs []float64) string {
	var s []string
	for _, x := range xs {
		s = append(s, strings.TrimSuffix(strings.TrimRight(strings.TrimRight(jsonNum(x), "0"), "."), "."))
	}
	return strings.Join(s, " ")
}

func jsonNum(x float64) string { b, _ := json.Marshal(x); return string(b) }

func ints(xs []int) string {
	var s []string
	for _, x := range xs {
		s = append(s, jsonNum(float64(x)))
	}
	return strings.Join(s, " ")
}
