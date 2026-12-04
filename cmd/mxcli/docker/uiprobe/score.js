// SPDX-License-Identifier: Apache-2.0
//
// The score walk of `mxcli report ui` (docs/11-proposals/PROPOSAL_report_ui.md,
// "Visual consistency score", ako/mxcli#2808). Like the other walks it is ONE
// function expression, passed to page.evaluate; it returns measures only, and
// the report turns them into part scores (projectreport/ui_score.go), so a
// formula can change without touching the browser.
//
// Every part counts what the page shows: visible elements, outside the demo
// user switcher, icon-font glyphs not counted as text.
(function scoreWalk(opts) {
  opts = opts || {};
  const top = opts.top || 8; // the worst offenders listed per part
  const iconFont = /material (icons|symbols)|glyphicons|font ?awesome|^"?atlas|icomoon|fontello/i;
  const skip = (el) => el.closest('.mx-demouserswitcher, script, style, noscript, [aria-hidden="true"]');
  const vis = (el) => !el.checkVisibility || el.checkVisibility({ checkVisibilityCSS: true });
  const widgetOf = (el) => {
    for (let e = el; e; e = e.parentElement) {
      const c = [...(e.classList || [])].find((x) => x.startsWith('mx-name-'));
      if (c) return c.slice('mx-name-'.length);
    }
    return '';
  };
  // label names an element: its widget when it is one, else the widget it is
  // in and its tag and class ("pcard › div.pcard-body").
  const label = (el) => {
    const own = [...(el.classList || [])].find((x) => x.startsWith('mx-name-'));
    if (own) return own.slice('mx-name-'.length);
    const cls = [...el.classList].filter((c) => !c.startsWith('mx-')).slice(0, 2);
    const tag = el.tagName.toLowerCase() + (cls.length ? '.' + cls.join('.') : '');
    const w = widgetOf(el);
    return w ? w + ' › ' + tag : tag;
  };
  const r1 = (v) => Math.round(v * 10) / 10;
  const tally = (m, k, n) => m.set(k, (m.get(k) || 0) + n);
  const topOf = (m, f) => [...m.entries()].sort((a, b) => b[1] - a[1]).slice(0, top).map(f);

  // The theme's scales: custom properties named --font-size-* and --spacing-*,
  // resolved to px by the browser (rem, em and calc() included).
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
  const probe = document.createElement('div');
  probe.style.cssText = 'position:absolute;visibility:hidden;';
  document.body.appendChild(probe);
  const resolve = (prop, n) => {
    probe.style[prop] = '';
    probe.style[prop] = 'var(' + n + ')';
    const v = parseFloat(getComputedStyle(probe)[prop]);
    return Number.isFinite(v) ? v : null;
  };
  const scale = (prefix, prop) => {
    const vs = new Set();
    for (const n of names) {
      if (!n.startsWith(prefix)) continue;
      const v = resolve(prop, n);
      if (v !== null && v >= 0) vs.add(r1(v));
    }
    return [...vs].sort((a, b) => a - b);
  };
  const fontScale = scale('--font-size', 'fontSize');
  const spaceScale = scale('--spacing', 'paddingLeft');
  probe.remove();
  const onScale = (sc, v) => sc.some((x) => Math.abs(x - v) <= 0.5);

  // Colour tokens, as palette.js reads them.
  const root = getComputedStyle(document.documentElement);
  const cp = document.createElement('div');
  cp.style.display = 'none';
  document.body.appendChild(cp);
  const norm = (v) => { cp.style.color = ''; cp.style.color = v; return cp.style.color ? getComputedStyle(cp).color : null; };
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
  const tokens = new Set();
  for (const n of names) {
    const raw = root.getPropertyValue(n).trim();
    if (!raw || !CSS.supports('color', raw)) continue;
    const pc = parse(norm(raw));
    if (pc) tokens.add(hex(pc));
  }
  cp.remove();

  const els = [...document.body.querySelectorAll('*')].filter((el) => !skip(el) && vis(el));
  const out = { width: innerWidth, height: innerHeight, fontScale, spaceScale, tokens: tokens.size };

  // Palette by area: a grid of 8 px cells over the page, each taking the
  // colour last painted on it — backgrounds in document order, then text —
  // so a card's background hides the page's under it.
  const cell = 8;
  const grid = new Map();
  const paint = (r, colour) => {
    const x0 = Math.max(0, Math.floor((r.left + scrollX) / cell)), x1 = Math.ceil((r.right + scrollX) / cell);
    const y0 = Math.max(0, Math.floor((r.top + scrollY) / cell)), y1 = Math.ceil((r.bottom + scrollY) / cell);
    if ((x1 - x0) * (y1 - y0) > 200000) return;
    for (let y = y0; y < y1; y++) for (let x = x0; x < x1; x++) grid.set(y * 100000 + x, colour);
  };
  const styles = new Map(els.map((el) => [el, getComputedStyle(el)]));
  for (const el of els) {
    const c = parse(styles.get(el).backgroundColor);
    if (!c || c.a < 0.5) continue; // a faint tint is mostly what is under it
    const r = el.getBoundingClientRect();
    if (r.width > 0 && r.height > 0) paint(r, hex(c));
  }
  // Text: each element's own text runs, and what the rest of the walk needs.
  const runs = [];
  const glyphs = []; // icon-font glyphs: content to align and count, not text
  for (const el of els) {
    const s = styles.get(el);
    const nodes = [...el.childNodes].filter((n) => n.nodeType === 3 && n.nodeValue.trim());
    if (!nodes.length) continue;
    const text = nodes.map((n) => n.nodeValue).join(' ').trim().replace(/\s+/g, ' ');
    const rects = [];
    for (const n of nodes) {
      const rg = document.createRange();
      rg.selectNodeContents(n);
      rects.push(...[...rg.getClientRects()].filter((q) => q.width > 0 && q.height > 0));
    }
    if (!rects.length) continue;
    const icon = iconFont.test((s.fontFamily || '').split(',')[0].trim());
    const c = parse(s.color);
    if (c && c.a > 0) for (const q of rects) paint(q, hex(c));
    if (icon) { glyphs.push({ el, rects }); continue; }
    const lines = new Set(rects.map((q) => Math.round(q.top))).size;
    runs.push({ el, s, text, chars: text.length, lines, rects });
  }
  const area = new Map();
  for (const c of grid.values()) tally(area, c, 1);
  let painted = 0, on = 0;
  for (const [c, n] of area) { painted += n; if (tokens.has(c)) on += n; }
  out.palette = { cells: painted, onCells: on, cell,
    off: topOf(new Map([...area].filter(([c]) => !tokens.has(c))), ([colour, n]) => ({ colour, px2: n * cell * cell })) };

  // Type: sizes by characters, against the scale; families and weights.
  const sizes = new Map(), families = new Map(), weights = new Map();
  let chars = 0;
  for (const t of runs) {
    chars += t.chars;
    tally(sizes, r1(parseFloat(t.s.fontSize)), t.chars);
    tally(families, (t.s.fontFamily || '').split(',')[0].trim().replace(/^["']|["']$/g, ''), t.chars);
    tally(weights, String(t.s.fontWeight), t.chars);
  }
  out.type = { chars, sizes: topOf(sizes, ([px, n]) => ({ px, chars: n, on: onScale(fontScale, px) })), distinct: sizes.size,
    onChars: [...sizes].filter(([px]) => onScale(fontScale, px)).reduce((a, [, n]) => a + n, 0) };
  out.faces = { families: topOf(families, ([name, n]) => ({ name, chars: n })), weights: topOf(weights, ([w, n]) => ({ name: w, chars: n })) };

  // Line length and line height, over paragraphs: text that wraps and holds
  // at least 90 characters, enough for two lines of 45. A card title wrapped
  // to two lines of 10 could never meet the measure, and is not body text.
  let paraChars = 0, inBand = 0, tallChars = 0;
  const shortLong = [], cramped = [];
  for (const t of runs) {
    if (t.lines < 2 || t.chars < 90) continue;
    paraChars += t.chars;
    const cpl = t.chars / t.lines;
    if (cpl >= 45 && cpl <= 75) inBand += t.chars;
    else shortLong.push({ widget: label(t.el), text: t.text.slice(0, 40), cpl: Math.round(cpl), chars: t.chars });
    const fs = parseFloat(t.s.fontSize);
    // "normal" is the font's own, about 1.2: the rect height of one line says.
    const lh = t.s.lineHeight === 'normal' ? t.rects[0].height : parseFloat(t.s.lineHeight);
    if (lh >= 1.4 * fs - 0.05) tallChars += t.chars;
    else cramped.push({ widget: label(t.el), text: t.text.slice(0, 40), ratio: r1(lh / fs), chars: t.chars });
  }
  const worst = (xs) => xs.sort((a, b) => b.chars - a.chars).slice(0, top);
  out.lineLength = { chars: paraChars, inBand, worst: worst(shortLong) };
  out.lineHeight = { chars: paraChars, ok: tallChars, worst: worst(cramped) };

  // Spacing: every non-zero margin, padding and gap, against the scale.
  // Equal horizontal margins are centring (margin: auto) and not spacing.
  const space = new Map();
  let values = 0, onValues = 0;
  for (const el of els) {
    const s = styles.get(el);
    if (s.display === 'inline' || s.display === 'contents') continue;
    const ml = parseFloat(s.marginLeft), mr = parseFloat(s.marginRight);
    const centred = ml > 0 && Math.abs(ml - mr) < 0.5;
    const props = ['marginTop', 'marginBottom', 'paddingTop', 'paddingRight', 'paddingBottom', 'paddingLeft'];
    if (!centred) props.push('marginLeft', 'marginRight');
    if (/flex|grid/.test(s.display)) props.push('rowGap', 'columnGap');
    for (const p of props) {
      const v = Math.abs(parseFloat(s[p]));
      if (!Number.isFinite(v) || v < 0.5) continue;
      values++;
      if (onScale(spaceScale, v)) onValues++;
      else tally(space, r1(v), 1);
    }
  }
  out.spacing = { values, onValues, off: topOf(space, ([px, n]) => ({ px, count: n })) };

  // Alignment: per container of two or more block children, the distinct
  // lines their CONTENT aligns on — where the text, image or control inside
  // each child starts, centres or ends, whichever gives fewest lines (left
  // first on a tie), within
  // 1 px merged — against the columns the children form; a line 1-3 px from
  // another is a near miss, counted again. Boxes would always align: a block
  // is as wide as its parent, and the title at 0 px over grid text at 10 px
  // is in the content.
  const leaves = [];
  for (const t of [...runs, ...glyphs]) for (const q of t.rects) leaves.push({ el: t.el, r: q });
  // A box that draws is content too: a button that is a div with a
  // background, a code block, a card — not a region of the page (over half
  // the window: the content region, a page background), which holds content
  // and is not itself an object on the page.
  const region = (r) => r.width * r.height > innerWidth * innerHeight / 2;
  const drawsBox = (s) => { const bg = parse(s.backgroundColor); return (bg && bg.a >= 0.5) ||
    ['Top', 'Right', 'Bottom', 'Left'].every((k) => parseFloat(s['border' + k + 'Width']) > 0 && s['border' + k + 'Style'] !== 'none'); };
  for (const el of els) {
    const r = el.getBoundingClientRect();
    if (/^(IMG|SVG|CANVAS|VIDEO|INPUT|SELECT|TEXTAREA|BUTTON)$/i.test(el.tagName) || (drawsBox(styles.get(el)) && !region(r))) leaves.push({ el, r });
  }
  const content = new Map(); // element -> {l, r} of the leaves inside it
  for (const { el, r } of leaves) {
    if (r.width <= 0 || r.height <= 0) continue;
    for (let a = el; a && a !== document.body; a = a.parentElement) {
      const c = content.get(a);
      if (!c) content.set(a, { l: r.left, r: r.right, t: r.top, b: r.bottom });
      else { c.l = Math.min(c.l, r.left); c.r = Math.max(c.r, r.right); c.t = Math.min(c.t, r.top); c.b = Math.max(c.b, r.bottom); }
    }
  }
  let cols = 0, lines = 0, near = 0, containers = 0;
  const ragged = [];
  for (const el of els) {
    const es = styles.get(el), eb = el.getBoundingClientRect();
    const inner = { l: eb.left + parseFloat(es.borderLeftWidth) + parseFloat(es.paddingLeft), r: eb.right - parseFloat(es.borderRightWidth) - parseFloat(es.paddingRight) };
    const kids = [...el.children].filter((k) => styles.has(k) && content.has(k)).map((k) => ({ k, s: styles.get(k) }))
      .filter(({ s }) => !/^(inline|contents|none)$/.test(s.display) && !/absolute|fixed/.test(s.position))
      // Clamped to the child's own box: text scrolled out of a code block
      // does not move where the child's content ends.
      .map(({ k }) => { const c = content.get(k), b = k.getBoundingClientRect();
        return { left: Math.max(c.l, b.left), right: Math.min(c.r, b.right), top: c.t, bottom: c.b }; })
      .filter((r) => r.right > r.left)
      // A child whose content spans the container — an image across a card,
      // a header row with a label left and a badge right — meets both edges
      // of its content box: it aligns with any line, so it sets none.
      .filter((r) => !(r.left <= inner.l + 1 && r.right >= inner.r - 1));
    if (kids.length < 2) continue;
    // Columns: the most children side by side in one row.
    let columns = 1;
    for (const a of kids) columns = Math.max(columns, kids.filter((b) => Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 1).length);
    const count = (xs) => {
      xs = xs.map((x) => Math.round(x * 2) / 2).sort((a, b) => a - b);
      const ls = [];
      for (const x of xs) if (!ls.length || x - ls[ls.length - 1] > 1) ls.push(x);
      let n = 0;
      for (let i = 1; i < ls.length; i++) if (ls[i] - ls[i - 1] <= 3) n++;
      return { lines: ls.length, near: n, at: ls };
    };
    const best = [count(kids.map((r) => r.left)), count(kids.map((r) => (r.left + r.right) / 2)), count(kids.map((r) => r.right))]
      .map((b, i) => ({ ...b, edge: ['left', 'centre', 'right'][i] }))
      // Fewest lines; on a tie left, then centre, then right (a stable sort),
      // so ragged text is read along its left edge, where the eye returns.
      .sort((a, b) => a.lines - b.lines)[0];
    containers++;
    cols += columns;
    lines += Math.max(best.lines, columns);
    near += best.near;
    if (best.lines > columns || best.near) {
      ragged.push({ widget: label(el), lines: best.lines, columns, near: best.near, edge: best.edge,
        at: best.at.slice(0, 6).map((x) => Math.round(x - inner.l)) });
    }
  }
  out.alignment = { containers, columns: cols, lines, near, worst: ragged.sort((a, b) => (b.lines - b.columns + b.near) - (a.lines - a.columns + a.near)).slice(0, top) };

  // Density: what the first screen holds — text, images, controls, and boxes
  // that draw (a card, a filled header) short of the page's own regions — as
  // a share of it, overlaps counted once.
  const seen = new Set();
  const mark = (r) => {
    const x0 = Math.max(0, Math.floor(r.left / cell)), x1 = Math.min(Math.ceil(innerWidth / cell), Math.ceil(r.right / cell));
    const y0 = Math.max(0, Math.floor(r.top / cell)), y1 = Math.min(Math.ceil(innerHeight / cell), Math.ceil(r.bottom / cell));
    for (let y = y0; y < y1; y++) for (let x = x0; x < x1; x++) seen.add(y * 10000 + x);
  };
  for (const { r } of leaves) mark(r);
  out.density = { cells: seen.size, total: Math.ceil(innerWidth / cell) * Math.ceil(innerHeight / cell) };
  return out;
})
