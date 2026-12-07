// SPDX-License-Identifier: Apache-2.0

package docker

// The load walk reads how a page loaded from the browser's own timing APIs
// (ako/mxcli#2903), once the page has settled and before any walk resizes,
// recolours or scrolls it. LCP and layout shifts are read through a buffered
// PerformanceObserver: measured on 11.16 in the headless shell,
// getEntriesByType returns neither.
//
// A URL page is a hard load: everything since navigation counts. A page a
// journey reached is a soft navigation: only what happened since the journey
// probe's previous call (the mark it sets each time) counts, which is the
// step that opened it. TTFB, FCP and LCP are never read for a journey: they
// describe the document the journey loaded, and a Mendix page opened over it
// (a drawer, a pop-up) keeps that document's URL — measured on GitPizza, a
// drawer was credited with the menu's LCP.

// PageLoad is what the load walk read.
type PageLoad struct {
	// Since is "load" (from navigation) or "step" (from the journey probe's
	// previous call). A journey's first call has no previous one: its "load"
	// runs from the document load through the steps before it.
	Since string `json:"since"`
	// TTFBMs, FCPMs and LCPMs are from navigation start; 0 when not read.
	TTFBMs    int    `json:"ttfbMs,omitempty"`
	FCPMs     int    `json:"fcpMs,omitempty"`
	LCPMs     int    `json:"lcpMs,omitempty"`
	LCPWidget string `json:"lcpWidget,omitempty"`
	// ReadyMs is from the start of the load to the moment the page held
	// still for good (no request open, nothing busy, text unchanged).
	ReadyMs int `json:"readyMs,omitempty"`
	// CLS is the cumulative layout shift by the Core Web Vitals rule: the
	// largest session window (shifts under 1 s apart, at most 5 s long),
	// without shifts just after input. ShiftWidgets are the widgets that
	// moved most, largest first.
	CLS          float64       `json:"cls"`
	ShiftWidgets []ShiftWidget `json:"shiftWidgets,omitempty"`
	// Requests counts the page's requests, Xas the runtime calls among them
	// (/xas/); TransferBytes is what came over the network with the browser
	// cache as the run left it, WeightBytes what the page needs uncached
	// (encoded body sizes).
	Requests      int   `json:"requests"`
	Xas           int   `json:"xas"`
	TransferBytes int64 `json:"transferBytes"`
	WeightBytes   int64 `json:"weightBytes"`
	// Cold marks the first page of a run: it loaded the client into an
	// empty cache.
	Cold  bool   `json:"cold,omitempty"`
	Error string `json:"error,omitempty"`
}

// ShiftWidget is a widget's share of the layout shift.
type ShiftWidget struct {
	Widget string  `json:"widget"`
	Value  float64 `json:"value"`
}

const loadWalkJS = `
async (o) => {
  const marks = o && o.mark ? performance.getEntriesByName(o.mark, 'mark') : [];
  const step = marks.length > 0;
  const from = step ? marks[marks.length - 1].startTime : 0;
  const observed = (type) => new Promise(done => {
    const got = [];
    try {
      const ob = new PerformanceObserver(l => got.push(...l.getEntries()));
      ob.observe({ type, buffered: true });
      setTimeout(() => { got.push(...ob.takeRecords()); ob.disconnect(); done(got); }, 60);
    } catch (e) { done([]); }
  });
  const [lcps, shifts] = await Promise.all([observed('largest-contentful-paint'), observed('layout-shift')]);
  const widget = el => {
    for (let n = el; n && n.classList; n = n.parentElement) {
      const c = [...n.classList].find(c => c.startsWith('mx-name-'));
      if (c) return c.slice(8);
    }
    return el && el.tagName ? el.tagName.toLowerCase() : '';
  };
  const out = { since: step ? 'step' : 'load', cls: 0, requests: 0, xas: 0, transferBytes: 0, weightBytes: 0 };
  const nav = performance.getEntriesByType('navigation')[0];
  if (!step && nav) {
    out.requests = 1;
    out.transferBytes = nav.transferSize || 0;
    out.weightBytes = nav.encodedBodySize || 0;
  }
  if (!step && !(o && o.mark)) {
    if (nav) out.ttfbMs = Math.round(nav.responseStart);
    const fcp = performance.getEntriesByName('first-contentful-paint')[0];
    if (fcp) out.fcpMs = Math.round(fcp.startTime);
    if (lcps.length) {
      const l = lcps[lcps.length - 1];
      out.lcpMs = Math.round(l.startTime);
      out.lcpWidget = widget(l.element);
    }
  }
  // CLS: the largest session window of shifts not caused by input.
  const counted = shifts.filter(e => !e.hadRecentInput && e.startTime >= from).sort((a, b) => a.startTime - b.startTime);
  let best = 0, sum = 0, first = -1, prev = -1;
  const by = {};
  for (const e of counted) {
    if (first < 0 || e.startTime - prev > 1000 || e.startTime - first > 5000) { sum = 0; first = e.startTime; }
    sum += e.value;
    prev = e.startTime;
    if (sum > best) best = sum;
    // A shift is shared among the elements that moved, by area.
    const src = (e.sources || []).filter(s => s.node);
    const area = s => { const r = s.currentRect; return r ? Math.max(1, r.width * r.height) : 1; };
    const total = src.reduce((a, s) => a + area(s), 0);
    for (const s of src) {
      const w = widget(s.node.nodeType === 1 ? s.node : s.node.parentElement);
      if (w) by[w] = (by[w] || 0) + e.value * area(s) / total;
    }
  }
  out.cls = Math.round(best * 10000) / 10000;
  out.shiftWidgets = Object.entries(by).sort((a, b) => b[1] - a[1]).slice(0, 3)
    .map(([w, v]) => ({ widget: w, value: Math.round(v * 10000) / 10000 })).filter(s => s.value > 0);
  for (const r of performance.getEntriesByType('resource')) {
    if (r.startTime < from) continue;
    out.requests++;
    if (r.name.includes('/xas/')) out.xas++;
    out.transferBytes += r.transferSize || 0;
    out.weightBytes += r.encodedBodySize || 0;
  }
  return out;
}`
