// SPDX-License-Identifier: Apache-2.0
//
// The focus walk of `mxcli report ui` (docs/11-proposals/PROPOSAL_report_ui.md,
// "WCAG beyond contrast", ako/mxcli#2808). Unlike the other walks this runs in
// node, not in the page: it drives the keyboard and takes screenshots. ONE
// async function expression, called as focusWalk(page, opts).
//
// It tabs through the loaded page, in light mode, and for each control that
// takes focus decides:
//   - focus        (2.4.7 Focus visible): nothing on screen changes when it
//                  takes focus. Measured from pixels — the control focused
//                  and blurred — over its box and 16 px around it (a field's
//                  ring is often its wrapper's, by :focus-within), so an
//                  indicator drawn by an outline, a shadow, a border, a
//                  background or a pseudo-element all count.
//   - focus-faint  (1.4.11 Non-text contrast, a warning): the change reaches
//                  3:1 against what was there before on fewer pixels than
//                  half a 1 px line around the control. Half, because a ring
//                  at a fractional position is smoothed over two or three
//                  rows of pixels and only some keep its full colour, and part
//                  of it can lie past the window's edge (measured: Atlas's
//                  2 px ring on a full-width button keeps 3:1 on one row a
//                  side). A ring under 3:1 everywhere scores 0.
//   - focus-hidden (2.4.11 Focus not obscured): the focused control is
//                  covered entirely — none of five points across it is the
//                  control — by a sticky bar or another layer. Only a layer
//                  that paints counts: a transparent one hides nothing, and
//                  widgets lay them over their own fields (Data Grid 2's date
//                  filter read as covering itself, ako/mxcli#2902). The
//                  finding names the element that paints over it.
// The walk stops when focus comes back to the first control, after `max`
// stops, or when focus leaves the page. Transitions are switched off first.
// Findings repeat per widget in a list; each is counted once with Count.
(async function focusWalk(p, opts) {
  opts = opts || {};
  const max = opts.max || 120;
  const zlib = require('zlib');

  // decode is a PNG decoder for Playwright's screenshots: 8-bit RGB or RGBA,
  // not interlaced. It returns RGBA.
  function decode(buf) {
    let pos = 8, w = 0, h = 0, type = 0;
    const idat = [];
    while (pos < buf.length) {
      const len = buf.readUInt32BE(pos), kind = buf.toString('ascii', pos + 4, pos + 8);
      const body = buf.subarray(pos + 8, pos + 8 + len);
      if (kind === 'IHDR') { w = body.readUInt32BE(0); h = body.readUInt32BE(4); type = body[9]; }
      else if (kind === 'IDAT') idat.push(body);
      else if (kind === 'IEND') break;
      pos += 12 + len;
    }
    const bpp = type === 6 ? 4 : 3, stride = w * bpp;
    const raw = zlib.inflateSync(Buffer.concat(idat));
    const px = Buffer.alloc(w * h * bpp), out = Buffer.alloc(w * h * 4);
    for (let y = 0; y < h; y++) {
      const f = raw[y * (stride + 1)], src = y * (stride + 1) + 1, dst = y * stride;
      for (let x = 0; x < stride; x++) {
        const a = x >= bpp ? px[dst + x - bpp] : 0, b = y ? px[dst - stride + x] : 0, c = x >= bpp && y ? px[dst - stride + x - bpp] : 0;
        let v = raw[src + x];
        if (f === 1) v += a;
        else if (f === 2) v += b;
        else if (f === 3) v += (a + b) >> 1;
        else if (f === 4) { const q = a + b - c, pa = Math.abs(q - a), pb = Math.abs(q - b), pc = Math.abs(q - c); v += pa <= pb && pa <= pc ? a : pb <= pc ? b : c; }
        px[dst + x] = v & 255;
      }
    }
    for (let i = 0, j = 0; i < w * h; i++, j += bpp) {
      out[i * 4] = px[j]; out[i * 4 + 1] = px[j + 1]; out[i * 4 + 2] = px[j + 2]; out[i * 4 + 3] = bpp === 4 ? px[j + 3] : 255;
    }
    return { w, h, data: out };
  }
  const lin = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
  const lum = (d, i) => 0.2126 * lin(d[i]) + 0.7152 * lin(d[i + 1]) + 0.0722 * lin(d[i + 2]);
  // diff counts the pixels that changed, those whose new colour is 3:1 or
  // more from the old, and the best ratio.
  function diff(a, b) {
    let changed = 0, strong = 0, best = 1;
    for (let i = 0; i < a.data.length && i < b.data.length; i += 4) {
      if (Math.abs(a.data[i] - b.data[i]) + Math.abs(a.data[i + 1] - b.data[i + 1]) + Math.abs(a.data[i + 2] - b.data[i + 2]) < 12) continue;
      changed++;
      const x = lum(a.data, i), y = lum(b.data, i), r = (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
      if (r >= 3) strong++;
      if (r > best) best = r;
    }
    return { changed, strong, best };
  }
  if (opts.decodeOnly) return { decode, diff };

  const out = { findings: [], focusable: 0, stopped: '' };
  const seen = {};
  const add = (f) => {
    const k = f.check + '|' + f.widget; // a list repeats its widgets; the first one's detail stands
    if (seen[k]) { seen[k].count++; return; }
    f.count = 1;
    seen[k] = f;
    out.findings.push(f);
  };

  await p.evaluate(() => {
    const s = document.createElement('style');
    s.setAttribute('data-mxcli-focus', '');
    s.textContent = '*,*::before,*::after{transition:none!important;animation:none!important;caret-color:transparent!important}';
    document.head.appendChild(s);
    if (document.activeElement && document.activeElement.blur) document.activeElement.blur();
    window.scrollTo(0, 0);
  });

  // inspect reads the focused control: its widget, whether anything else
  // covers it, and the region its indicator can be drawn in.
  const inspect = () => {
    const el = document.activeElement;
    if (!el || el === document.body || el === document.documentElement) return null;
    if (el.closest('.mx-demouserswitcher') || el.tagName === 'IFRAME') return { skip: true };
    window.__mxcliFocused = el;
    // paints: the element draws something of its own at its place — a
    // background, a border, text, or it is replaced content (an image, a
    // canvas, a field) — and is not fully transparent.
    const paints = (e) => {
      const s = getComputedStyle(e);
      if (parseFloat(s.opacity) === 0 || s.visibility !== 'visible') return false;
      const clear = (c) => c === 'transparent' || /^rgba\(.*,\s*0\)$/.test(c) || /\/\s*0\)$/.test(c);
      if (!clear(s.backgroundColor) || (s.backgroundImage && s.backgroundImage !== 'none')) return true;
      if (['Top', 'Right', 'Bottom', 'Left'].some((k) => parseFloat(s['border' + k + 'Width']) > 0 && s['border' + k + 'Style'] !== 'none' && !clear(s['border' + k + 'Color']))) return true;
      if (/^(IMG|SVG|CANVAS|VIDEO|INPUT|SELECT|TEXTAREA|BUTTON|IFRAME|svg)$/.test(e.tagName)) return true;
      return [...e.childNodes].some((c) => c.nodeType === 3 && c.nodeValue.trim());
    };
    // A control is known by the element, not its place: a fixed header's
    // place on the page changes as the page scrolls.
    const seenEls = window.__mxcliSeen || (window.__mxcliSeen = new Set());
    if (!window.__mxcliFirst) window.__mxcliFirst = el;
    const back = el === window.__mxcliFirst && seenEls.has(el);
    seenEls.add(el);
    const w = el.closest('[class*="mx-name-"]');
    const c = w && [...w.classList].find((x) => x.startsWith('mx-name-'));
    const widget = c ? c.slice(8) : el.tagName.toLowerCase();
    const r = el.getBoundingClientRect();
    const vw = innerWidth, vh = innerHeight;
    // Covered: none of five points across it is the control.
    let mine = 0;
    const by = [];
    for (const [fx, fy] of [[0.5, 0.5], [0.15, 0.15], [0.85, 0.15], [0.15, 0.85], [0.85, 0.85]]) {
      const x = r.left + fx * r.width, y = r.top + fy * r.height;
      if (x < 0 || y < 0 || x >= vw || y >= vh) { if (!by.includes('the edge of the window')) by.push('the edge of the window'); continue; }
      // Down the stack at the point to the control, past what paints
      // nothing; the first thing that paints, before it, covers it.
      let t = null;
      for (const e of document.elementsFromPoint(x, y)) {
        if (el.contains(e) || e.contains(el)) break;
        if (paints(e)) { t = e; break; }
      }
      if (!t) { mine++; continue; }
      const tw = t.closest('[class*="mx-name-"]');
      const tc = tw && [...tw.classList].find((x) => x.startsWith('mx-name-'));
      let name = tc ? tc.slice(8) : t.tagName.toLowerCase();
      if (tw && tw !== t) name += ' › ' + t.tagName.toLowerCase() + [...t.classList].slice(0, 2).map((x) => '.' + x).join('');
      if (!by.includes(name)) by.push(name);
    }
    // The region: the control and 16 px around it, inside the window — room
    // for a ring drawn by a wrapper (a field's, by :focus-within) as well as
    // its own outline.
    const L = Math.max(0, Math.floor(r.left - 16)), T = Math.max(0, Math.floor(r.top - 16));
    const R = Math.min(vw, Math.ceil(r.right + 16)), B = Math.min(vh, Math.ceil(r.bottom + 16));
    // The line a ring would draw: the sides inside the window, at the
    // length they show.
    const vis = { w: Math.max(0, Math.min(vw, r.right) - Math.max(0, r.left)), h: Math.max(0, Math.min(vh, r.bottom) - Math.max(0, r.top)) };
    const line = (r.top >= 0 ? vis.w : 0) + (r.bottom <= vh ? vis.w : 0) + (r.left >= 0 ? vis.h : 0) + (r.right <= vw ? vis.h : 0);
    return {
      back, widget, tag: el.tagName.toLowerCase(), mine, by, size: r.width * r.height,
      clip: R > L && B > T ? { x: L, y: T, width: R - L, height: B - T } : null,
      perimeter: Math.round(line),
    };
  };

  await p.evaluate(() => { window.__mxcliSeen = new Set(); window.__mxcliFirst = null; });
  let bodies = 0, i = 0, any = false;
  for (; i < max; i++) {
    await p.keyboard.press('Tab');
    const info = await p.evaluate(inspect);
    if (!info) {
      if (any && ++bodies >= 2) break; // focus left the page
      continue;
    }
    bodies = 0;
    if (info.skip) continue;
    if (info.back) break;
    any = true;
    out.focusable++;
    const base = { widget: info.widget, tag: info.tag };
    if (!info.size || !info.clip) {
      add(Object.assign({ check: 'focus', criterion: '2.4.7', detail: 'takes focus but has no size, so nothing shows it' }, base));
      continue;
    }
    if (info.mine === 0) {
      add(Object.assign({ check: 'focus-hidden', criterion: '2.4.11', detail: 'covered entirely by ' + info.by.join(', ') + ' when it has focus' }, base));
      continue;
    }
    const on = decode(await p.screenshot({ clip: info.clip, animations: 'disabled' }));
    await p.evaluate(() => window.__mxcliFocused && window.__mxcliFocused.blur());
    const off = decode(await p.screenshot({ clip: info.clip, animations: 'disabled' }));
    await p.evaluate(() => window.__mxcliFocused && window.__mxcliFocused.focus({ preventScroll: true }));
    const d = diff(on, off);
    const scale = on.w / info.clip.width || 1;
    const line = Math.round(info.perimeter * scale / 2);
    if (d.changed === 0) {
      add(Object.assign({ check: 'focus', criterion: '2.4.7', detail: 'nothing on screen changes when it takes focus' }, base));
    } else if (d.strong < line) {
      add(Object.assign({ check: 'focus-faint', criterion: '1.4.11', detail: 'its focus indicator reaches 3:1 on ' + d.strong + ' px, under half a 1 px line around it (' + line + ' px); at best ' + d.best.toFixed(2) + ':1' }, base));
    }
  }
  if (i >= max) out.stopped = 'stopped after ' + max + ' controls';
  await p.evaluate(() => {
    if (document.activeElement && document.activeElement.blur) document.activeElement.blur();
    delete window.__mxcliSeen; delete window.__mxcliFirst; delete window.__mxcliFocused;
    const s = document.querySelector('style[data-mxcli-focus]');
    if (s) s.remove();
    window.scrollTo(0, 0);
  });
  return out;
})
