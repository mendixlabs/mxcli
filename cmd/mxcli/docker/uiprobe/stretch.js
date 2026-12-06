// SPDX-License-Identifier: Apache-2.0
//
// The lengthened-text pass of `mxcli report ui --stretch-text`
// (docs/11-proposals/PROPOSAL_report_ui.md, Layer 3, ako/mxcli#2808). It runs
// in node, given the page: stretchLayout(page, widths) returns one layout
// result per width holding only what breaks once the page's text is longer.
//
// Text that fits today breaks with longer data or a translation: a German
// label is often 30–40% longer than its English one, and a customer's name
// longer than the one in the test data. Each visible text node is made 40%
// longer, word by word, by repeating the word's own letters ("Name" →
// "NameNa"): no space is added, so a word gains no place to break, as a
// German compound has none. Icon-font text is left alone (a ligature such
// as "add_box" is a glyph, and a longer name is no glyph at all), as are
// script, style and SVG text and input values.
//
// The layout walk runs before and after at each width; what it finds after
// that it did not find before, by check and widget (the text itself changed),
// is the result. The text is put back before anything else runs, and each
// finding names the text as it was, not as it was stretched.
(async function stretchLayout(p, widths) {
  const settle = () => p.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  const vp = p.viewportSize() || { width: 1280, height: 720 };
  const cap = { max: 400 };
  const out = [];
  const stretch = () => p.evaluate(() => {
    const iconFont = /material (icons|symbols)|glyphicons|font ?awesome|^"?atlas|icomoon|fontello/i;
    const longer = (w) => {
      const n = Math.ceil(w.length * 1.4);
      let s = w;
      while (s.length < n) s += w;
      return s.slice(0, n);
    };
    const norm = (s) => s.trim().replace(/\s+/g, ' ').slice(0, 60);
    const kept = (window.__mxcliStretched = []);
    const was = (window.__mxcliStretchedText = {});
    const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT, { acceptNode: (n) => (n.nodeValue.trim() ? 1 : 2) });
    const nodes = [];
    for (let n = tw.nextNode(); n; n = tw.nextNode()) nodes.push(n);
    for (const n of nodes) {
      const el = n.parentElement;
      if (!el || el.closest('script, style, noscript, svg, textarea, .mx-demouserswitcher')) continue;
      if (iconFont.test((getComputedStyle(el).fontFamily || '').split(',')[0].trim())) continue;
      const v = n.nodeValue;
      const s = v.replace(/\S+/g, longer);
      kept.push([n, v]);
      n.nodeValue = s;
      was[norm(s)] = norm(v);
    }
    return kept.length;
  });
  const restore = () => p.evaluate(() => {
    for (const [n, v] of (window.__mxcliStretched || [])) n.nodeValue = v;
    delete window.__mxcliStretched;
    delete window.__mxcliStretchedText;
  });
  const keyed = {
    cut: (x) => x.widget, spill: (x) => x.widget, covered: (x) => x.widget, small: (x) => x.widget || x.tag,
    overlap: (x) => x.a + '+' + x.b, touching: (x) => x.a + '+' + x.b,
  };
  for (const width of widths) {
    try {
      await p.setViewportSize({ width, height: vp.height });
      await p.waitForTimeout(300);
      await settle();
      const before = await p.evaluate(layoutWalk, cap);
      let texts = 0;
      try {
        texts = await stretch();
        await settle();
        const after = await p.evaluate(layoutWalk, cap);
        const was = await p.evaluate(() => window.__mxcliStretchedText || {});
        const res = { width, texts: after.texts, controls: after.controls, hscroll: null, stretched: texts, counts: {} };
        if (after.hscroll && !before.hscroll) res.hscroll = after.hscroll;
        for (const k of Object.keys(keyed)) {
          const had = new Set((before[k] || []).map(keyed[k]));
          res[k] = (after[k] || []).filter((x) => !had.has(keyed[k](x)));
          for (const x of res[k]) if (x.text && was[x.text] !== undefined) x.text = was[x.text];
          res.counts[k] = res[k].length;
        }
        out.push(res);
      } finally {
        await restore();
        await settle();
      }
    } catch (e) {
      out.push({ width, error: String((e && e.message) || e).split('\n')[0] });
    }
  }
  await p.setViewportSize(vp);
  await settle();
  return out;
})
