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

// ako/mxcli#2836: the walk composited a text run's ground from its DOM
// ancestors. Text in a fixed or absolutely positioned element is painted over
// whatever lies under it on screen, not over the box it was written in: a race
// title fixed over Atlas's dark top bar, written inside a white panel, measured
// 1.00 and 1.56:1 where it reads at about 11:1.
//
//   - ttlOverBar:    light text, fixed over the dark bar, written in a white
//     panel. Passes (the report said fail).
//   - ttlAbsOverBox: absolute, over a dark sibling box, inside a white card.
//     Passes.
//   - ttlOverPage:   the reverse — written inside a dark box, fixed out over the
//     light page. Fails (the report said pass).
//   - ctnStatic:     the control: static light grey in the white panel. Fails,
//     both before and after.
const positionedFixture = `<!doctype html><html><head><meta charset="utf-8"><style>
body { margin: 0; background: #f4f6f8; color: #14181f; font: 14px sans-serif; }
.bar { position: fixed; top: 0; left: 0; right: 0; height: 60px; background: #12171e; z-index: 100; }
.panel { margin-top: 80px; background: #ffffff; padding: 8px; }
.title { position: fixed; top: 8px; left: 16px; z-index: 110; }
.card { position: relative; background: #ffffff; height: 80px; margin-top: 8px; }
.dark { position: absolute; left: 0; top: 0; width: 300px; height: 40px; background: #12171e; }
.over { position: absolute; left: 8px; top: 10px; }
.darkbox { background: #12171e; margin-top: 8px; height: 20px; }
.out { position: fixed; left: 400px; top: 300px; }
</style></head><body><div class="mx-page">
<div class="bar mx-name-topbar"></div>
<div class="panel"><div class="mx-name-dvRace">
  <div class="title"><span class="mx-name-ttlOverBar" style="color:#c8d0da">United Arab Emirates · Practice 2</span></div>
  <div class="mx-name-ctnStatic" style="color:#c8d0da">Control: light grey on the white panel</div>
</div></div>
<div class="card"><div class="dark"></div><span class="over mx-name-ttlAbsOverBox" style="color:#ffffff">White over the dark box</span></div>
<div class="darkbox"><span class="out mx-name-ttlOverPage" style="color:#e6edf3">Pale text fixed out over the page</span></div>
</div></body></html>`

func TestContrastWalk_PositionedTextIsMeasuredOverWhatIsPaintedUnderIt(t *testing.T) {
	if resolveNodeForScript("") == "" {
		t.Skip("node not found")
	}
	if err := exec.Command(resolveNodeForScript(""), "-e", "require('playwright')").Run(); err != nil {
		t.Skip("playwright not installed for node")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(positionedFixture))
	}))
	defer srv.Close()

	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL}}, Contrast: true, ColorScheme: "light", WaitMs: 1000})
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
	if got, want := strings.Join(failed, " "), "ctnStatic ttlOverPage"; got != want {
		t.Errorf("failed = %q, want %q\n%+v", got, want, c.Failed)
	}
	for _, f := range c.Failed {
		if f.Widget == "ttlOverPage" && f.Ground != "#f4f6f8" {
			t.Errorf("ttlOverPage measured over %s, want the page #f4f6f8 it is painted on", f.Ground)
		}
	}
	if c.Passed != 2 {
		t.Errorf("passed = %d, want 2 (the title over the bar, the text over the dark box)", c.Passed)
	}
	if len(c.Unchecked) != 0 {
		t.Errorf("unchecked = %+v, want none", c.Unchecked)
	}
}
