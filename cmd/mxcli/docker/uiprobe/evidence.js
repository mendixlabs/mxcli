// SPDX-License-Identifier: Apache-2.0
//
// The evidence crops of `mxcli report ui` (docs/11-proposals/PROPOSAL_report_ui.md,
// principle 2: "screenshots are evidence, not the verdict", ako/mxcli#2808).
// Like focus.js it runs in node, after every walk, as the last thing done on
// the page: evidence(page, out, opts).
//
// Each finding names a widget; the crop finds it on the page (its mx-name-*
// class, and within it the element whose text the finding quotes), scrolls
// it into view, draws a magenta box round it and screenshots it with 24 px
// around, at most 720×400. A pair ("a + b") is boxed as one. A finding whose
// widget is not on the page, or has no size, gets no crop: the crop is
// evidence, never the finding.
//
// The crops are taken in the mode and at the width the finding was made in:
// dark-mode findings first (the page is in dark mode when the walks end),
// then light mode, a width at a time. `max` crops per page, failures before
// warnings, in the order the report lists them; the rest are counted.
(async function evidence(p, out, opts) {
  opts = opts || {};
  const max = opts.max || 0;
  const res = { shots: [], skipped: 0 };
  if (max <= 0) return res;
  const WARN = { h1: 1, 'heading-skip': 1, 'focus-faint': 1, boundary: 1, spill: 1, touching: 1, mismatched: 1, unequal: 1 };
  const targets = [];
  const seen = new Set();
  const add = (rank, key, mode, width, widget, text) => {
    if (!widget || widget === 'page' || widget === 'html' || seen.has(key)) return;
    seen.add(key);
    targets.push({ rank, key, mode, width: width || 0, widget, text: text || '' });
  };
  // Failures, in report order: contrast, WCAG, layout; then dark mode's
  // colours that do not follow; then the warnings.
  for (const f of (out.contrast && out.contrast.failed) || []) add(0, 'contrast:' + f.widget, 'light', 0, f.widget, f.text);
  for (const f of (out.contrastDark && out.contrastDark.failed) || []) add(1, 'contrast-dark:' + f.widget, 'dark', 0, f.widget, f.text);
  for (const f of (out.wcag && out.wcag.findings) || []) {
    if (f.check === 'reflow' || f.check === 'spacing') continue; // seen at another width or spacing
    add(WARN[f.check] ? 5 : 2, 'wcag:' + f.check + ':' + f.widget, 'light', 0, f.widget, f.text);
  }
  for (const l of out.layout || []) {
    if (l.error) continue;
    const lay = (check, widget, text) => add(WARN[check] ? 6 : 3, 'layout:' + check + ':' + widget, 'light', l.width, widget, text);
    if (l.hscroll && l.hscroll.widest) lay('hscroll', l.hscroll.widest.widget || l.hscroll.widest.tag, '');
    for (const c of l.cut || []) lay('cut', c.widget, c.text);
    for (const c of l.covered || []) lay('covered', c.widget, c.text);
    for (const o of l.overlap || []) lay('overlap', o.a + ' + ' + o.b, '');
    for (const s of l.small || []) lay('small', s.widget || s.tag, s.text);
    for (const s of l.spill || []) lay('spill', s.widget, s.text);
    for (const t of l.touching || []) lay('touching', t.a + ' + ' + t.b, '');
    for (const m of l.mismatched || []) lay('mismatched', m.widget, '');
    for (const u of l.unequal || []) lay('unequal', u.widget, '');
  }
  for (const h of (out.contrastDark && out.contrastDark.hardCoded) || []) add(4, 'darkmode:' + h.widget, 'dark', 0, h.widget, h.text);
  targets.sort((a, b) => a.rank - b.rank);
  const take = targets.slice(0, max);
  res.skipped = targets.length - take.length;

  // find boxes a widget in the page: its rectangle in the window after it
  // is scrolled into view, or null. "w › text" is the text inside widget w;
  // a bare name with no mx-name-* match is tried as a selector (tag.class).
  const find = ({ widget, text }) => {
    const one = (w, t) => {
      let el = null;
      try { el = document.querySelector('.mx-name-' + CSS.escape(w)); } catch (e) { el = null; }
      if (!el && /^[a-z][a-z0-9]*(\.[\w-]+)*$/i.test(w)) { try { el = document.querySelector(w); } catch (e) { el = null; } }
      if (!el) return null;
      t = (t || '').replace(/\s+/g, ' ').trim().slice(0, 24);
      if (t) {
        // The text node in it that starts with the quote: boxed as the text
        // shows, its range inside its element (a paragraph is as wide as
        // the page; a cut label's text runs past its clip).
        const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
        for (let n = walk.nextNode(); n; n = walk.nextNode()) {
          if (n.nodeValue.replace(/\s+/g, ' ').trim().startsWith(t)) return { el: n.parentElement, text: n };
        }
      }
      return { el };
    };
    const rectOf = (x) => {
      const q = x.el.getBoundingClientRect();
      if (!x.text) return q;
      const rg = document.createRange();
      rg.selectNodeContents(x.text);
      const g = rg.getBoundingClientRect();
      const l = Math.max(q.left, g.left), t = Math.max(q.top, g.top), r = Math.min(q.right, g.right), b = Math.min(q.bottom, g.bottom);
      return r > l && b > t ? { left: l, top: t, right: r, bottom: b, width: r - l, height: b - t } : q;
    };
    const parts = widget.split(' + ').map((w) => {
      const i = w.indexOf(' › ');
      return i > 0 ? one(w.slice(0, i), w.slice(i + 3)) : one(w, text);
    });
    if (parts.some((e) => !e)) return null;
    parts[0].el.scrollIntoView({ block: 'center', inline: 'nearest' });
    let l = Infinity, t = Infinity, r = -Infinity, b = -Infinity;
    for (const e of parts) {
      const q = rectOf(e);
      if (q.width < 1 || q.height < 1) return null;
      l = Math.min(l, q.left); t = Math.min(t, q.top); r = Math.max(r, q.right); b = Math.max(b, q.bottom);
    }
    const box = document.createElement('div');
    box.setAttribute('data-mxcli-evidence', '');
    box.style.cssText = 'position:fixed;pointer-events:none;z-index:2147483647;box-sizing:border-box;' +
      'border:3px solid #e6007e;outline:1px solid #ffffff;left:' + (l - 4) + 'px;top:' + (t - 4) + 'px;width:' + (r - l + 8) + 'px;height:' + (b - t + 8) + 'px';
    document.body.appendChild(box);
    return { l, t, r, b, vw: innerWidth, vh: innerHeight };
  };
  const settle = () => p.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  const shoot = async (tg) => {
    const q = await p.evaluate(find, { widget: tg.widget, text: tg.text });
    if (!q) return;
    await settle();
    // 24 px round it, inside the window, at most 720×400 from its top left.
    const x = Math.max(0, Math.floor(q.l - 24)), y = Math.max(0, Math.floor(q.t - 24));
    const w = Math.min(720, Math.ceil(q.r + 24) - x, q.vw - x), h = Math.min(400, Math.ceil(q.b + 24) - y, q.vh - y);
    if (w >= 8 && h >= 8) {
      const png = await p.screenshot({ clip: { x, y, width: w, height: h }, animations: 'disabled' });
      res.shots.push({ key: tg.key, mode: tg.mode, width: tg.width || q.vw, png: png.toString('base64') });
    }
    await p.evaluate(() => document.querySelectorAll('[data-mxcli-evidence]').forEach((e) => e.remove()));
  };

  const vp = p.viewportSize() || { width: 1280, height: 720 };
  const dark = take.filter((tg) => tg.mode === 'dark');
  if (dark.length && opts.dark) for (const tg of dark) await shoot(tg);
  if (opts.dark) {
    await p.evaluate(() => document.documentElement.classList.remove('theme-dark'));
    await p.emulateMedia({ colorScheme: 'light' });
    await settle();
  }
  const light = take.filter((tg) => tg.mode === 'light');
  for (const width of [...new Set(light.map((tg) => tg.width))]) {
    const at = width || vp.width;
    if (at !== (p.viewportSize() || vp).width) {
      await p.setViewportSize({ width: at, height: vp.height });
      await p.waitForTimeout(300);
      await settle();
    }
    for (const tg of light.filter((x) => x.width === width)) await shoot(tg);
  }
  // Text that fails in both modes and looks the same in both (a theme that
  // is dark either way): one crop, taken in both.
  const byKey = new Map(res.shots.map((s) => [s.key, s]));
  res.shots = res.shots.filter((s) => {
    if (!s.key.startsWith('contrast-dark:')) return true;
    const l = byKey.get('contrast:' + s.key.slice('contrast-dark:'.length));
    if (!l || l.png !== s.png) return true;
    l.mode = 'light, dark';
    return false;
  });
  return res;
})
