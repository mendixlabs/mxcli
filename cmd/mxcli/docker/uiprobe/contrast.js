// SPDX-License-Identifier: Apache-2.0
//
// The contrast walk of `mxcli report ui` (docs/11-proposals/PROPOSAL_report_ui.md,
// ako/mxcli#2808). It is ONE function expression: Playwright serialises it into
// the page with page.evaluate(fn, opts), so every helper lives inside it.
//
// contrastWalk({mathOnly: true}) returns the pure helpers instead of walking a
// document, so the colour maths is tested in plain node (contrast_test.go)
// without a browser.
//
// What it decides, and why each rule exists (measured in the spike, 2026-12-04):
//   - The ground is the element's ancestor chain composited the way the browser
//     paints it. Layers below the deepest opaque background are hidden, unless an
//     element at or above it is translucent: group opacity shows the backdrop.
//     (Giving up on any background-image anywhere decided 0% of a real app whose
//     page root carries a 3% grid of gradients.)
//   - opacity is composited as a group: the subtree over transparent, scaled,
//     then over the backdrop. Matches axe-core to two decimals; multiplying the
//     text alpha does not.
//   - Gradients are decided: their stops are colours, so every combination of
//     stops and midpoints is composited and the worst ratio kept.
//   - url() images, image-set, conic gradients, filters and blend modes are
//     NOT CHECKED, never passed.
//   - Text entirely clipped away by an ancestor's overflow: hidden is hidden on
//     purpose (Atlas's collapsed sidebar) and skipped; text merely scrolled out
//     of an overflow: auto box (Atlas's body, below the fold) is measured.
//     Text under opacity 0, or in a transparent colour, is not painted and
//     is skipped (ako/mxcli#3300). Inactive controls are skipped too: WCAG
//     exempts them. Mendix disables a
//     link by class (.mx-link.disabled), with no disabled or aria-disabled
//     attribute.
//   - A glyph of an icon font is non-text (WCAG 1.4.11) and needs 3:1.
//   - Fixed and absolutely positioned text is measured over what is painted
//     under it on screen (elementsFromPoint at the text's centre), not over the
//     DOM ancestors it was written in (ako/mxcli#2836). Below the first
//     screen it is scrolled into view for that, and back (ako/mxcli#3301:
//     every chart under the fold was undecided); what no scrolling brings
//     into view is not decided.
(function contrastWalk(opts) {
  opts = opts || {};
  const T = { r: 0, g: 0, b: 0, a: 0 };
  const WHITE = { r: 255, g: 255, b: 255, a: 1 };

  // parse reads a computed colour. Chromium serialises computed colours as
  // rgb()/rgba(), except a color-mix() result, which it keeps in the mixing
  // space: color(srgb r g b / a) with channels 0..1. Atlas 3 builds its
  // hover and tint tokens that way, its primary button among them. Any other
  // space (display-p3, oklch, …) is reported as unparsed, so the element is
  // not checked rather than guessed.
  function parse(s) {
    s = String(s || '').trim();
    let m = /^rgba?\(([^)]+)\)$/.exec(s), k = 1;
    if (!m) { m = /^color\(srgb\s+([^)]+)\)$/.exec(s); k = 255; }
    if (!m) return null;
    const p = m[1].split(/[\s,\/]+/).filter(Boolean).map(Number);
    if (p.length < 3 || p.some((x) => Number.isNaN(x))) return null;
    return { r: p[0] * k, g: p[1] * k, b: p[2] * k, a: p.length > 3 ? p[3] : 1 };
  }
  const pm = (c) => ({ r: c.r * c.a, g: c.g * c.a, b: c.b * c.a, a: c.a });
  // over: premultiplied source-over.
  const over = (top, bot) => ({
    r: top.r + bot.r * (1 - top.a), g: top.g + bot.g * (1 - top.a),
    b: top.b + bot.b * (1 - top.a), a: top.a + bot.a * (1 - top.a),
  });
  const scale = (c, o) => ({ r: c.r * o, g: c.g * o, b: c.b * o, a: c.a * o });
  function lum(c) {
    const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
    return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b);
  }
  function ratio(a, b) {
    const x = lum(a), y = lum(b);
    return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
  }
  const hex = (c) => '#' + [c.r, c.g, c.b].map((v) => Math.round(v).toString(16).padStart(2, '0')).join('');

  // gradientSamples turns a computed background-image into, per gradient layer,
  // the colours to try: its stops and the midpoints between neighbours. null
  // means the image cannot be decided from its CSS.
  function gradientSamples(bi) {
    if (!bi || bi === 'none') return [];
    if (/url\(|image-set|cross-fade|element\(|conic-gradient|paint\(/.test(bi)) return null;
    const layers = bi.split(/,(?![^(]*\))(?=\s*(?:repeating-)?(?:linear|radial)-gradient)/);
    return layers.map((g) => {
      const stops = (g.match(/rgba?\([^)]*\)|color\(srgb[^)]*\)/g) || []).map(parse).filter(Boolean);
      const out = stops.slice();
      for (let k = 0; k + 1 < stops.length; k++) {
        const a = stops[k], b = stops[k + 1];
        out.push({ r: (a.r + b.r) / 2, g: (a.g + b.g) / 2, b: (a.b + b.b) / 2, a: (a.a + b.a) / 2 });
      }
      return out.length ? out : [T];
    });
  }

  // decide is the whole verdict for one text run, from data alone:
  //   layers: root..element, each {bg, op, image, filter, blend}
  //           (bg a parsed colour, op the opacity, image the computed
  //           background-image, filter / blend the computed values)
  //   fg:     the parsed text colour
  //   px, weight: the computed font size and weight
  //   icon:   the run is a glyph of an icon font
  // It returns {verdict: pass|fail|unchecked, ratio, need, large, text, ground, why}.
  // An icon is non-text (WCAG 1.4.11) and needs 3:1, as large text does.
  function decide(layers, fg, px, weight, icon) {
    const large = px >= 24 || (px >= 18.66 && weight >= 700);
    const need = large || icon ? 3 : 4.5;
    if (!fg) return { verdict: 'unchecked', need, large, why: ['text colour not in rgb()'] };
    // The deepest opaque background with no translucent element at or above it.
    let cut = 0;
    for (let i = layers.length - 1; i >= 0; i--) {
      if (layers[i].bg && layers[i].bg.a === 1 && layers.slice(0, i + 1).every((l) => l.op === 1)) { cut = i; break; }
    }
    const why = [];
    const grads = [];
    for (let i = cut; i < layers.length; i++) {
      const l = layers[i];
      if (!l.bg) why.push('background colour not in rgb()');
      const g = gradientSamples(l.image);
      if (g === null) why.push('background image');
      else grads.push(g.length ? { i, g } : null);
      if (l.filter && l.filter !== 'none') why.push('filter');
      if (l.blend && l.blend !== 'normal') why.push('blend mode');
    }
    if (why.length) return { verdict: 'unchecked', need, large, why: [...new Set(why)] };

    // Every combination of gradient samples, capped: a page rarely stacks more
    // than two gradient layers, and the cap keeps a pathological one bounded.
    const gl = grads.filter(Boolean);
    let picks = [{}];
    for (const { i, g } of gl) {
      g.forEach((samples, gi) => {
        const next = [];
        for (const p of picks) for (let k = 0; k < samples.length; k++) next.push(Object.assign({}, p, { [i + ':' + gi]: k }));
        picks = next.slice(0, 256);
      });
    }
    const gradOf = {};
    for (const { i, g } of gl) gradOf[i] = g;
    const render = (i, withText, pick) => {
      const inner = i === layers.length - 1 ? (withText ? pm(fg) : T) : render(i + 1, withText, pick);
      let own = pm(layers[i].bg || T);
      if (gradOf[i]) gradOf[i].forEach((samples, gi) => { own = over(pm(samples[pick[i + ':' + gi] || 0]), own); });
      return scale(over(inner, own), layers[i].op);
    };
    let worst = null;
    for (const pick of picks) {
      const t = over(render(0, true, pick), WHITE), g = over(render(0, false, pick), WHITE);
      const r = ratio(t, g);
      if (!worst || r < worst.r) worst = { r, t, g };
    }
    return {
      verdict: worst.r >= need ? 'pass' : 'fail',
      ratio: Math.round(worst.r * 100) / 100, need, large,
      text: hex(worst.t), ground: hex(worst.g), gradient: gl.length > 0,
    };
  }

  if (opts.mathOnly) return { parse, ratio, decide, gradientSamples, hex };

  // ---- the DOM walk ------------------------------------------------------
  const maxFailures = opts.maxFailures || 200;
  const out = { checked: 0, passed: 0, failed: [], failedCount: 0, unchecked: [], uncheckedCount: 0,
    skipped: { hidden: 0, clipped: 0, inactive: 0, empty: 0 } };
  // Colour modes. The light walk with opts.remember keeps each decided text
  // run's colours on the page; the dark walk with opts.compare reads them back
  // for the same element, so a colour that did not follow the mode is found
  // even where its contrast happens to pass.
  const remembered = opts.remember ? (window.__mxcliModes = new Map()) : null;
  const before = opts.compare ? (window.__mxcliModes || new Map()) : null;
  if (before) Object.assign(out, { changed: 0, hardCoded: [], hardCodedCount: 0 });
  const fromHex = (h) => ({ r: parseInt(h.slice(1, 3), 16), g: parseInt(h.slice(3, 5), 16), b: parseInt(h.slice(5, 7), 16), a: 1 });
  // A side "flips" when its two modes are at least 3:1 apart: a mode change,
  // not a tint.
  const flips = (a, b) => ratio(fromHex(a), fromHex(b)) >= 3;
  const seen = new Set();
  const widgetOf = (el) => {
    for (let e = el; e; e = e.parentElement) {
      const c = [...(e.classList || [])].find((x) => x.startsWith('mx-name-'));
      if (c) return c.slice('mx-name-'.length);
    }
    return '';
  };
  // An icon font renders a ligature name ("delete", "local_fire_department")
  // or a private-use character as a glyph. Recognised by the font family:
  // Material Icons / Symbols, Glyphicons, Font Awesome and Atlas's icon fonts.
  const iconFont = /material (icons|symbols)|glyphicons|font ?awesome|^"?atlas|icomoon|fontello/i;
  const sample = (el, txt) => ({ widget: widgetOf(el), tag: el.tagName.toLowerCase(), text: txt.slice(0, 80) });

  const layerOf = (e) => {
    const s = getComputedStyle(e);
    return { bg: parse(s.backgroundColor), op: parseFloat(s.opacity), image: s.backgroundImage, filter: s.filter, blend: s.mixBlendMode };
  };
  // layersUnder is the stack of boxes painted under the point (x, y) of el's
  // text, root first. In normal flow that is el's ancestor chain. A fixed or
  // absolutely positioned element is painted over whatever lies under it on
  // screen, not over the box it was written in (ako/mxcli#2836: a title fixed
  // over Atlas's dark top bar, written inside a white panel, measured 1.56:1
  // where it reads at 11:1). So when nothing opaque inside the positioned
  // element hides what is below, the layers below it are those of the topmost
  // other element at that point, found the same way. null when the point is
  // off screen, where the browser cannot say what is under it.
  function layersUnder(el, x, y, depth) {
    const chain = [];
    for (let e = el; e; e = e.parentElement) chain.unshift(e);
    const layers = chain.map(layerOf);
    // Below the body's box only <html> is hit, and the canvas there is painted
    // with the body's background when <html> has none (CSS backgrounds §3.11.2).
    if (chain.length === 1 && document.body && layers[0].bg && layers[0].bg.a === 0 && layers[0].image === 'none') {
      layers[0] = Object.assign(layerOf(document.body), { op: layers[0].op });
    }
    let p = -1;
    for (let i = chain.length - 1; i > 0; i--) {
      const pos = getComputedStyle(chain[i]).position;
      if (pos === 'fixed' || pos === 'absolute') { p = i; break; }
    }
    if (p < 0 || depth > 4) return layers;
    if (layers.slice(p).some((l) => l.bg && l.bg.a === 1)) return layers;
    if (x < 0 || y < 0 || x >= innerWidth || y >= innerHeight) return null;
    const P = chain[p];
    // elementsFromPoint hits an element at opacity 0 too, which paints
    // nothing: it is not what lies under the text.
    const under = document.elementsFromPoint(x, y).find((e) => e !== P && !P.contains(e) &&
      !(e.checkVisibility && !e.checkVisibility({ opacityProperty: true })));
    if (!under) return layers;
    const below = layersUnder(under, x, y, depth + 1);
    return below && below.concat(layers.slice(p));
  }

  // SVG text (ako/mxcli#2900: a chart's labels) is painted with its fill —
  // or its stroke when it has none — not with the CSS color it inherits, and
  // over the shapes drawn before it in its svg as well as the boxes it sits
  // in. svgPaint reads the paint: {c} a colour, or {why} not decided.
  function svgPaint(cs) {
    for (const [paint, op] of [[cs.fill, cs.fillOpacity], [cs.stroke, cs.strokeOpacity]]) {
      if (!paint || paint === 'none') continue;
      if (/url\(/.test(paint)) return { why: 'gradient fill' };
      const c = parse(paint);
      if (!c) return { why: 'text colour not in rgb()' };
      return { c: Object.assign(c, { a: c.a * (parseFloat(op) || 0) }), raw: paint };
    }
    return { why: 'no fill' };
  }
  // svgShapes is the layers the shapes of el's svg paint under the point
  // (x, y): each shape drawn before el (document order is paint order) whose
  // fill covers the point, bottom first; null when one is filled with a
  // gradient or pattern.
  function svgShapes(el, x, y) {
    let root = el.ownerSVGElement;
    while (root.ownerSVGElement) root = root.ownerSVGElement;
    const out = [];
    for (const sh of root.querySelectorAll('rect, circle, ellipse, path, polygon, polyline')) {
      if (!(sh.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING) || sh.contains(el)) break;
      if (sh.closest('defs, clipPath, mask, pattern, marker, symbol')) continue;
      if (sh.checkVisibility && !sh.checkVisibility({ checkVisibilityCSS: true })) continue;
      const b = sh.getBoundingClientRect();
      if (x < b.left || x > b.right || y < b.top || y > b.bottom) continue;
      const m = sh.getScreenCTM && sh.getScreenCTM();
      if (m && sh.isPointInFill && !sh.isPointInFill(new DOMPoint(x, y).matrixTransform(m.inverse()))) continue;
      const s = getComputedStyle(sh);
      if (!s.fill || s.fill === 'none') continue;
      if (/url\(/.test(s.fill)) return null;
      const c = parse(s.fill);
      if (!c) return null;
      c.a *= (parseFloat(s.fillOpacity) || 0) * (parseFloat(s.opacity) || 0);
      out.push({ bg: c, op: 1, image: 'none', filter: 'none', blend: 'normal' });
    }
    return { layers: out, depth: (() => { let d = 0; for (let e = el; e && e !== root; e = e.parentElement) d++; return d; })() };
  }

  // bringIntoView scrolls el to the middle of the window, first noting the
  // scroll position of every box it may move; restoreScroll puts them back,
  // so the walk leaves the page where it found it.
  const scrolled = new Map();
  function bringIntoView(el) {
    for (let e = el.parentElement; e; e = e.parentElement) if (!scrolled.has(e)) scrolled.set(e, [e.scrollLeft, e.scrollTop]);
    const se = document.scrollingElement;
    if (se && !scrolled.has(se)) scrolled.set(se, [se.scrollLeft, se.scrollTop]);
    el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
  }
  const restoreScroll = () => { for (const [e, [l, t]] of scrolled) { e.scrollLeft = l; e.scrollTop = t; } };

  const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  let n;
  while ((n = tw.nextNode())) {
    const txt = n.nodeValue.replace(/\s+/g, ' ').trim();
    if (!txt) continue;
    const el = n.parentElement;
    if (!el || seen.has(el)) continue;
    seen.add(el);
    if (/^(SCRIPT|STYLE|NOSCRIPT|TEMPLATE|OPTION)$/.test(el.tagName)) continue;
    // The demo-user switcher is development-mode chrome, not the app.
    if (el.closest('.mx-demouserswitcher')) continue;
    const range = document.createRange();
    range.selectNodeContents(n);
    let rect = range.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) { out.skipped.empty++; continue; }
    // Opacity 0 anywhere up the chain hides the text as surely as
    // visibility: hidden (ako/mxcli#3300: a closed Combo box menu laid out
    // at opacity 0 was measured as its page colour on itself, 1.00:1), but
    // checkVisibility() looks at opacity only when asked.
    if (el.checkVisibility && !el.checkVisibility({ checkVisibilityCSS: true, opacityProperty: true })) { out.skipped.hidden++; continue; }
    // Entirely outside an ancestor's clip box on an axis it does not scroll:
    // hidden on purpose, not cut off. An axis that scrolls (auto, scroll) only
    // has the text out of view — Atlas's body scrolls, not the window, so
    // everything below the fold is outside the body's box and still measured.
    const clips = (v) => v === 'hidden' || v === 'clip';
    let clipped = false;
    for (let e = el.parentElement; e && e !== document.documentElement; e = e.parentElement) {
      const s = getComputedStyle(e);
      const cx = clips(s.overflowX), cy = clips(s.overflowY);
      if (!cx && !cy) continue;
      const c = e.getBoundingClientRect();
      if ((cx && (rect.right <= c.left || rect.left >= c.right)) || (cy && (rect.bottom <= c.top || rect.top >= c.bottom))) { clipped = true; break; }
    }
    if (clipped) { out.skipped.clipped++; continue; }
    if (el.closest('[disabled], [aria-disabled="true"], .disabled')) { out.skipped.inactive++; continue; }

    const cs = getComputedStyle(el);
    let layers = layersUnder(el, rect.left + rect.width / 2, rect.top + rect.height / 2, 0);
    if (!layers) {
      // Positioned text below the first screen — a chart's, whose svg is
      // absolutely positioned (ako/mxcli#3301) — is brought into view to
      // ask what is painted under it, and scrolled back when the walk ends.
      bringIntoView(el);
      rect = range.getBoundingClientRect();
      layers = layersUnder(el, rect.left + rect.width / 2, rect.top + rect.height / 2, 0);
    }
    if (!layers) {
      out.checked++;
      out.uncheckedCount++;
      if (out.unchecked.length < maxFailures) out.unchecked.push(Object.assign(sample(el, txt), { why: ['positioned outside the viewport'] }));
      continue;
    }
    const icon = iconFont.test(cs.fontFamily.split(',')[0].trim());
    let fg = parse(cs.color), fgRaw = cs.color, svgWhy = '';
    if (el instanceof SVGElement && el.ownerSVGElement) {
      const pt = svgPaint(cs);
      if (pt.why) svgWhy = pt.why; else { fg = pt.c; fgRaw = pt.raw; }
      const sh = svgShapes(el, rect.left + rect.width / 2, rect.top + rect.height / 2);
      // The shapes are painted over the outer svg's box and under the
      // groups the text is in: after the svg in the chain of layers.
      if (!sh) svgWhy = svgWhy || 'background image';
      else layers.splice(layers.length - sh.depth, 0, ...sh.layers);
    }
    // Text painted in a fully transparent colour (a sizer, an input's
    // mirror) shows nothing to measure.
    if (!svgWhy && fg && fg.a === 0) { out.skipped.hidden++; continue; }
    const d = svgWhy ? { verdict: 'unchecked', why: [svgWhy] }
      : decide(layers, fg, parseFloat(cs.fontSize), parseInt(cs.fontWeight, 10) || 400, icon);
    if (cs.textShadow && cs.textShadow !== 'none' && d.verdict !== 'unchecked') {
      d.verdict = 'unchecked'; d.why = ['text shadow'];
    }
    if (d.ground) {
      const rec = { fg: fgRaw, text: d.text, ground: d.ground };
      if (remembered) remembered.set(el, rec);
      const l = before && before.get(el);
      if (l) {
        if (l.fg !== rec.fg || l.ground !== rec.ground) out.changed++;
        // The side that did not follow: the ground flipped under a text colour
        // that stayed exactly the same, or the other way round.
        let stayed = '';
        if (flips(l.ground, rec.ground) && l.fg === rec.fg) stayed = 'text';
        else if (flips(l.text, rec.text) && l.ground === rec.ground) stayed = 'background';
        if (stayed) {
          out.hardCodedCount++;
          if (out.hardCoded.length < maxFailures) {
            out.hardCoded.push(Object.assign(sample(el, txt), {
              stayed, lightFg: l.text, lightGround: l.ground, darkFg: rec.text, darkGround: rec.ground, ratio: d.ratio, need: d.need,
            }));
          }
        }
      }
    }
    out.checked++;
    if (d.verdict === 'pass') { out.passed++; continue; }
    if (d.verdict === 'fail') {
      out.failedCount++;
      if (out.failed.length < maxFailures) {
        out.failed.push(Object.assign(sample(el, txt), {
          ratio: d.ratio, need: d.need, large: d.large, icon, fg: d.text, ground: d.ground, gradient: d.gradient,
          px: parseFloat(cs.fontSize), weight: parseInt(cs.fontWeight, 10) || 400,
        }));
      }
      continue;
    }
    out.uncheckedCount++;
    if (out.unchecked.length < maxFailures) out.unchecked.push(Object.assign(sample(el, txt), { why: d.why }));
  }
  restoreScroll();
  return out;
})
