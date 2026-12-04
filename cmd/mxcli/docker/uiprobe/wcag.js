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

  // Colour maths for 1.4.1: the link's and the surrounding text's computed
  // colours, opaque enough to compare (a translucent text colour is compared
  // as painted on white, which is close enough for a 3:1 test).
  function parse(s) {
    const m = /^rgba?\(([^)]+)\)$/.exec(String(s || '').trim());
    if (!m) return null;
    const p = m[1].split(/[\s,\/]+/).filter(Boolean).map(Number);
    const a = p.length > 3 ? p[3] : 1;
    return { r: p[0] * a + 255 * (1 - a), g: p[1] * a + 255 * (1 - a), b: p[2] * a + 255 * (1 - a) };
  }
  function lum(c) {
    const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
    return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b);
  }
  const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
  if (opts.mathOnly) return { ratio, parse };

  const out = { lang: document.documentElement.getAttribute('lang') || '', findings: [], checked: { controls: 0, links: 0, headings: 0 }, headings: [] };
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
  return out;
})
