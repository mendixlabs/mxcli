// SPDX-License-Identifier: Apache-2.0
//
// The layout walk of `mxcli report ui` (docs/11-proposals/PROPOSAL_report_ui.md,
// Layer 3, ako/mxcli#2808). Like contrast.js it is ONE function expression,
// passed to page.evaluate at each viewport width; it reads element boxes and
// computed styles and returns data only.
//
// What it decides, and why (measured 2026-12-04 on GitPizza, Mendix 11.16, at
// 1280, 768 and 390 px):
//   - Cut-off text is text PARTLY outside an ancestor that clips without
//     scrolling (overflow hidden or clip). Text entirely outside is hidden on
//     purpose (a collapsed sidebar) and skipped; a scrolling box shows the rest
//     by scrolling. Every clipping ancestor counts, not only the nearest.
//   - Vertically, text is measured by its em box, not its line box: a font's
//     line box is taller than the em (28 px for a 24 px icon), and every icon
//     span that clips to 24 px read as "cut by 2 px" until it was.
//   - Spilling text runs past the nearest ancestor that draws a box (background
//     or border); the page itself (body, the scrolling regions) is not a box.
//   - Covered text is text another element paints over, found by asking the
//     browser what is on top at points along each line: spilled text under the
//     next card, or an alert wider than its grid column under the next column
//     (Data Grid 2's "Unable to get filter store" at 768 px on Spike), which
//     spills out of nothing because its own box is as wide as it is. Only
//     text in the window is sampled, and only where no scrolling box hides it.
//   - A fixed or sticky bar over in-flow content only overlaps it if no
//     scrolling frees it: a bottom bar with the page scrolled to its end (the
//     last row stuck under it), a top bar at the start. GitPizza's bottom
//     navigation covers a call-to-action at 390 px until the page scrolls.
//   - Touching buttons must both look like buttons (a background, or a border
//     all round): GitPizza's menu rows and tabs, clickable containers with
//     role=button, sit edge to edge by design and were 35 of 40 findings.
//   - Small targets follow WCAG 2.5.8: under 24×24 CSS px, unless a 24 px
//     circle on its centre keeps clear of every other target (spacing), it is
//     a link inside a sentence, or a control the browser draws unstyled.
//   - Unequal siblings (ako/mxcli#2901) are repeated siblings of one kind in
//     one row, at least one drawing a box, whose heights differ by more than
//     2 px: KPI cards of 90 to 151 px because some have a subtitle. Atlas
//     puts each card alone in a layout-grid column, and the columns stretch
//     to one height while the cards in them do not, so a column holding one
//     element and drawing nothing stands for that element. Widths count only
//     between boxes of boxes (a tile, a card), never controls or leaves: a
//     chip, a button or a cell is as wide as its text by design; and only
//     from a tenth of the widest (ako/mxcli#3302). Table rows
//     are column balance's business.
//   - A mismatched control group is an .input-group, or a flex row, whose
//     parts — each one control, the field itself or a button nested in a
//     selector, seen as the outermost box it draws — are joined edge to edge
//     with a text field among them, and differ in height or in top or bottom
//     edge by more than 1 px: Data Grid 2's 38 px operator button beside its
//     32 px filter field. A label or a checkbox beside a field, a row of
//     buttons with no field, and a field a gap away from a button (a
//     toolbar: GitPizza's search and cart) are not groups.
(function layoutWalk(opts) {
  opts = opts || {};
  const max = opts.max || 40;
  const widgetOf = (el) => {
    for (let e = el; e; e = e.parentElement) {
      const c = [...(e.classList || [])].find((x) => x.startsWith('mx-name-'));
      if (c) return c.slice('mx-name-'.length);
    }
    return '';
  };
  // label names an element: its widget when it is one, else the widget it
  // is in and what it says ("dataGrid21 › Contains"), else its tag and class.
  const label = (el) => {
    const own = [...(el.classList || [])].find((x) => x.startsWith('mx-name-'));
    if (own) return own.slice('mx-name-'.length);
    const w = widgetOf(el);
    const say = (el.getAttribute('aria-label') || el.getAttribute('title') || (el.children.length === 0 ? el.textContent : '') || '').trim().replace(/\s+/g, ' ').slice(0, 30);
    const tag = el.tagName.toLowerCase() + (el.classList.length ? '.' + [...el.classList].slice(0, 2).join('.') : '');
    return w ? w + ' › ' + (say || tag) : tag;
  };
  const vis = (el) => !el.checkVisibility || el.checkVisibility({ checkVisibilityCSS: true });
  const skip = (el) => el.closest('.mx-demouserswitcher, script, style, noscript, [aria-hidden="true"]');
  const transparent = (c) => c === 'transparent' || /^rgba\(.*,\s*0\)$/.test(c) || /\/\s*0\)$/.test(c);
  const draws = (s) => !transparent(s.backgroundColor) ||
    ['Top', 'Right', 'Bottom', 'Left'].some((k) => parseFloat(s['border' + k + 'Width']) > 0 && s['border' + k + 'Style'] !== 'none');
  const clips = (v) => v === 'hidden' || v === 'clip';
  // An icon font's glyph is a picture, not text that reads cut: its advance
  // is often wider than the span sized for it. Same list as contrast.js.
  const iconFont = /material (icons|symbols)|glyphicons|font ?awesome|^"?atlas|icomoon|fontello/i;
  const scrolls = (v) => v === 'auto' || v === 'scroll';
  const padBox = (el) => {
    const r = el.getBoundingClientRect();
    return { l: r.left + el.clientLeft, t: r.top + el.clientTop, r: r.left + el.clientLeft + el.clientWidth, b: r.top + el.clientTop + el.clientHeight };
  };
  const px = (v) => Math.round(v);
  const se = document.scrollingElement || document.documentElement;
  // The page's own scrolling regions are not boxes text can spill out of.
  const pageBoxes = new Set([se, document.documentElement, document.body,
    ...document.querySelectorAll('.mx-scrollcontainer-wrapper, .region-content, .mx-page, .mx-placeholder')]);
  const fixedOf = (el) => {
    for (let a = el; a && a !== document.body; a = a.parentElement) {
      const p = getComputedStyle(a).position;
      if (p === 'fixed' || p === 'sticky') return a;
    }
    return null;
  };
  const out = { width: innerWidth, texts: 0, controls: 0, hscroll: null,
    cut: [], spill: [], covered: [], overlap: [], small: [], touching: [], unequal: [], mismatched: [],
    counts: { cut: 0, spill: 0, covered: 0, overlap: 0, small: 0, touching: 0, unequal: 0, mismatched: 0 } };
  const push = (k, v) => { out.counts[k]++; if (out[k].length < max) out[k].push(v); };

  // Horizontal scroll: the page is wider than the window.
  for (const s of [se, document.body, ...document.querySelectorAll('.mx-scrollcontainer-wrapper, .region-content')]) {
    if (s && s.scrollWidth > s.clientWidth + 1 && (s === se || !clips(getComputedStyle(s).overflowX))) {
      // The element reaching furthest right that widens the page: one inside a
      // box that clips or scrolls sideways is contained by it.
      const contained = (el) => {
        for (let a = el.parentElement; a && a !== s && a !== document.body; a = a.parentElement) {
          if (getComputedStyle(a).overflowX !== 'visible') return true;
        }
        return false;
      };
      let widest = null;
      for (const el of document.body.querySelectorAll('*')) {
        if (skip(el) || !vis(el)) continue;
        const r = el.getBoundingClientRect();
        if (r.right > innerWidth + 1 && contained(el)) continue;
        if (r.right > innerWidth + 1 && (!widest || r.right > widest.right)) widest = { right: px(r.right), widget: widgetOf(el), tag: el.tagName.toLowerCase() };
      }
      out.hscroll = { scrollWidth: s.scrollWidth, clientWidth: s.clientWidth, widest };
      break;
    }
  }

  const ctrlSel = 'button, a[href], input:not([type=hidden]), select, textarea, [role=button], [role=link], [role=checkbox], [role=radio], [role=tab], [role=switch], [role=menuitem]';
  // over is the element painted over the text at (x, y), if one is: not the
  // text's own element, an ancestor or a descendant, not a fixed bar passing
  // over it (it scrolls away), and one that paints (a background, a border or
  // text of its own); a transparent wrapper on top hides nothing.
  // inlineIn is the block an inline element flows in; null for one that is
  // not inline.
  const inlineIn = (el) => {
    if (getComputedStyle(el).display !== 'inline') return null;
    let b = el.parentElement;
    while (b && getComputedStyle(b).display === 'inline') b = b.parentElement;
    return b;
  };
  const over = (el, x, y) => {
    if (!(x >= 0 && y >= 0 && x < innerWidth && y < innerHeight)) return null;
    const hit = document.elementFromPoint(x, y);
    if (!hit || hit === el || el.contains(hit) || hit.contains(el) || fixedOf(hit)) return null;
    // Two inline runs of one line container sit side by side, never one over
    // the other; the hit test at a run's last pixel can land on the next run
    // (measured: the trailing space of a span in a line of code).
    if (inlineIn(el) && inlineIn(el) === inlineIn(hit)) return null;
    const s = getComputedStyle(hit);
    if (parseFloat(s.opacity) === 0) return null;
    const ownText = [...hit.childNodes].some((c) => c.nodeType === 3 && c.nodeValue.trim());
    return draws(s) || ownText ? hit : null;
  };

  // Text: cut off, spilling out of its box, or painted over.
  const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT, { acceptNode: (n) => (n.nodeValue.trim() ? 1 : 2) });
  const seen = new Set();
  const rest = []; // text to sample for something painted over it
  for (let n = tw.nextNode(); n; n = tw.nextNode()) {
    const el = n.parentElement;
    if (!el || seen.has(el) || skip(el) || !vis(el)) continue;
    seen.add(el);
    const rg = document.createRange();
    rg.selectNodeContents(n);
    const box = rg.getBoundingClientRect();
    if (box.width < 1 || box.height < 1) continue;
    out.texts++;
    const es = getComputedStyle(el);
    // An ellipsis is a choice, not a defect: the reader is told text is hidden.
    if (es.textOverflow === 'ellipsis' && el.scrollWidth > el.clientWidth + 1) continue;
    const line = rg.getClientRects()[0] || box;
    const inset = Math.max(0, (line.height - parseFloat(es.fontSize)) / 2);
    const t = { l: box.left, r: box.right, t: box.top + inset, b: box.bottom - inset };
    const icon = iconFont.test((es.fontFamily || '').split(',')[0].trim());
    const own = { ...t }; // t is narrowed by scrolling boxes below; a spill is from its own box
    const text = n.nodeValue.trim().replace(/\s+/g, ' ').slice(0, 60);
    const widget = widgetOf(el);
    // scrolled: a box that scrolls lies between the text and the box it
    // would spill from (or is that box): what runs past it is scrolled to.
    let hidden = false, cut = null, boxAnc = null, scrolled = false;
    for (let a = el; a && a !== document.documentElement; a = a.parentElement) {
      const s = getComputedStyle(a);
      if (!boxAnc && !pageBoxes.has(a) && (scrolls(s.overflowX) || scrolls(s.overflowY))) scrolled = true;
      if (!boxAnc && !pageBoxes.has(a) && draws(s)) boxAnc = a;
      // A box that scrolls hides nothing: text below its fold, or past its
      // edge, is reached by scrolling it (Atlas's content region, a code
      // block, a carousel). So a box further out sees the text only within
      // the scroller's window: clamped to it, or, when it lies wholly
      // outside, the window itself, where scrolling brings it. A cut found
      // inside the scroller stands: scrolling shows the cut.
      const sx = scrolls(s.overflowX), sy = scrolls(s.overflowY);
      if ((sx || sy) && !cut) {
        const c = padBox(a);
        if (sx) {
          const l = Math.max(t.l, c.l), r = Math.min(t.r, c.r);
          [t.l, t.r] = r > l ? [l, r] : [c.l, Math.min(c.r, c.l + (t.r - t.l))];
        }
        if (sy) {
          const tp = Math.max(t.t, c.t), b = Math.min(t.b, c.b);
          [t.t, t.b] = b > tp ? [tp, b] : [c.t, Math.min(c.b, c.t + (t.b - t.t))];
        }
      }
      const cx = clips(s.overflowX), cy = clips(s.overflowY);
      if (!cx && !cy) continue;
      const c = padBox(a);
      if ((cx && (t.r <= c.l || t.l >= c.r)) || (cy && (t.b <= c.t || t.t >= c.b))) { hidden = true; break; }
      if (cut) continue;
      const overX = cx ? Math.max(c.l - t.l, t.r - c.r) : 0;
      const overY = cy ? Math.max(c.t - t.t, t.b - c.b) : 0;
      if (overX > 1 || overY > 1) cut = { widget, text, by: label(a), axis: overX >= overY ? 'x' : 'y', px: px(Math.max(overX, overY)) };
    }
    if (hidden) continue;
    if (cut && !icon) { push('cut', cut); continue; }
    if (cut) continue;
    if (boxAnc && !scrolled) {
      const b = boxAnc.getBoundingClientRect();
      const right = own.r - b.right, left = b.left - own.l, below = own.b - b.bottom;
      const most = Math.max(right, left, below);
      if (most > 1) {
        const rec = { widget, text, box: label(boxAnc), px: px(most) };
        // Is the spilled part painted over? Sample it.
        const x = right > 1 ? (b.right + own.r) / 2 : left > 1 ? (own.l + b.left) / 2 : (own.l + own.r) / 2;
        const y = below > 1 ? (b.bottom + own.b) / 2 : (own.t + own.b) / 2;
        const hit = over(el, x, y);
        if (hit) { rec.under = label(hit); push('covered', rec); } else push('spill', rec);
        continue;
      }
    }
    // Painted over inside its own box: sampled below, once the page is
    // scrolled to it. What scrolling boxes show of it (t) is kept relative to
    // its rect, which moves with the page.
    const at = rg.getBoundingClientRect();
    rest.push({ el, rg, widget, text, boxAnc, dt: { l: t.l - at.left, r: t.r - at.left, t: t.t - at.top, b: t.b - at.top } });
  }

  // Sample the rest a window at a time, scrolling the page (Atlas scrolls
  // its content region, not the document) so text below the fold is on
  // screen; then put the scroll back. At each point along each line (start,
  // middle, end, within what scrolling boxes show), is something on top?
  const pager = [se, ...document.querySelectorAll('.mx-scrollcontainer-wrapper, .region-content')]
    .filter((x) => x === se || scrolls(getComputedStyle(x).overflowY))
    .reduce((m, x) => (x.scrollHeight - x.clientHeight > m.scrollHeight - m.clientHeight ? x : m), se);
  const top0 = pager.scrollTop;
  const view = Math.max(100, Math.min(pager.clientHeight, innerHeight) - 20);
  for (let step = 0, y0 = 0; rest.length && step < 30; step++, y0 += view) {
    pager.scrollTop = y0;
    const left = [];
    for (const c of rest) {
      const at = c.rg.getBoundingClientRect();
      const mid = (at.top + at.bottom) / 2;
      // Not yet in the window: a later step reaches it, unless this is the end.
      if ((mid < 0 || mid >= innerHeight) && pager.scrollTop + pager.clientHeight < pager.scrollHeight - 1) { left.push(c); continue; }
      const t = { l: at.left + c.dt.l, r: at.left + c.dt.r, t: at.top + c.dt.t, b: at.top + c.dt.b };
      let hit = null;
      for (const ln of [...c.rg.getClientRects()].slice(0, 6)) {
        const y = Math.max(t.t, Math.min(t.b, (ln.top + ln.bottom) / 2));
        const l = Math.max(ln.left, t.l), r = Math.min(ln.right, t.r);
        if (r - l < 2) continue;
        for (const x of [l + 1, (l + r) / 2, r - 1]) if ((hit = over(c.el, x, y))) break;
        if (hit) break;
      }
      // A control's label under another control is that pair's overlap.
      if (hit && c.el.closest(ctrlSel) && hit.closest(ctrlSel)) hit = null;
      if (hit) push('covered', { widget: c.widget, text: c.text, box: c.boxAnc ? label(c.boxAnc) : '', under: label(hit), px: 0 });
    }
    rest.length = 0;
    rest.push(...left);
    if (pager.scrollTop + pager.clientHeight >= pager.scrollHeight - 1) break;
  }
  pager.scrollTop = top0;

  // Controls: overlapping, too small, touching.
  const ctrls = [...document.querySelectorAll(ctrlSel)]
    .filter((e) => !skip(e) && vis(e))
    .map((e) => ({ e, r: e.getBoundingClientRect(), fx: fixedOf(e) }))
    .filter((x) => x.r.width > 0 && x.r.height > 0)
    // A control inside another (an icon link in a button) is one target.
    .filter((x, _, all) => !all.some((o) => o.e !== x.e && o.e.contains(x.e)));
  out.controls = ctrls.length;
  const scrollers = [se, ...document.querySelectorAll('*')].filter((x, i) => i === 0 ||
    (x.scrollHeight > x.clientHeight + 1 && scrolls(getComputedStyle(x).overflowY)));
  const saved = scrollers.map((x) => x.scrollTop);
  scrollers.forEach((x) => { x.scrollTop = x.scrollHeight; });
  const atEnd = ctrls.map((x) => x.e.getBoundingClientRect());
  scrollers.forEach((x) => { x.scrollTop = 0; });
  const atStart = ctrls.map((x) => x.e.getBoundingClientRect());
  scrollers.forEach((x, i) => { x.scrollTop = saved[i]; });
  const meet = (a, b) => ({
    x: Math.min(a.right, b.right) - Math.max(a.left, b.left),
    y: Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top),
  });
  // A button that looks like one draws a box: a background, or a border all
  // round. Mendix gives every clickable container role=button, and a menu's
  // rows or a tab bar sit edge to edge by design with no box of their own.
  const boxed = (e) => {
    const s = getComputedStyle(e);
    return !transparent(s.backgroundColor) ||
      ['Top', 'Right', 'Bottom', 'Left'].every((k) => parseFloat(s['border' + k + 'Width']) > 0 && s['border' + k + 'Style'] !== 'none');
  };
  const isButton = (e) => (e.tagName === 'BUTTON' || e.getAttribute('role') === 'button' || /\bbtn\b/.test(e.className)) && boxed(e);
  // Joined on purpose: a button group, an input's add-ons, a tab bar, and a
  // pager (Data Grid 2's .pagination-bar puts its first/previous/next/last
  // buttons edge to edge) or any toolbar or navigation.
  const joined = (a, b) => { const g = a.closest('.btn-group, .input-group, .pagination-bar, .pagination, nav, [role=group], [role=tablist], [role=radiogroup], [role=toolbar], [role=navigation]'); return g && g.contains(b); };
  for (let i = 0; i < ctrls.length; i++) {
    for (let j = i + 1; j < ctrls.length; j++) {
      const a = ctrls[i], b = ctrls[j];
      let m = meet(a.r, b.r);
      if (!!a.fx !== !!b.fx) {
        // A bar fixed to the bottom covers a control for good only if it
        // still does with the page scrolled to its end (the last row under
        // a bottom bar); a bar at the top, only at the start.
        const bar = a.fx ? a.r : b.r;
        const at = (bar.top + bar.bottom) / 2 > innerHeight / 2 ? atEnd : atStart;
        m = meet(at[i], at[j]);
        if (m.x > 1 && m.y > 1) push('overlap', { a: label(a.e), b: label(b.e), w: px(m.x), h: px(m.y) });
        continue;
      }
      if (m.x > 1 && m.y > 1) {
        push('overlap', { a: label(a.e), b: label(b.e), w: px(m.x), h: px(m.y) });
        continue;
      }
      if (isButton(a.e) && isButton(b.e) && !joined(a.e, b.e)) {
        const gap = m.y > 1 ? -m.x : m.x > 1 ? -m.y : null;
        if (gap !== null && gap < 4) push('touching', { a: label(a.e), b: label(b.e), gap: Math.round(gap * 10) / 10 });
      }
    }
  }
  for (const { e, r, fx } of ctrls) {
    if (r.width >= 24 && r.height >= 24) continue;
    const s = getComputedStyle(e);
    if (e.tagName === 'A' && s.display === 'inline' && e.parentElement &&
      [...e.parentElement.childNodes].some((n) => n.nodeType === 3 && n.nodeValue.trim())) continue;
    if (e.tagName === 'INPUT' && /^(checkbox|radio)$/.test(e.type) && s.appearance !== 'none') continue;
    // WCAG's spacing test: a 24 px circle on the centre of each small target
    // must not meet another target, nor another small target's circle.
    const cx = (r.left + r.right) / 2, cy = (r.top + r.bottom) / 2;
    const small = (q) => q.width < 24 || q.height < 24;
    // A fixed bar passes over the page as it scrolls: it does not crowd an
    // in-flow target (if it covers one for good, that is an overlap).
    const crowded = ctrls.some((o) => o.e !== e && !o.fx === !fx && (
      Math.hypot(Math.max(o.r.left - cx, 0, cx - o.r.right), Math.max(o.r.top - cy, 0, cy - o.r.bottom)) < 12 ||
      (small(o.r) && Math.hypot((o.r.left + o.r.right) / 2 - cx, (o.r.top + o.r.bottom) / 2 - cy) < 24)));
    if (crowded) push('small', { widget: widgetOf(e), tag: e.tagName.toLowerCase(), text: (e.getAttribute('aria-label') || e.textContent || e.value || '').trim().slice(0, 40), w: px(r.width), h: px(r.height) });
  }

  // Unequal siblings: repeated children of one kind in one row.
  const kids = (el) => [...el.children].filter((c) => !skip(c) && vis(c) && c.getBoundingClientRect().width > 0);
  // A wrapper that draws nothing and holds one element stands for it (a
  // layout-grid column round its card).
  const stand = (c) => {
    for (let k; !draws(getComputedStyle(c)) && (k = kids(c)).length === 1;) c = k[0];
    return c;
  };
  // One kind: one tag (and an input's type: a field and a checkbox are not
  // alike) with the same classes, bar the widget's own name.
  const kind = (e) => e.tagName.toLowerCase() + (e.tagName === 'INPUT' ? '[' + e.type + ']' : '') + '.' + [...e.classList].filter((x) => !x.startsWith('mx-name-')).sort().join('.');
  for (const par of document.body.querySelectorAll('*')) {
    if (skip(par) || par.closest('table, [role=grid], [role=treegrid], [role=row]')) continue;
    const cs = kids(par);
    if (cs.length < 2) continue;
    const by = new Map();
    for (const c of cs) {
      const e = stand(c);
      const k = kind(c) + '>' + kind(e);
      if (!by.has(k)) by.set(k, []);
      by.get(k).push({ e, r: e.getBoundingClientRect() });
    }
    for (const [, g] of by) {
      if (g.length < 2 || !g.some((x) => draws(getComputedStyle(x.e)))) continue;
      // Rows: what meets the first of the row vertically, left to right.
      g.sort((a, b) => a.r.top - b.r.top || a.r.left - b.r.left);
      const rows = [];
      for (const x of g) {
        const row = rows.find((rw) => x.r.top < rw[0].r.bottom && x.r.bottom > rw[0].r.top);
        if (row) row.push(x); else rows.push([x]);
      }
      for (const row of rows) {
        if (row.length < 2) continue;
        const hs = row.map((x) => x.r.height);
        const wide = row.every((x) => kids(x.e).length >= 2 && !x.e.matches(ctrlSel));
        const ws = row.map((x) => x.r.width);
        const dh = Math.max(...hs) - Math.min(...hs);
        // A width difference counts from a tenth of the widest: a few px is
        // text wrapping in a grid of equal columns, not a design choice
        // (ako/mxcli#3302: KPI cards 107 to 112 px wide at 390 px).
        let dw = wide ? Math.max(...ws) - Math.min(...ws) : 0;
        if (dw < Math.max(...ws) / 10) dw = 0;
        if (dh > 2 || dw > 2) {
          push('unequal', { widget: label(par), kind: kind(row[0].e).replace(/\.$/, ''), n: row.length,
            minH: px(Math.min(...hs)), maxH: px(Math.max(...hs)), ...(dw ? { minW: px(Math.min(...ws)), maxW: px(Math.max(...ws)) } : {}) });
        }
      }
    }
  }

  // Mismatched control groups: the parts of an input group out of line.
  const field = (e) => e.matches('textarea, select, input:not([type=checkbox]):not([type=radio]):not([type=button]):not([type=submit]):not([type=reset]):not([type=hidden])');
  const ctrlIn = (c) => {
    const own = c.matches(ctrlSel) ? [c] : [];
    const all = [...own, ...c.querySelectorAll(ctrlSel)].filter((e) => vis(e) && !skip(e) &&
      !(e.tagName === 'INPUT' && /^(checkbox|radio)$/.test(e.type)) && e.getBoundingClientRect().height > 0);
    return all.length === 1 ? all[0] : null;
  };
  for (const g of document.body.querySelectorAll('*')) {
    if (skip(g) || !vis(g)) continue;
    const s = getComputedStyle(g);
    if (!g.classList.contains('input-group') && !(/flex$/.test(s.display) && !s.flexDirection.startsWith('column'))) continue;
    // Each part is seen as the outermost box it draws round its control (a
    // borderless input in a bordered wrapper is the wrapper), else the
    // control itself.
    const parts = kids(g).map((c) => {
      const e = ctrlIn(c);
      if (!e) return null;
      let frame = e;
      for (let a = e; a && a !== g; a = a.parentElement) if (draws(getComputedStyle(a))) frame = a;
      return { e, r: frame.getBoundingClientRect() };
    }).filter(Boolean);
    if (parts.length < 2 || !parts.some((x) => field(x.e))) continue;
    const rs = parts.map((x) => x.r);
    // Parts on one line only: a group that wraps has nothing to line up. And
    // joined into one control, each against the next: a field and a button
    // apart are a toolbar (GitPizza's search beside its cart button).
    if (rs.some((r) => r.top >= rs[0].bottom || r.bottom <= rs[0].top)) continue;
    if (rs.some((r, i) => i > 0 && Math.abs(r.left - rs[i - 1].right) > 2)) continue;
    const hs = rs.map((r) => px(r.height));
    const edge = Math.max(Math.max(...rs.map((r) => r.top)) - Math.min(...rs.map((r) => r.top)),
      Math.max(...rs.map((r) => r.bottom)) - Math.min(...rs.map((r) => r.bottom)));
    if (Math.max(...hs) - Math.min(...hs) > 1 || edge > 1) {
      push('mismatched', { widget: label(g), parts: parts.map((x) => label(x.e)), heights: hs, edge: px(edge) });
    }
  }
  return out;
})
