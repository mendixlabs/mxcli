// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"sort"
	"strings"
	"testing"
)

// ako/mxcli#3301: after #2900 chart text is measured by its fill, but on real
// dashboards none of it was: every run was "undecided: positioned outside the
// viewport", 138 on one page. A Plotly chart draws its text in an absolutely
// positioned svg, so the walk takes its ground from what is painted under it
// on screen (#2836) — and below the first screen there is nothing on screen to
// ask. Atlas scrolls its content box, not the window, so that is most charts.
// The walk now scrolls such text into view, measures it, and scrolls back.
//
//   - chartLow:  a Plotly-like chart 1500 px down the scrolling body (Atlas
//     scrolls the body, not the window): its #444444 tick label on the white plot passes, its #cccccc
//     title over the white plot fails.
//   - chartDark: the case behind #2900, further down: light labels on a white
//     plot rect, in a dark card: fails.
//   - ctnFar:    a fixed caption off screen to the right that no scrolling
//     brings into view: still undecided, the control.
const offscreenSvgFixture = `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
html { height: 100%; overflow: hidden; }
body { margin: 0; height: 100%; overflow: auto; background: #ffffff; color: #14181f; font: 14px sans-serif; }
.spacer { height: 1500px; }
.js-plotly-plot { position: relative; width: 400px; height: 200px; margin: 8px; }
.main-svg { position: absolute; top: 0; left: 0; }
.card { background: #1b1b1c; color: #e6edf3; padding: 8px; }
.far { position: fixed; left: 3000px; top: 10px; }
</style></head><body><div class="mx-page">
<h1>Lake dashboard</h1>
<div class="spacer"></div>
<div class="js-plotly-plot mx-name-chartLow"><svg class="main-svg" width="400" height="200">
<rect class="bg" x="40" y="10" width="340" height="160" style="fill: rgb(255, 255, 255)"></rect>
<g class="xaxislayer-above"><g class="xtick"><text text-anchor="middle" x="0" y="190" transform="translate(120,0)" style="font-size: 12px; fill: rgb(68, 68, 68)">Jan</text></g></g>
<g class="infolayer"><g class="g-gtitle"><text x="200" y="40" text-anchor="middle" style="font-size: 14px; fill: rgb(204, 204, 204)">Water level</text></g></g>
</svg></div>
<div class="spacer"></div>
<div class="card"><div class="js-plotly-plot mx-name-chartDark"><svg class="main-svg" width="400" height="200">
<rect class="bg" x="0" y="0" width="400" height="200" style="fill: rgb(255, 255, 255)"></rect>
<g transform="translate(20,100)"><text style="font-size: 12px; fill: rgb(230, 237, 243)">Light label</text></g>
</svg></div></div>
<span class="far mx-name-ctnFar">Out of reach</span>
</div></body></html>`

func TestContrastWalk_ChartTextBelowTheFirstScreenIsMeasured(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/offscreen": offscreenSvgFixture})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/offscreen"}}, Contrast: true, ColorScheme: "light", WaitMs: 1000})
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
		if f.Text == "Light label" && (f.FG != "#e6edf3" || f.Ground != "#ffffff") {
			t.Errorf("the light label is its fill on the white plot: %+v", f)
		}
	}
	sort.Strings(failed)
	if got, want := strings.Join(failed, " | "), "chartDark:Light label | chartLow:Water level"; got != want {
		t.Errorf("failed = %q, want %q", got, want)
	}
	var unchecked []string
	for _, u := range c.Unchecked {
		unchecked = append(unchecked, u.Widget+":"+strings.Join(u.Why, ","))
	}
	if got, want := strings.Join(unchecked, " | "), "ctnFar:positioned outside the viewport"; got != want {
		t.Errorf("unchecked = %q, want %q", got, want)
	}
	// The heading and the dark tick label on the white plot.
	if c.Passed != 2 {
		t.Errorf("passed = %d, want 2", c.Passed)
	}
}
