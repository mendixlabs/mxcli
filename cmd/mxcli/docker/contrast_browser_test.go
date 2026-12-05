// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sort"
	"strings"
	"testing"
)

// contrastFixture is the spike's planted page as static HTML, with the cases
// the DOM side decides before any colour maths: hidden, clipped out of view,
// inactive, and over an image. Text scrolled out of view in a scrolling box
// (Atlas's body scrolls, not the window) is still on the page and measured.
// Atlas 3 builds its hover and tint tokens with color-mix(), which the
// browser reports as color(srgb …), not rgb(): its primary button is one.
// Every widget carries Mendix's mx-name-* class, which is how a failure is
// named.
const contrastFixture = `<!doctype html><html><head><style>
body { margin: 0; background: #f4f6f8; color: #14181f; font: 14px sans-serif; }
.rail { width: 48px; overflow: hidden; white-space: nowrap; }
.rail span { margin-left: 60px; color: #eeeeee; }
.scrollY { height: 40px; overflow-y: auto; }
.scrollX { width: 120px; overflow-x: auto; white-space: nowrap; }
</style></head><body><div class="mx-page">
<div class="mx-name-ctnControl">Control: dark grey on the page ground</div>
<div class="mx-name-ctnLowGrey" style="color:#c8c8c8">Planted: light grey</div>
<div class="mx-name-ctnLarge" style="color:#949494;font-size:24px;font-weight:bold">Planted: large mid grey</div>
<div class="mx-name-ctnDark" style="background:#222222"><span class="mx-name-dtDarkLow">Planted: default text on #222</span></div>
<div class="mx-name-ctnOpacity" style="opacity:.35">Planted: under opacity .35</div>
<div class="mx-name-ctnHidden" style="display:none;color:#eeeeee">Planted: hidden</div>
<div class="rail mx-name-sidebar"><span>Planted: clipped out of the rail</span></div>
<div class="scrollY"><div style="height:400px"></div><div class="mx-name-ctnBelowFold" style="color:#c8c8c8">Planted: below the fold of a scrolling box</div></div>
<div class="scrollX"><span style="margin-left:400px" class="mx-name-ctnScrolledRight"><span style="color:#c8c8c8">Planted: scrolled off to the side</span></span></div>
<span class="mx-name-icnFaint" style="font-family:'Material Symbols Outlined';color:#888888">home</span>
<span class="glyphicon mx-name-icnLow" style="font-family:'Glyphicons Halflings';color:#c8c8c8">trash</span>
<a class="mx-link disabled mx-name-navCheckout" style="opacity:.4">Planted: inactive link</a>
<button class="mx-name-btnMix" style="background: color-mix(in srgb, #ffffff, #000000 10%); color: #ffffff; border: 0">Planted: white on a color-mix() ground</button>
<div class="mx-name-ctnHero" style="background-image:url(data:image/gif;base64,R0lGODlhAQABAAAAACw=);color:#fff">Planted: over an image</div>
</div></body></html>`

func TestContrastWalk_InTheBrowser(t *testing.T) {
	if resolveNodeForScript("") == "" {
		t.Skip("node not found")
	}
	if err := exec.Command(resolveNodeForScript(""), "-e", "require('playwright')").Run(); err != nil {
		// Without Playwright this skips, which reads like a pass: a PR that
		// touches the walk states the run it was verified with.
		t.Skip("playwright not installed for node")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(contrastFixture))
	}))
	defer srv.Close()

	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL}}, Contrast: true, ColorScheme: "light", WaitMs: 2000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	c := sigs[0].Contrast
	if c == nil || c.Error != "" {
		t.Fatalf("no contrast result: %+v", c)
	}
	var failed []string
	for _, f := range c.Failed {
		failed = append(failed, f.Widget)
	}
	sort.Strings(failed)
	if got, want := strings.Join(failed, " "), "btnMix ctnBelowFold ctnLarge ctnLowGrey ctnOpacity ctnScrolledRight dtDarkLow icnLow"; got != want {
		t.Errorf("failed widgets = %q, want %q\n%+v", got, want, c.Failed)
	}
	// An icon glyph is non-text (WCAG 1.4.11): 3:1, so the faint icon at
	// 3.27:1 passes where text of that colour would not.
	if c.Passed != 2 {
		t.Errorf("passed = %d, want 2 (the control and the faint icon)", c.Passed)
	}
	if len(c.Unchecked) != 1 || c.Unchecked[0].Widget != "ctnHero" {
		t.Errorf("unchecked = %+v, want the text over the image", c.Unchecked)
	}
	for k, want := range map[string]int{"hidden": 0, "clipped": 1, "inactive": 1} {
		if c.Skipped[k] != want {
			t.Errorf("skipped[%s] = %d, want %d (%v)", k, c.Skipped[k], want, c.Skipped)
		}
	}
	for _, f := range c.Failed {
		if f.Widget == "ctnLarge" && (!f.Large || f.Need != 3) {
			t.Errorf("24px bold is large text: %+v", f)
		}
		if f.Widget == "icnLow" && (!f.Icon || f.Need != 3) {
			t.Errorf("an icon font glyph is an icon needing 3:1: %+v", f)
		}
		if f.Widget != "icnLow" && f.Icon {
			t.Errorf("text is not an icon: %+v", f)
		}
		if f.Widget == "ctnOpacity" && f.Ratio != 2.19 {
			t.Errorf("group opacity ratio = %.2f, want 2.19 (axe)", f.Ratio)
		}
	}
}
