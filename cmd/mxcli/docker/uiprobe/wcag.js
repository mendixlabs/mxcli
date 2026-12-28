// SPDX-License-Identifier: Apache-2.0
//
// The WCAG walk of `mxcli report ui` (docs/11-proposals/PROPOSAL_report_ui.md,
// "WCAG beyond contrast", ako/mxcli#2808). ONE function expression, like the
// other walks: Playwright serialises it into the page.
//
// It reads the loaded page in light mode and decides, without interacting:
//   - name     (1.1.1, 4.1.2, 3.3.2): a button, link, form control or image
//              with an empty accessible name. The name is the common subset of
//              the accessible-name algorithm: aria-labelledby, aria-label, a
//              label (for= or wrapping), alt, text content (aria-hidden parts
//              left out, an image's alt and a child's aria-label counted),
//              title, placeholder. An <img alt=""> without a role is decorative
//              and skipped; the Image widget's <img alt="" role="img"> is not —
//              the explicit role cancels alt="" (measured on Mendix 11.16).
//   - lang     (3.1.1): <html lang> missing or empty.
//   - link     (1.4.1): a link in running text told apart by colour only — no
//              underline, no bottom border, the weight of the text around it,
//              and under 3:1 against that text's colour.
//   - h1, heading-skip (1.3.1, best practice): no level-1 heading, more than
//              one, or a level skipped on the way down. Headings are not
//              required by WCAG; these are warnings.
//   - boundary (1.4.11, a warning): a text field, select or text area whose
//              border and fill both stay under 3:1 against what is behind it,
//              so nothing shows where to type. The best side counts (a field
//              marked by a bottom line passes). Behind is the ancestors'
//              background colours composited; over an ancestor's background
//              image it is not decided. Disabled and read-only fields are exempt, and a
//              checkbox or radio is drawn by the browser, not measured.
// Hidden elements, aria-hidden subtrees and the demo-user switcher are not
// read. Findings repeat per widget in a list; each is counted once with Count.
(function wcagWalk(opts) {
  opts = opts || {};
  const txt = (s) => String(s || '').replace(/\s+/g, ' ').trim();
  const hidden = (el) => {
    const cs = getComputedStyle(el);
    return cs.display === 'none' || cs.visibility === 'hidden';
  };
  const visible = (el) => {
    if (el.closest('[aria-hidden="true"], .mx-demouserswitcher')) return false;
    const r = el.getBoundingClientRect();
    return (r.width > 0 || r.height > 0) && !hidden(el);
  };
  // label is the element's widget: its own or nearest mx-name-*, else the
  // element itself as tag.class.
  const label = (el) => {
    const w = el.closest('[class*="mx-name-"]');
    const c = w && [...w.classList].find((c) => c.startsWith('mx-name-'));
    if (c) return c.slice(8);
    const cls = [...el.classList].filter((c) => !c.startsWith('mx-')).slice(0, 1);
    return el.tagName.toLowerCase() + (cls.length ? '.' + cls[0] : '');
  };

  // textOf is the subtree's text as a name: aria-hidden and hidden parts out,
  // an image's alt and a child's aria-label in.
  function textOf(el) {
    let out = '';
    for (const n of el.childNodes) {
      if (n.nodeType === 3) { out += n.textContent; continue; }
      if (n.nodeType !== 1 || n.getAttribute('aria-hidden') === 'true' || hidden(n)) continue;
      if (n.tagName === 'IMG') out += ' ' + (n.getAttribute('alt') || '') + ' ';
      else if (n.getAttribute('aria-label')) out += ' ' + n.getAttribute('aria-label') + ' ';
      else out += ' ' + textOf(n) + ' ';
    }
    return txt(out);
  }
  const FIELDS = { INPUT: true, SELECT: true, TEXTAREA: true };
  function nameOf(el) {
    const by = el.getAttribute('aria-labelledby');
    if (by) {
      const t = txt(by.split(/\s+/).map((id) => { const r = document.getElementById(id); return r ? textOf(r) : ''; }).join(' '));
      if (t) return t;
    }
    const al = txt(el.getAttribute('aria-label'));
    if (al) return al;
    if (FIELDS[el.tagName]) {
      if (el.id) {
        const l = document.querySelector('label[for="' + CSS.escape(el.id) + '"]');
        if (l && textOf(l)) return textOf(l);
      }
      const wrap = el.closest('label');
      if (wrap && textOf(wrap)) return textOf(wrap);
      if (el.tagName === 'INPUT' && /^(submit|button|reset)$/.test(el.type) && txt(el.value)) return txt(el.value);
    } else if (el.tagName === 'IMG') {
      if (txt(el.getAttribute('alt'))) return txt(el.getAttribute('alt'));
    } else {
      const t = textOf(el);
      if (t) return t;
    }
    return txt(el.getAttribute('title')) || txt(el.getAttribute('placeholder'));
  }
  // roleOf is what a screen reader calls the element.
  function roleOf(el) {
    const r = el.getAttribute('role');
    if (r) return r;
    switch (el.tagName) {
      case 'A': return 'link';
      case 'BUTTON': return 'button';
      case 'IMG': return 'img';
      case 'SELECT': return 'combobox';
      case 'TEXTAREA': return 'textbox';
      case 'INPUT':
        return { checkbox: 'checkbox', radio: 'radio', button: 'button', submit: 'button', reset: 'button', range: 'slider' }[el.type] || 'textbox';
    }
    return el.tagName.toLowerCase();
  }
  const criterionOf = (role) => role === 'img' ? '1.1.1'
    : /^(textbox|combobox|checkbox|radio|slider|switch|searchbox|spinbutton)$/.test(role) ? '4.1.2, 3.3.2' : '4.1.2';

  // rgba reads a computed colour with its alpha. Chromium serialises one as
  // rgb()/rgba(), except a color-mix() result, which it keeps in the mixing
  // space: color(srgb r g b / a), channels 0..1 (ako/mxcli#2899: a mixed
  // border read as none, and every such field as 1.00:1). Any other space
  // (oklch, lab, display-p3) is null: not decided, never guessed.
  function rgba(s) {
    s = String(s || '').trim();
    let m = /^rgba?\(([^)]+)\)$/.exec(s), k = 1;
    if (!m) { m = /^color\(srgb\s+([^)]+)\)$/.exec(s); k = 255; }
    if (!m) return null;
    const p = m[1].split(/[\s,\/]+/).filter(Boolean).map(Number);
    if (p.length < 3 || p.some((x) => Number.isNaN(x))) return null;
    return { r: p[0] * k, g: p[1] * k, b: p[2] * k, a: p.length > 3 ? p[3] : 1 };
  }
  // Colour maths for 1.4.1: the link's and the surrounding text's computed
  // colours, opaque enough to compare (a translucent text colour is compared
  // as painted on white, which is close enough for a 3:1 test).
  function parse(s) {
    const c = rgba(s);
    if (!c) return null;
    return { r: c.r * c.a + 255 * (1 - c.a), g: c.g * c.a + 255 * (1 - c.a), b: c.b * c.a + 255 * (1 - c.a) };
  }
  function lum(c) {
    const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
    return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b);
  }
  const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
  if (opts.mathOnly) return { ratio, parse };
  // over composites a colour on an opaque one.
  const over = (c, under) => ({ r: c.r * c.a + under.r * (1 - c.a), g: c.g * c.a + under.g * (1 - c.a), b: c.b * c.a + under.b * (1 - c.a) });
  // behind is the opaque colour behind el: its ancestors' backgrounds
  // composited onto white, or null over a background image or a colour
  // rgba cannot read.
  function behind(el) {
    const layers = [];
    for (let n = el.parentElement; n; n = n.parentElement) {
      const cs = getComputedStyle(n);
      if (cs.backgroundImage && cs.backgroundImage !== 'none') return null;
      const c = rgba(cs.backgroundColor);
      if (!c) return null;
      if (c.a > 0) layers.push(c);
      if (c && c.a >= 1) break;
    }
    let base = { r: 255, g: 255, b: 255 };
    for (let i = layers.length - 1; i >= 0; i--) base = over(layers[i], base);
    return base;
  }

  const out = { lang: document.documentElement.getAttribute('lang') || '', findings: [], checked: { controls: 0, links: 0, headings: 0, fields: 0 }, headings: [] };
  const seen = {};
  const add = (f) => {
    const k = f.check + '|' + f.widget + '|' + (f.detail || '');
    if (seen[k]) { seen[k].count++; return; }
    f.count = 1;
    seen[k] = f;
    out.findings.push(f);
  };

  if (!txt(out.lang)) add({ check: 'lang', criterion: '3.1.1', widget: 'html', tag: 'html', detail: 'the page has no language (<html lang>)' });

  const CONTROLS = 'button, [role=button], a[href], [role=link], input:not([type=hidden]), select, textarea, img, [role=img], ' +
    '[role=checkbox], [role=radio], [role=combobox], [role=switch], [role=tab], [role=menuitem], [role=slider], [role=textbox]';
  for (const el of document.querySelectorAll(CONTROLS)) {
    if (!visible(el)) continue;
    const role = el.getAttribute('role');
    if (role === 'none' || role === 'presentation') continue;
    if (el.tagName === 'IMG' && el.getAttribute('alt') === '' && !role) continue; // decorative
    out.checked.controls++;
    if (nameOf(el)) continue;
    const r = roleOf(el);
    add({ check: 'name', criterion: criterionOf(r), widget: label(el), tag: el.tagName.toLowerCase(), detail: (r === 'img' ? 'an image' : (/^[aeiou]/.test(r) ? 'an ' : 'a ') + r) + ' with no accessible name' });
  }

  let prev = 0, h1 = 0;
  for (const h of document.querySelectorAll('h1, h2, h3, h4, h5, h6, [role=heading]')) {
    if (!visible(h)) continue;
    const level = h.getAttribute('aria-level') ? Number(h.getAttribute('aria-level')) : Number(h.tagName[1]) || 2;
    out.checked.headings++;
    out.headings.push(level);
    if (level === 1) h1++;
    if (prev && level > prev + 1) {
      add({ check: 'heading-skip', criterion: '1.3.1', widget: label(h), tag: h.tagName.toLowerCase(), text: textOf(h).slice(0, 60),
        detail: 'h' + prev + ' is followed by h' + level });
    }
    prev = level;
  }
  if (h1 === 0) add({ check: 'h1', criterion: '1.3.1', widget: 'page', tag: 'html', detail: out.headings.length ? 'no level-1 heading' : 'no heading at all' });
  if (h1 > 1) add({ check: 'h1', criterion: '1.3.1', widget: 'page', tag: 'html', detail: h1 + ' level-1 headings' });

  for (const a of document.querySelectorAll('a[href]')) {
    if (!visible(a)) continue;
    const p = a.parentElement;
    if (!p) continue;
    let around = '';
    for (const n of p.childNodes) if (n !== a && n.nodeType === 3) around += n.textContent;
    if (txt(around).length < 10) continue; // not running text: a link on its own is told apart by place
    out.checked.links++;
    const cs = getComputedStyle(a), ps = getComputedStyle(p);
    if (/underline/.test(cs.textDecorationLine) || (cs.borderBottomStyle !== 'none' && parseFloat(cs.borderBottomWidth) > 0)) continue;
    if (Math.abs(Number(cs.fontWeight) - Number(ps.fontWeight)) >= 300 || cs.fontStyle !== ps.fontStyle) continue;
    const fg = parse(cs.color), bg = parse(ps.color);
    if (!fg || !bg) continue;
    const rt = ratio(fg, bg);
    if (rt >= 3) continue;
    add({ check: 'link', criterion: '1.4.1', widget: label(a), tag: 'a', text: textOf(a).slice(0, 60),
      detail: 'told apart from the text around it by colour only, at ' + rt.toFixed(2) + ':1 (needs 3:1, or an underline)' });
  }

  const FIELD_SEL = 'input:not([type]), input[type=text], input[type=search], input[type=email], input[type=tel], input[type=url], ' +
    'input[type=password], input[type=number], input[type=date], input[type=datetime-local], input[type=time], input[type=month], ' +
    'input[type=week], select, textarea';
  // measure reads the boundary el draws: the best of its fill and its
  // borders against what is behind it, and whether it draws one at all.
  // Its own background image is ignored: on a field it is a select's arrow
  // or a search icon, drawn over the fill.
  function measure(el) {
    const cs = getComputedStyle(el);
    const back = behind(el);
    if (!back) return null;
    const own = rgba(cs.backgroundColor);
    if (!own) return null;
    const fill = own ? over(own, back) : back;
    let best = ratio(fill, back), drawn = !!(own && own.a > 0);
    for (const side of ['Top', 'Right', 'Bottom', 'Left']) {
      if (cs['border' + side + 'Style'] === 'none' || cs['border' + side + 'Style'] === 'hidden' || !(parseFloat(cs['border' + side + 'Width']) > 0)) continue;
      const c = rgba(cs['border' + side + 'Color']);
      if (!c) return null; // a colour it cannot read: not decided
      if (c.a === 0) continue;
      drawn = true;
      best = Math.max(best, ratio(over(c, fill), back));
    }
    return { best, drawn };
  }
  for (const el of document.querySelectorAll(FIELD_SEL)) {
    if (!visible(el) || el.disabled || el.readOnly || el.getAttribute('aria-disabled') === 'true') continue;
    let m = measure(el), by = '';
    if (!m) continue;
    // A bare field in a box that draws the boundary (an icon beside it, a
    // themed search bar): the box's boundary is the field's. The box hugs
    // the field: at most 3 levels up, 48 px taller and 96 px wider. A field
    // collapsed to no width (an empty Combo box: Atlas sets max-width: 0 on
    // its placeholder-shown input, ako/mxcli#3300) is hugged by its box on
    // height alone: no box is within 96 px of nothing.
    if (!m.drawn) {
      const r = el.getBoundingClientRect();
      for (let a = el.parentElement, i = 0; a && i < 3; a = a.parentElement, i++) {
        const ar = a.getBoundingClientRect();
        if (ar.height > r.height + 48 || (r.width >= 1 && ar.width > r.width + 96)) break;
        const am = measure(a);
        if (!am) { m = null; break; } // the box is over an image: not decided
        if (am.drawn) { m = am; by = 'its box\'s'; break; }
      }
    }
    if (!m) continue;
    out.checked.fields++;
    if (m.best >= 3) continue;
    add({ check: 'boundary', criterion: '1.4.11', widget: label(el), tag: el.tagName.toLowerCase(),
      detail: (by || 'its') + ' border and fill reach ' + m.best.toFixed(2) + ':1 against what is behind it at best (a field\'s boundary needs 3:1)' });
  }
  return out;
})
