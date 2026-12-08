// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// journeyStartFixture has no content of its own: a button replaces the body
// with darkFixture's page, the way a Mendix page with a parameter is reached
// — by a click, with no URL that loads it.
const journeyStartFixture = `<!doctype html><html><head></head><body>
<button id="go" onclick="fetch('/dark').then(r => r.text()).then(h => { document.open(); document.write(h); document.close(); })">Open</button>
</body></html>`

// journeyScript plays a journey: it opens the start page in a colour scheme, at a
// phone width, scrolled down, clicks through to the page, and calls the probe
// twice for it (a second step on the same page). It prints the page's state
// after the probe, which must be what it was before.
const journeyScript = `
const { chromium } = require('playwright');
const [,, url, probePath, scheme] = process.argv;
(async () => {
  const launch = process.env.MXCLI_CHROMIUM ? { executablePath: process.env.MXCLI_CHROMIUM } : {};
  const b = await chromium.launch(launch);
  const p = await b.newPage({ viewport: { width: 500, height: 400 } });
  await p.emulateMedia({ colorScheme: scheme });
  await p.goto(url);
  await p.click('#go');
  await p.waitForSelector('.mx-name-ctnFollows');
  await p.evaluate(() => { document.body.style.height = '3000px'; window.scrollTo(0, 200); });
  const state = () => p.evaluate(() => ({
    width: window.innerWidth, scrollY: window.scrollY,
    dark: window.matchMedia('(prefers-color-scheme: dark)').matches,
    themeDark: document.documentElement.classList.contains('theme-dark'),
    styles: document.querySelectorAll('style').length,
  }));
  const before = await state();
  const { probe } = require(probePath);
  await probe(p, ['Shop.Home', 'Shop.Order_Edit'], { journey: 'Order', step: 'edit' });
  await probe(p, ['Shop.Order_Edit'], { journey: 'Order', step: 'save' });
  console.log(JSON.stringify({ before, after: await state() }));
  await b.close();
})().catch(e => { console.error(e); process.exit(1); });
`

// The journey's colour scheme is put back whichever it was: the walks end
// in dark mode, and start in light.
func TestJourneyProbe_MeasuresTheOpenPageAndPutsItBack(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/start": journeyStartFixture, "/dark": darkFixture})
	for _, scheme := range []string{"dark", "light"} {
		t.Run(scheme, func(t *testing.T) { journeyProbeRun(t, srv.URL, scheme) })
	}
}

func journeyProbeRun(t *testing.T, base, scheme string) {
	dir := t.TempDir()
	probePath := filepath.Join(dir, "ui-probe.cjs")
	if err := WriteJourneyProbe(probePath, ProbeOptions{
		Contrast: true, Dark: true, Palette: true, Layout: []int{1280, 390}, Score: true, Wcag: true,
		Focus: true, StretchText: true, PageShot: true, WaitMs: 2000,
	}); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "journey.cjs")
	if err := os.WriteFile(script, []byte(journeyScript), 0o600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "ui.jsonl")
	node := resolveNodeForScript("")
	cmd := exec.Command(node, script, base+"/start", probePath, scheme)
	env := append(os.Environ(), "NODE_PATH="+playwrightNodePath(node), "MXCLI_UI_LOG="+logPath)
	if hs := headlessShellPath(); hs != "" {
		env = append(env, "MXCLI_CHROMIUM="+hs)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("journey: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var st struct{ Before, After map[string]any }
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &st); err != nil {
		t.Fatalf("journey output: %v\n%s", err, out)
	}
	for k, v := range st.Before {
		if st.After[k] != v {
			t.Errorf("the probe left %s at %v, the journey had %v", k, st.After[k], v)
		}
	}

	probes, err := ReadJourneyProbes(logPath)
	if err != nil {
		t.Fatal(err)
	}
	// Once per page: the second step on it is not measured again.
	if len(probes) != 1 {
		t.Fatalf("%d lines, want 1: %+v", len(probes), probes)
	}
	jp := probes[0]
	if jp.Error != "" {
		t.Fatalf("probe error: %s", jp.Error)
	}
	if jp.Page != "Shop.Order_Edit" || jp.Journey != "Order" || jp.Step != "edit" || !strings.HasSuffix(jp.URL, "/start") {
		t.Errorf("line = page %q journey %q step %q url %q", jp.Page, jp.Journey, jp.Step, jp.URL)
	}
	s := jp.Signals
	if s.Unsettled {
		t.Errorf("the page settled: %+v", s.PendingRequests)
	}
	// The walks ran on the page as it stands, in light mode first though the
	// journey had it dark: the same two planted failures as the URL probe finds.
	if s.Contrast == nil || s.ContrastDark == nil || s.Contrast.Error != "" || s.ContrastDark.Error != "" {
		t.Fatalf("both modes measured: %+v %+v", s.Contrast, s.ContrastDark)
	}
	if s.Contrast.FailedCount != 0 {
		t.Errorf("light mode has no failure: %+v", s.Contrast.Failed)
	}
	var failed []string
	for _, f := range s.ContrastDark.Failed {
		failed = append(failed, f.Widget)
	}
	sort.Strings(failed)
	if got, want := strings.Join(failed, " "), "ctnLiteralGround ctnLiteralText"; got != want {
		t.Errorf("dark failures = %q, want %q", got, want)
	}
	if len(s.Layout) != 2 || s.Palette == nil || len(s.Score) == 0 || len(s.Wcag) == 0 {
		t.Errorf("layout %d widths, palette %v, score %d bytes, wcag %d bytes", len(s.Layout), s.Palette != nil, len(s.Score), len(s.Wcag))
	}
	// The walks that act on the page, and the baseline screenshot, are off.
	if strings.Contains(string(s.Wcag), `"focusWalked":true`) || s.LayoutStretched != nil || s.PageShot != nil {
		t.Errorf("focus walk, stretched text or page shot ran: wcag %s", s.Wcag)
	}
}

// Without $MXCLI_UI_LOG the probe does nothing: a journey keeps the line
// when it runs for another report.
func TestJourneyProbe_ModuleLoads(t *testing.T) {
	node := resolveNodeForScript("")
	if node == "" {
		t.Skip("node not found")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "ui-probe.cjs")
	if err := WriteJourneyProbe(p, ProbeOptions{Contrast: true}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "-e", "require(process.argv[1]).probe({}, ['A.B'], {}).then(() => console.log('ok'))", p)
	cmd.Env = append(os.Environ(), "MXCLI_UI_LOG=")
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("%v: %s", err, out)
	}
}
