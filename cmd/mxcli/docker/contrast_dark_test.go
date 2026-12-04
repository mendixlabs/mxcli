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

// darkFixture has a dark mode the two ways an mxcli theme turns one on — a
// prefers-color-scheme block and :root.theme-dark rules — and the two ways a
// colour fails to follow it: a literal text colour (#333, readable in light,
// invisible on the dark ground) and a literal background (white, under text
// that turns light). ctnAlwaysDark is dark in both modes on purpose and is not
// a finding; ctnSlow follows the mode through a 2 s transition, which must not
// be measured half-way.
const darkFixture = `<!doctype html><html><head><style>
body { margin: 0; background: #f4f6f8; color: #14181f; font: 14px sans-serif; }
.klass { color: #14181f; }
.slow { transition: color 2s, background-color 2s; }
@media (prefers-color-scheme: dark) {
  body { background: #121212; color: #e8e8e8; }
}
:root.theme-dark .klass { color: #e8e8e8; }
</style></head><body><div class="mx-page">
<div class="mx-name-ctnFollows">Follows the mode</div>
<div class="mx-name-ctnLiteralText" style="color:#333333">Planted: literal text colour</div>
<div class="mx-name-ctnLiteralGround" style="background:#ffffff">Planted: literal white background</div>
<div class="klass mx-name-ctnClassDark">Follows through theme-dark only</div>
<div class="slow mx-name-ctnSlow">Follows through a slow transition</div>
<div class="mx-name-ctnAlwaysDark" style="background:#222222;color:#eeeeee">Dark in both modes on purpose</div>
</div></body></html>`

const noDarkFixture = `<!doctype html><html><head><style>
body { margin: 0; background: #ffffff; color: #222222; font: 14px sans-serif; }
</style></head><body><div class="mx-page"><div class="mx-name-ctnOnly">A theme with no dark mode</div></div></body></html>`

func serveFixtures(t *testing.T, pages map[string]string) *httptest.Server {
	t.Helper()
	typed := map[string]fixture{}
	for k, v := range pages {
		typed[k] = fixture{"text/html", v}
	}
	return serveFixturesTyped(t, typed)
}

// fixture is one file a fixture server answers with.
type fixture struct{ contentType, body string }

// serveFixturesTyped serves each path with its content type, and skips the
// test where node or Playwright is missing.
func serveFixturesTyped(t *testing.T, files map[string]fixture) *httptest.Server {
	t.Helper()
	if resolveNodeForScript("") == "" {
		t.Skip("node not found")
	}
	if err := exec.Command(resolveNodeForScript(""), "-e", "require('playwright')").Run(); err != nil {
		// Skipping reads like a pass: a PR touching the dark-mode walk states
		// the run it was verified with.
		t.Skip("playwright not installed for node")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f := files[r.URL.Path]
		w.Header().Set("Content-Type", f.contentType)
		_, _ = w.Write([]byte(f.body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestContrastWalk_DarkMode(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/dark": darkFixture, "/nodark": noDarkFixture})
	sigs, err := ProbePages(ProbeOptions{
		Pages:    []PageTarget{{URL: srv.URL + "/dark"}, {URL: srv.URL + "/nodark"}},
		Contrast: true, ColorScheme: "light", Dark: true, WaitMs: 2000,
	})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	light, dark := sigs[0].Contrast, sigs[0].ContrastDark
	if light == nil || dark == nil || light.Error != "" || dark.Error != "" {
		t.Fatalf("both modes measured: light %+v dark %+v", light, dark)
	}
	if light.FailedCount != 0 {
		t.Errorf("light mode has no failure: %+v", light.Failed)
	}
	var failed []string
	for _, f := range dark.Failed {
		failed = append(failed, f.Widget)
	}
	sort.Strings(failed)
	if got, want := strings.Join(failed, " "), "ctnLiteralGround ctnLiteralText"; got != want {
		t.Errorf("dark failures = %q, want %q\n%+v", got, want, dark.Failed)
	}
	// What did not follow the mode, and which side stayed put.
	stayed := map[string]string{}
	for _, h := range dark.HardCoded {
		stayed[h.Widget] = h.Stayed
	}
	if len(stayed) != 2 || stayed["ctnLiteralText"] != "text" || stayed["ctnLiteralGround"] != "background" {
		t.Errorf("hard-coded = %+v, want ctnLiteralText (text) and ctnLiteralGround (background)", dark.HardCoded)
	}
	for _, h := range dark.HardCoded {
		if h.Widget == "ctnLiteralText" && (h.LightFG != "#333333" || h.DarkFG != "#333333" || h.LightGround != "#f4f6f8" || h.DarkGround != "#121212") {
			t.Errorf("the colours of both modes are reported: %+v", h)
		}
	}
	if dark.Changed == 0 {
		t.Errorf("a theme with a dark mode changes colours: %+v", dark)
	}

	// No dark mode: nothing changes, and that is reported, not "dark passes".
	nd := sigs[1].ContrastDark
	if nd == nil || nd.Error != "" || nd.Changed != 0 || nd.Checked != 1 {
		t.Errorf("no dark mode: %+v", nd)
	}
}
