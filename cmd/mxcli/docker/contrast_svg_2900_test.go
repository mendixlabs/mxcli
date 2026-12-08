// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"sort"
	"strings"
	"testing"
)

// ako/mxcli#2900: SVG text is painted with its fill, not with the CSS color it
// inherits, and over the shapes drawn before it in its svg, not only over the
// boxes it sits in. A chart (Plotly) in a dark card, its labels #555 on a
// white plot, was measured with the card's #e6edf3 on white: 1.18:1, 79 times
// on one dashboard, where it reads at 7.5:1.
//   - chartA: #555 on a white svg — passes (7.5:1).
//   - chartB: #cccccc on a white svg — fails, with its fill as the text.
//   - chartC: a transparent svg on the dark card with a white plot rect: the
//     label on the rect passes; the one beside it, over the card, fails.
//   - chartD: outlined text, no fill, a white stroke on the dark card — the
//     stroke paints it, so it passes.
//   - chartE: a gradient fill — not decided.
//   - chartF: #cccccc on a white svg, with a dark rect drawn after it, over
//     it: what is painted over text is the layout check's (covered), never
//     its background, so it fails on white as chartB does.
const svgFixture = `<!doctype html><html><head><meta charset="utf-8"><style>
body { margin: 0; background: #ffffff; font: 14px sans-serif; }
.card { background: #1b1b1c; color: #e6edf3; padding: 8px; }
svg { display: block; margin: 4px; font: 14px sans-serif; }
</style></head><body><div class="mx-page"><div class="card">
<svg class="mx-name-chartA" width="300" height="40" style="background: rgb(255, 255, 255)"><text x="8" y="24" style="fill: rgb(85, 85, 85)">Werkplek-beschikbaarheid</text></svg>
<svg class="mx-name-chartB" width="300" height="40" style="background: rgb(255, 255, 255)"><text x="8" y="24" style="fill: rgb(204, 204, 204)">Faint axis label</text></svg>
<svg class="mx-name-chartC" width="400" height="40"><rect x="0" y="0" width="200" height="40" style="fill: rgb(255, 255, 255)"></rect><g><text x="8" y="24" style="fill: rgb(85, 85, 85)">On the plot</text></g><text x="240" y="24" style="fill: rgb(85, 85, 85)">Off the plot</text></svg>
<svg class="mx-name-chartD" width="300" height="40"><text x="8" y="28" style="fill: none; stroke: rgb(255, 255, 255); font-size: 24px">Outlined</text></svg>
<svg class="mx-name-chartE" width="300" height="40"><defs><linearGradient id="g"><stop offset="0" stop-color="#ffffff"></stop><stop offset="1" stop-color="#888888"></stop></linearGradient></defs><text x="8" y="24" fill="url(#g)">Gradient fill</text></svg>
<svg class="mx-name-chartF" width="300" height="40" style="background: rgb(255, 255, 255)"><text x="8" y="24" style="fill: rgb(204, 204, 204)">Covered label</text><rect x="0" y="0" width="300" height="40" style="fill: rgb(27, 27, 28)"></rect></svg>
</div></div></body></html>`

func TestContrastWalk_SvgTextIsMeasuredByItsFillOverItsShapes(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/svg": svgFixture})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/svg"}}, Contrast: true, ColorScheme: "light", WaitMs: 1000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	c := sigs[0].Contrast
	if c == nil || c.Error != "" {
		t.Fatalf("no contrast result: %+v", c)
	}
	var failed []string
	for _, f := range c.Failed {
		failed = append(failed, f.Widget+":"+f.Text)
		switch f.Text {
		case "Faint axis label":
			if f.FG != "#cccccc" || f.Ground != "#ffffff" {
				t.Errorf("the faint label is its fill on the white chart: %+v", f)
			}
		case "Covered label":
			if f.Ground != "#ffffff" {
				t.Errorf("a shape drawn after the label is not its background: %+v", f)
			}
		case "Off the plot":
			if f.FG != "#555555" || f.Ground != "#1b1b1c" {
				t.Errorf("the label off the plot is its fill on the dark card: %+v", f)
			}
		}
	}
	sort.Strings(failed)
	if got, want := strings.Join(failed, " | "), "chartB:Faint axis label | chartC:Off the plot | chartF:Covered label"; got != want {
		t.Errorf("failed = %q, want %q", got, want)
	}
	// Passed: the grey label on the white chart, the label on the white
	// plot rect, the outlined text.
	if c.Passed != 3 {
		t.Errorf("passed = %d, want 3", c.Passed)
	}
	var unchecked []string
	for _, u := range c.Unchecked {
		unchecked = append(unchecked, u.Widget+":"+strings.Join(u.Why, ","))
	}
	if got := strings.Join(unchecked, " "); got != "chartE:gradient fill" {
		t.Errorf("unchecked = %q, want the gradient fill only", got)
	}
}
