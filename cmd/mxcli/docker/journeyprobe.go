// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// The journey probe measures pages a journey script reaches (ako/mxcli#2894).
// A page with a parameter has no URL to load, so `report ui` cannot open it;
// the journeys that test coverage and performance already run do open it, by
// clicking. The journey's step logger calls the module this writes with the
// Playwright page it holds, and the same walks run on the page as it stands:
//
//	if (process.env.MXCLI_UI_PROBE) await require(process.env.MXCLI_UI_PROBE).probe(page, pages, { journey, step });
//
// pages is the step's list of qualified page names; the last is the one on
// screen. Each page is measured once per run, across steps, repeats and
// worker processes, and the outcome is appended to $MXCLI_UI_LOG as one JSON
// line (JourneyProbe).
//
// The page belongs to the journey, so the probe leaves it as it found it:
// the walks that act on the page are off (the focus walk tabs, and a blur can
// run an on-leave microflow; stretched text rewrites the page's text), and
// the viewport, colour scheme, theme-dark class and scroll are put back.

// JourneyProbe is one line of the journey probe's log.
type JourneyProbe struct {
	Page    string      `json:"page"`
	Pages   []string    `json:"pages"`
	Journey string      `json:"journey"`
	Step    string      `json:"step"`
	URL     string      `json:"url"`
	Signals PageSignals `json:"signals"`
	ProbeMs int         `json:"probeMs"`
	// Error is why the page could not be measured at all.
	Error string `json:"error,omitempty"`
}

// journeyProbeJS is the module's own part: settle, dedupe, measure, restore.
const journeyProbeJS = `
const fs = require('fs');
const path = require('path');
const crypto = require('crypto');

// The page is settled as the URL probe settles one, from now: the journey's
// own requests that are still open are not seen, but its step ends when they
// have answered.
async function settleOpenPage(p, waitMs) {
  let origin = '';
  try { origin = new URL(p.url()).origin; } catch (e) {}
  const sameOrigin = u => { try { return new URL(u).origin === origin; } catch (e) { return false; } };
  const pathOf = u => { try { return new URL(u).pathname; } catch (e) { return u; } };
  const inflight = new Map();
  let lastNet = Date.now();
  const onReq = r => { if (sameOrigin(r.url())) { inflight.set(r, r.method() + ' ' + pathOf(r.url())); lastNet = Date.now(); } };
  const onDone = r => { if (inflight.delete(r)) lastNet = Date.now(); };
  p.on('request', onReq); p.on('requestfinished', onDone); p.on('requestfailed', onDone);
  const started = Date.now();
  const deadline = started + (waitMs || 15000);
  let last = -1, stable = 0, settled = false;
  try {
    while (Date.now() < deadline) {
      const st = await p.evaluate(() => ({
        len: (document.body && document.body.innerText || '').length,
        busy: document.querySelectorAll('.mx-progress, .mx-underlay-loading, [aria-busy="true"]').length,
      })).catch(() => ({ len: -2, busy: 0 }));
      const quiet = inflight.size === 0 && Date.now() - lastNet >= 500;
      if (st.len === last && st.busy === 0 && quiet) {
        if (++stable >= 3) { settled = true; break; }
      } else { stable = 0; }
      last = st.len;
      await p.waitForTimeout(250);
    }
  } finally {
    p.off('request', onReq); p.off('requestfinished', onDone); p.off('requestfailed', onDone);
  }
  return { settled, waitedMs: Date.now() - started, pending: [...inflight.values()].slice(0, 3) };
}

// claim marks the page measured; false when a step, a repeat or another
// worker already did.
function claim(log, page) {
  const dir = log + '.seen';
  fs.mkdirSync(dir, { recursive: true });
  const f = path.join(dir, crypto.createHash('sha1').update(page).digest('hex'));
  try { fs.writeFileSync(f, page, { flag: 'wx' }); return true; }
  catch (e) { if (e.code === 'EEXIST') return false; throw e; }
}

// markStep ends a step for the load walk: what happens after it is the next
// step's. It is set on every call, a page measured already included.
const markStep = p => p.evaluate(() => {
  try { performance.setResourceTimingBufferSize(2000); } catch (e) {}
  performance.mark('mxcli-ui-step');
}).catch(() => {});

async function probe(p, pages, meta) {
  const log = process.env.MXCLI_UI_LOG;
  if (!log || !p) return;
  const list = (Array.isArray(pages) ? pages : [pages]).filter(x => typeof x === 'string' && x);
  const page = list[list.length - 1];
  if (!page) return;
  meta = meta || {};
  const line = { page, pages: list, journey: String(meta.journey || ''), step: String(meta.step || ''), url: '' };
  const started = Date.now();
  try {
    if (!claim(log, page)) { await markStep(p); return; }
    line.url = p.url();
    const consoleErrors = [];
    const httpErrors = [];
    const onConsole = m => { if (m.type() === 'error' && !/^Failed to load resource/.test(m.text())) consoleErrors.push(m.text()); };
    const onPageError = e => consoleErrors.push(String(e && e.message || e));
    p.on('console', onConsole); p.on('pageerror', onPageError);
    const out = { title: '', headings: [], alerts: [], errorAlerts: [], textLen: 0, rows: 0,
      consoleErrors, finalUrl: '', status: 0, httpErrors, loginForm: false,
      textFound: [], counts: [], screenshot: '',
      unsettled: false, pendingRequests: [], waitedMs: 0, dataWidgets: 0 };
    // What the walks change, to put back.
    const vp = p.viewportSize();
    const was = await p.evaluate(() => ({
      x: window.scrollX, y: window.scrollY,
      themeDark: document.documentElement.classList.contains('theme-dark'),
      dark: window.matchMedia('(prefers-color-scheme: dark)').matches,
    }));
    try {
      const st = await settleOpenPage(p, req.waitMs);
      out.unsettled = !st.settled;
      out.waitedMs = st.waitedMs;
      out.pendingRequests = st.pending;
      if (req.load) {
        // The step that opened the page: since the previous call's mark.
        out.load = await p.evaluate(loadWalk, { mark: 'mxcli-ui-step' }).catch(e => ({ error: String(e && e.message || e).split('\n')[0] }));
      }
      // The walks start in light mode, as the URL probe's do. Transitions go
      // off first, or a theme that fades its colours is measured half-way.
      if (was.dark || was.themeDark) {
        await p.evaluate(() => {
          const s = document.createElement('style');
          s.id = 'mxcli-no-transitions';
          s.textContent = '*,*::before,*::after{transition:none!important;animation:none!important}';
          document.head.appendChild(s);
          document.documentElement.classList.remove('theme-dark');
        });
        await p.emulateMedia({ colorScheme: 'light' });
        await p.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))));
      }
      await measurePage(p, req, out, {});
    } finally {
      p.off('console', onConsole); p.off('pageerror', onPageError);
      if (vp) await p.setViewportSize(vp).catch(() => {});
      await p.emulateMedia({ colorScheme: was.dark ? 'dark' : 'light' }).catch(() => {});
      await p.evaluate(w => {
        document.querySelectorAll('#mxcli-no-transitions').forEach(s => s.remove());
        document.documentElement.classList.toggle('theme-dark', w.themeDark);
        window.scrollTo(w.x, w.y);
      }, was).catch(() => {});
      // After the walks: what they loaded is nobody's step.
      await markStep(p);
    }
    line.signals = out;
  } catch (e) {
    line.error = String(e && e.message || e).split('\n')[0];
  }
  line.probeMs = Date.now() - started;
  fs.appendFileSync(log, JSON.stringify(line) + '\n');
}

module.exports = { probe };
`

// WriteJourneyProbe writes the journey probe module to path, with the walks
// opts asks for. The walks that act on the page (Focus, StretchText) and the
// baseline screenshot (PageShot) are left out; Pages and Storage are unused.
func WriteJourneyProbe(path string, opts ProbeOptions) error {
	waitMs := opts.WaitMs
	if waitMs == 0 {
		waitMs = DefaultPageWaitMs
	}
	req := probeRequest{
		WaitMs: waitMs, Texts: opts.Texts, CountSelectors: opts.CountSelectors,
		Contrast: opts.Contrast, Dark: opts.Dark, Palette: opts.Palette, Layout: opts.Layout,
		Score: opts.Score, Wcag: opts.Wcag, Evidence: opts.Evidence,
		FirstScreen: opts.FirstScreen, Columns: opts.Columns, Load: opts.Load,
	}
	reqJSON, err := json.Marshal(req)
	if err != nil {
		return err
	}
	src := "// Written by `mxcli report ui`: measures the page a journey has open.\n" +
		walksScript() + "const req = " + string(reqJSON) + ";\n" + journeyProbeJS
	return os.WriteFile(path, []byte(src), 0o600)
}

// ReadJourneyProbes reads the journey probe's log. A line that is not JSON is
// an error: the log is the probe's own, not the journey's.
func ReadJourneyProbes(path string) ([]JourneyProbe, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []JourneyProbe
	sc := bufio.NewScanner(f)
	// A line carries the page's evidence crops and first screen as base64.
	sc.Buffer(make([]byte, 0, 1<<20), 256<<20)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var jp JourneyProbe
		if err := json.Unmarshal([]byte(line), &jp); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, n, err)
		}
		out = append(out, jp)
	}
	return out, sc.Err()
}
