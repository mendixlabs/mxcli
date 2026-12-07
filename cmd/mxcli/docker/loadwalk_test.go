// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// shiftFixture plants what the load walk reads: a large heading (the LCP), one
// runtime call (/xas/), and a banner inserted 300 ms in, above the content,
// which pushes mx-name-content down — a layout shift with no input before it.
const shiftFixture = `<!doctype html><html><head><style>
body { margin: 0; font: 16px sans-serif; }
.hero { font-size: 64px; margin: 0; }
.mx-name-content { width: 600px; border: 1px solid #888; padding: 8px; }
</style></head><body><div class="mx-page">
<div class="mx-name-slot"></div>
<div class="mx-name-content"><h1 class="hero mx-name-hero">Planted largest paint</h1><p>Body text below.</p></div>
</div><script>
fetch('/xas/', { method: 'POST' });
setTimeout(() => {
  const b = document.createElement('div');
  b.className = 'mx-name-banner';
  b.style.height = '200px';
  b.textContent = 'Late banner';
  document.querySelector('.mx-name-slot').appendChild(b);
}, 300);
</script></body></html>`

const stillFixture = `<!doctype html><html><body><div class="mx-page"><p class="mx-name-only">Nothing moves here.</p></div></body></html>`

func TestLoadWalk_URLPages(t *testing.T) {
	srv := serveFixturesTyped(t, map[string]fixture{
		"/shift": {"text/html", shiftFixture}, "/still": {"text/html", stillFixture},
		"/xas/": {"application/json", `{}`},
	})
	sigs, err := ProbePages(ProbeOptions{
		Pages: []PageTarget{{URL: srv.URL + "/shift"}, {URL: srv.URL + "/still"}},
		Load:  true, WaitMs: 3000,
	})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	l := sigs[0].Load
	if l == nil || l.Error != "" {
		t.Fatalf("load = %+v", l)
	}
	if l.Since != "load" || !l.Cold || l.LCPMs <= 0 || l.FCPMs <= 0 || l.LCPWidget != "hero" {
		t.Errorf("since %q cold %v fcp %d lcp %d by %q", l.Since, l.Cold, l.FCPMs, l.LCPMs, l.LCPWidget)
	}
	// Ready is after the banner went in, not when the shell mounted.
	if l.ReadyMs < 300 {
		t.Errorf("ready %d ms, before the banner", l.ReadyMs)
	}
	if l.CLS < 0.02 || len(l.ShiftWidgets) == 0 || l.ShiftWidgets[0].Widget != "content" {
		t.Errorf("cls %v by %+v", l.CLS, l.ShiftWidgets)
	}
	if l.Requests != 2 || l.Xas != 1 || l.WeightBytes <= 0 {
		t.Errorf("requests %d xas %d weight %d", l.Requests, l.Xas, l.WeightBytes)
	}
	s := sigs[1].Load
	if s == nil || s.Cold || s.CLS != 0 || len(s.ShiftWidgets) != 0 || s.Xas != 0 {
		t.Errorf("a still page: %+v", s)
	}
}

// loadStartFixture is a page a journey clicks through: each button makes
// runtime calls; the two-call one also, 700 ms later (past the 500 ms that
// counts as input), inserts a block above the content.
const loadStartFixture = `<!doctype html><html><body><div class="mx-page">
<div class="mx-name-slot"></div>
<div class="mx-name-content"><p>Content</p>
<button id="two" onclick="step(2)">two calls</button><button id="one" onclick="step(1)">one call</button></div>
</div><script>
function step(n) {
  for (let i = 0; i < n; i++) fetch('/xas/', { method: 'POST' });
  if (n === 2) setTimeout(() => {
    const b = document.createElement('div');
    b.style.height = '150px';
    b.textContent = 'Step ' + n;
    document.querySelector('.mx-name-slot').appendChild(b);
  }, 700);
}
</script></body></html>`

const loadJourneyScript = `
const { chromium } = require('playwright');
const [,, url, probePath] = process.argv;
(async () => {
  const b = await chromium.launch(process.env.MXCLI_CHROMIUM ? { executablePath: process.env.MXCLI_CHROMIUM } : {});
  const p = await b.newPage();
  const { probe } = require(probePath);
  await p.goto(url);
  await probe(p, ['Shop.Start'], { journey: 'J', step: 'open' });
  await p.click('#two');
  await p.waitForTimeout(1200);
  await probe(p, ['Shop.Two'], { journey: 'J', step: 'two' });
  await p.click('#one');
  await p.waitForTimeout(1200);
  await probe(p, ['Shop.One'], { journey: 'J', step: 'one' });
  // A step on a page measured already still ends its step.
  await p.click('#two');
  await p.waitForTimeout(1200);
  await probe(p, ['Shop.One'], { journey: 'J', step: 'one again' });
  await p.click('#one');
  await p.waitForTimeout(1200);
  await probe(p, ['Shop.Again'], { journey: 'J', step: 'again' });
  await b.close();
})().catch(e => { console.error(e); process.exit(1); });
`

// A journey's page counts the step that opened it: what happened since the
// probe's previous call, not since the page loaded.
func TestLoadWalk_JourneySteps(t *testing.T) {
	srv := serveFixturesTyped(t, map[string]fixture{"/start": {"text/html", loadStartFixture}, "/xas/": {"application/json", `{}`}})
	dir := t.TempDir()
	probePath := filepath.Join(dir, "ui-probe.cjs")
	if err := WriteJourneyProbe(probePath, ProbeOptions{Load: true, WaitMs: 2000}); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "journey.cjs")
	if err := os.WriteFile(script, []byte(loadJourneyScript), 0o600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "ui.jsonl")
	node := resolveNodeForScript("")
	cmd := exec.Command(node, script, srv.URL+"/start", probePath)
	cmd.Env = append(os.Environ(), "NODE_PATH="+playwrightNodePath(node), "MXCLI_UI_LOG="+logPath)
	if hs := headlessShellPath(); hs != "" {
		cmd.Env = append(cmd.Env, "MXCLI_CHROMIUM="+hs)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("journey: %v\n%s", err, out)
	}
	probes, err := ReadJourneyProbes(logPath)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*PageLoad{}
	for _, jp := range probes {
		if jp.Error != "" {
			t.Fatalf("%s: %s", jp.Page, jp.Error)
		}
		got[jp.Page] = jp.Signals.Load
	}
	// The first page counts from the load, without the paint timings: a
	// journey's page may not be the document it loaded.
	if l := got["Shop.Start"]; l == nil || l.Since != "load" || l.LCPMs != 0 || l.TTFBMs != 0 || l.Requests < 1 {
		t.Errorf("the first page counts from the load: %+v", l)
	}
	for page, xas := range map[string]int{"Shop.Two": 2, "Shop.One": 1, "Shop.Again": 1} {
		l := got[page]
		if l == nil || l.Since != "step" || l.Xas != xas || l.Requests != xas || l.LCPMs != 0 || l.TTFBMs != 0 {
			t.Errorf("%s: %+v, want %d calls in its step", page, l, xas)
			continue
		}
		// Only the two-call step shifts: the one after it starts clean.
		if shifted := l.CLS > 0; shifted != (xas == 2) {
			t.Errorf("%s: cls %v", page, l.CLS)
		}
	}
}
