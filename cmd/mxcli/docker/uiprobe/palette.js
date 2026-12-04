// SPDX-License-Identifier: Apache-2.0
//
// The palette walk of `mxcli report ui` (docs/11-proposals/PROPOSAL_report_ui.md,
// ako/mxcli#2808). Like contrast.js it is ONE function expression, passed to
// page.evaluate; it returns data only, and the probe asks the browser's DevTools
// which declaration set each colour (the cascade, specificity, !important and
// inheritance are the browser's to resolve, not ours).
//
// What it decides, and why (measured 2026-12-04 on a blank Atlas app and a
// custom-themed one, both Mendix 11.16):
//   - The palette is the colour-valued custom properties on :root, as the page
//     computes them now — so in dark mode it is the dark palette. Atlas 3 and an
//     mxcli theme declare hundreds (376 and 439 measured; 92 and 109 distinct).
//   - A painted colour is the text colour of an element with its own text, a
//     background that is not transparent, and a border that is drawn.
//   - Exact match on rgba is on the palette; the same rgb at another alpha is a
//     tint of a token, also on the palette. Anything else is off the palette.
//   - A theme with no colour tokens has no palette: nothing is "off" it.
(function paletteWalk(opts) {
  opts = opts || {};
  const maxColours = opts.maxColours || 100;
  const maxExamples = opts.maxExamples || 3;
  const probe = document.createElement('div');
  probe.style.display = 'none';
  document.body.appendChild(probe);
  // norm resolves any CSS colour to its computed form, or null: rgb()/rgba(),
  // or color(srgb …) for a color-mix() (Atlas 3 has 180 such tokens).
  const norm = (v) => {
    probe.style.color = '';
    probe.style.color = v;
    return probe.style.color ? getComputedStyle(probe).color : null;
  };
  const parse = (s) => {
    s = String(s || '').trim();
    let m = /^rgba?\(([^)]+)\)$/.exec(s), k = 1;
    if (!m) { m = /^color\(srgb\s+([^)]+)\)$/.exec(s); k = 255; }
    if (!m) return null;
    const p = m[1].split(/[\s,\/]+/).filter(Boolean).map(Number);
    if (p.length < 3 || p.some((x) => Number.isNaN(x))) return null;
    return { r: p[0] * k, g: p[1] * k, b: p[2] * k, a: p.length > 3 ? p[3] : 1 };
  };
  const hex = (c) => '#' + [c.r, c.g, c.b].map((v) => Math.round(v).toString(16).padStart(2, '0')).join('');

  // The custom properties declared in any same-origin stylesheet.
  const names = new Set();
  const walkRules = (rules) => {
    for (const r of rules) {
      if (r.style) for (const n of r.style) if (n.startsWith('--')) names.add(n);
      if (r.cssRules && r.cssRules.length) walkRules(r.cssRules);
    }
  };
  for (const s of document.styleSheets) {
    try { walkRules(s.cssRules); } catch (e) { /* cross-origin: not the theme */ }
  }
  const root = getComputedStyle(document.documentElement);
  // Keyed by the computed string. One colour can be serialised two ways (a
  // color-mix() token as color(srgb …), a literal as rgb()): such a pair
  // misses here and meets in rgbOnly, so it is a tint, never off.
  const exact = new Map(); // computed colour -> token names
  const rgbOnly = new Set();
  for (const n of names) {
    const raw = root.getPropertyValue(n).trim();
    if (!raw || !CSS.supports('color', raw)) continue;
    const c = norm(raw);
    const pc = parse(c);
    if (!pc) continue;
    if (!exact.has(c)) exact.set(c, []);
    exact.get(c).push(n);
    rgbOnly.add(hex(pc));
  }
  probe.remove();
  let tokens = 0;
  for (const v of exact.values()) tokens += v.length;

  // The palette itself, so the report can name the nearest token to a colour
  // that is off it: each distinct colour with up to three of its names.
  const palette = [...exact.entries()].map(([c, ns]) => ({ colour: hex(parse(c)), names: ns.slice(0, 3) }));
  const out = { tokens, distinct: exact.size, painted: 0, exact: 0, tint: 0, offCount: 0, off: [], palette };
  if (tokens === 0) return out;

  const widgetOf = (el) => {
    for (let e = el; e; e = e.parentElement) {
      const c = [...(e.classList || [])].find((x) => x.startsWith('mx-name-'));
      if (c) return c.slice('mx-name-'.length);
    }
    return '';
  };
  const seen = new Map(); // colour string -> {verdict}
  const offBy = new Map(); // hex -> entry
  let mark = 0;
  const visit = (el, prop, c) => {
    const pc = parse(c);
    if (!pc || pc.a === 0) return;
    let v = seen.get(c);
    if (!v) {
      v = exact.has(c) ? 'exact' : rgbOnly.has(hex(pc)) ? 'tint' : 'off';
      seen.set(c, v);
      out.painted++;
      if (v === 'exact') out.exact++;
      else if (v === 'tint') out.tint++;
    }
    if (v !== 'off') return;
    const h = hex(pc) + (pc.a < 1 ? '@' + Math.round(pc.a * 100) + '%' : '');
    let e = offBy.get(h);
    if (!e) {
      if (offBy.size >= maxColours) { out.offCount++; return; }
      e = { colour: h, uses: 0, props: [], examples: [] };
      offBy.set(h, e);
      out.offCount++;
    }
    e.uses++;
    if (!e.props.includes(prop)) e.props.push(prop);
    if (e.examples.length < maxExamples && !e.examples.some((x) => x.prop === prop && x.widget === widgetOf(el))) {
      // The probe finds this element again by the mark to ask DevTools which
      // declaration set the colour.
      // One element can carry several off-palette colours: it keeps one mark.
      let id = el.getAttribute('data-mxcli-pal');
      if (!id) {
        id = String(++mark);
        el.setAttribute('data-mxcli-pal', id);
      }
      e.examples.push({ mark: id, prop, widget: widgetOf(el), tag: el.tagName.toLowerCase() });
    }
  };
  for (const el of document.body.querySelectorAll('*')) {
    if (el.closest('.mx-demouserswitcher')) continue;
    if (el.checkVisibility && !el.checkVisibility({ checkVisibilityCSS: true })) continue;
    const s = getComputedStyle(el);
    if ([...el.childNodes].some((n) => n.nodeType === 3 && n.nodeValue.trim())) visit(el, 'color', s.color);
    visit(el, 'background', s.backgroundColor);
    for (const side of ['Top', 'Right', 'Bottom', 'Left']) {
      if (parseFloat(s['border' + side + 'Width']) > 0 && s['border' + side + 'Style'] !== 'none') {
        visit(el, 'border', s['border' + side + 'Color']);
        break;
      }
    }
  }
  out.off = [...offBy.values()].sort((a, b) => b.uses - a.uses);
  return out;
})
