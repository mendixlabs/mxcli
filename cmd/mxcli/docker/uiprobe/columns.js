// SPDX-License-Identifier: Apache-2.0
//
// The column balance walk of `mxcli report ui` (docs/11-proposals/PROPOSAL_report_ui.md,
// Layer 3, "Column balance", ako/mxcli#2808). Like layout.js it is ONE function
// expression, passed to page.evaluate at each layout width; it reads boxes
// and returns data only. The clones it measures with are removed before it
// returns.
//
// A table's columns share one width. A column whose values are cut with an
// ellipsis in most rows, or wrap to three lines or more and so set the row
// height, next to a column that uses under half its width, is a table to
// rebalance: nothing overflows, so no other check sees it.
//
// Tables are HTML tables (Data Grid 1, a plain table) and ARIA grids (Data
// Grid 2: role=grid, rows of role=row, cells of role=gridcell, headers of
// role=columnheader). Per cell:
//   - its width is the cell's content box;
//   - its natural width is that of a clone of the cell with nothing allowed
//     to wrap or clip, laid out beside it (inherits the same fonts);
//   - it is cut when it, or something in it, ends in an ellipsis (or a line
//     clamp) that hides text;
//   - its lines are the distinct line boxes of its text.
// What rebalancing buys is estimated from the natural widths: the idle
// columns cut to their widest value, the width they free given to the needy
// column, the rows that would then fit, or the lines they would then take.
(function columnWalk(opts) {
  opts = opts || {};
  const maxRows = opts.maxRows || 50;
  const widgetOf = (el) => {
    for (let e = el; e; e = e.parentElement) {
      const c = [...(e.classList || [])].find((x) => x.startsWith('mx-name-'));
      if (c) return c.slice('mx-name-'.length);
    }
    return '';
  };
  const vis = (el) => !el.checkVisibility || el.checkVisibility({ checkVisibilityCSS: true });
  const px = (v) => Math.round(v);
  const pads = (el) => {
    const s = getComputedStyle(el);
    return parseFloat(s.paddingLeft) + parseFloat(s.paddingRight) + parseFloat(s.borderLeftWidth) + parseFloat(s.borderRightWidth);
  };
  const say = (el) => ((el && el.innerText) || '').trim().replace(/\s+/g, ' ');

  // The tables: each a list of header cells and rows of cells.
  const tables = [];
  for (const t of document.querySelectorAll('table')) {
    if (!vis(t) || t.closest('.mx-demouserswitcher')) continue;
    const rows = [...t.rows].filter((r) => r.closest('table') === t);
    const head = rows.find((r) => [...r.cells].every((c) => c.tagName === 'TH'));
    const body = rows.filter((r) => r !== head && [...r.cells].some((c) => c.tagName === 'TD'));
    tables.push({ el: t, head: head ? [...head.cells] : [], rows: body.map((r) => [...r.cells]) });
  }
  for (const g of document.querySelectorAll('[role=grid], [role=table], [role=treegrid]')) {
    if (g.tagName === 'TABLE' || !vis(g) || g.closest('table')) continue;
    const own = (r, sel) => [...r.querySelectorAll(sel)].filter((c) => c.closest('[role=row]') === r);
    const rows = [...g.querySelectorAll('[role=row]')].filter((r) => r.closest('[role=grid], [role=table], [role=treegrid]') === g);
    const head = rows.find((r) => own(r, '[role=columnheader]').length);
    const body = rows.map((r) => own(r, '[role=gridcell], [role=cell]')).filter((cs) => cs.length);
    tables.push({ el: g, head: head ? own(head, '[role=columnheader]') : [], rows: body });
  }

  const style = document.createElement('style');
  style.textContent = '[data-mxcli-natural], [data-mxcli-natural] * { white-space: nowrap !important; overflow: visible !important; text-overflow: clip !important; -webkit-line-clamp: none !important; max-width: none !important; flex-wrap: nowrap !important; }';
  document.head.appendChild(style);
  const clones = [];
  // natural is el's content width with nothing allowed to wrap or clip: a
  // clone laid out beside it, hidden, so it inherits the same fonts. A
  // header's filter and resizer are not its label.
  const natural = (el, header) => {
    const k = el.cloneNode(true);
    k.setAttribute('data-mxcli-natural', '');
    k.removeAttribute('id');
    for (const x of k.querySelectorAll('[id]')) x.removeAttribute('id');
    if (header) for (const x of k.querySelectorAll('.filter, .column-resizer, input, select, textarea')) x.remove();
    k.style.cssText += ';position:absolute!important;visibility:hidden!important;left:0;top:0;width:max-content!important;min-width:0!important;';
    (el.parentElement || document.body).appendChild(k);
    clones.push(k);
    return Math.max(0, k.getBoundingClientRect().width - pads(k));
  };
  const out = { tables: 0, columns: 0, findings: [] };
  try {
    for (const tb of tables) {
      const rows = tb.rows.slice(0, maxRows).filter((cs) => cs.some((c) => vis(c)));
      if (rows.length < 2) continue;
      const n = Math.max(...rows.map((cs) => cs.length));
      if (n < 2) continue;
      out.tables++;
      const cols = [];
      for (let i = 0; i < n; i++) {
        const h = tb.head[i];
        const col = { index: i, name: ((h && h.getAttribute('title')) || say(h)).trim().slice(0, 40) || 'column ' + (i + 1),
          widths: [], natural: [], cut: 0, wrapped: 0, lines: [], rows: 0, filled: 0, label: h ? natural(h, true) : 0 };
        for (const cs of rows) {
          const c = cs[i];
          if (!c || !vis(c)) continue;
          // A cell spanning columns is not one column's.
          if ((c.colSpan || 1) > 1) continue;
          const cs0 = getComputedStyle(c);
          const w = c.clientWidth - parseFloat(cs0.paddingLeft) - parseFloat(cs0.paddingRight);
          if (w <= 0) continue;
          const nat = natural(c, false);
          if (say(c) || c.querySelector('img, svg, input, select, textarea, button')) col.filled++;
          let cut = false;
          for (const e of [c, ...c.querySelectorAll('*')]) {
            const s = getComputedStyle(e);
            if (s.textOverflow === 'ellipsis' && e.scrollWidth > e.clientWidth + 1) { cut = true; break; }
            if (s.webkitLineClamp && s.webkitLineClamp !== 'none' && e.scrollHeight > e.clientHeight + 1) { cut = true; break; }
          }
          const tops = [];
          const tw = document.createTreeWalker(c, NodeFilter.SHOW_TEXT, { acceptNode: (t) => (t.nodeValue.trim() ? 1 : 2) });
          for (let t = tw.nextNode(); t; t = tw.nextNode()) {
            const rg = document.createRange();
            rg.selectNodeContents(t);
            for (const r of rg.getClientRects()) {
              if (r.width < 1) continue;
              if (!tops.some((y) => Math.abs(y - r.top) < 3)) tops.push(r.top);
            }
          }
          col.rows++;
          col.widths.push(w);
          col.natural.push(nat);
          col.lines.push(tops.length);
          if (cut) col.cut++;
          if (tops.length >= 3) col.wrapped++;
        }
        // A column with nothing in it (a spacer, the grid's settings column)
        // is not a column to take width from.
        if (col.rows && col.filled) cols.push(col);
      }
      out.columns += cols.length;
      const med = (xs) => { const s = [...xs].sort((a, b) => a - b); return s.length ? s[Math.floor(s.length / 2)] : 0; };
      for (const c of cols) {
        c.width = med(c.widths);
        c.widest = Math.max(...c.natural);
        // Cut to its widest value, a column still needs room for its header.
        c.least = Math.max(c.widest, c.label);
      }
      const widget = widgetOf(tb.el) || tb.el.tagName.toLowerCase();
      for (const c of cols) {
        const why = c.cut * 2 >= c.rows && c.cut ? 'cut' : (c.wrapped * 2 >= c.rows && c.wrapped ? 'wraps' : '');
        if (!why) continue;
        // Idle: a sibling that uses under half its width, and frees 24 px
        // or more when cut to its widest value.
        const idle = cols.filter((o) => o !== c && o.width > 0 && o.least < o.width / 2 && o.width - o.least >= 24)
          .map((o) => ({ column: o.name, width: px(o.width), widest: px(o.least) }));
        const freed = idle.reduce((a, o) => a + (o.width - o.widest), 0);
        if (freed < 24) continue;
        const wider = c.width + freed;
        const f = { widget, column: c.name, why, rows: c.rows, width: px(c.width), widest: px(c.widest), idle, freed: px(freed) };
        if (why === 'cut') {
          f.cut = c.cut;
          f.cutAfter = c.natural.filter((x) => x > wider + 1).length;
        } else {
          f.wrapped = c.wrapped;
          f.lines = c.lines.reduce((a, b) => a + b, 0);
          f.linesAfter = c.natural.reduce((a, x, j) => a + (c.lines[j] ? Math.max(1, Math.ceil(x / wider)) : 0), 0);
        }
        out.findings.push(f);
      }
    }
  } finally {
    for (const k of clones) k.remove();
    style.remove();
  }
  return out;
})
