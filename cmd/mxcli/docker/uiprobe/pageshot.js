// SPDX-License-Identifier: Apache-2.0
//
// The page screenshot of `mxcli report ui --snapshot/--baseline`
// (docs/11-proposals/PROPOSAL_report_ui.md, "Screenshot regression",
// ako/mxcli#2808). It runs in node, as the very last thing done on the page:
// pageShot(page, opts) returns the PNG, base64, and its size.
//
// The walks before it leave the page in dark mode, at another width, scrolled
// somewhere: it is put back in light mode at the window's width with every
// scrolling box at its start. A Mendix page scrolls inside a region, not the
// document, so the window is made as tall as the tallest region's content (at
// most 6000 px) for the shot, and then put back. Elements matching opts.mask
// (a date, an id) are painted over, so what changes every run is not a change.
//
// With opts.first it also returns the first screen, at the window's size,
// unmasked, before the window is stretched (a box sized to the window's height
// grows with it, so the stretched shot's top is not the first screen): the
// advisory measures read it. opts.tall false takes only that.
(async function pageShot(p, opts) {
  opts = opts || {};
  const vp = p.viewportSize() || { width: 1280, height: 720 };
  const width = opts.width || vp.width, height = opts.height || vp.height;
  const settle = () => p.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  if (opts.dark) {
    await p.evaluate(() => document.documentElement.classList.remove('theme-dark'));
    await p.emulateMedia({ colorScheme: 'light' });
  }
  if (vp.width !== width || vp.height !== height) {
    await p.setViewportSize({ width, height });
    await p.waitForTimeout(300);
  }
  // Every scrolling box to its start; then how much taller than the window
  // the tallest one's content is.
  const extra = await p.evaluate(() => {
    let more = 0;
    for (const el of [document.scrollingElement, ...document.querySelectorAll('*')]) {
      if (!el) continue;
      if (el.scrollTop || el.scrollLeft) { el.scrollTop = 0; el.scrollLeft = 0; }
      const cs = el === document.scrollingElement ? null : getComputedStyle(el);
      if (cs && !/(auto|scroll)/.test(cs.overflowY)) continue;
      more = Math.max(more, el.scrollHeight - el.clientHeight);
    }
    return more;
  });
  const res = { width };
  if (opts.first) {
    await settle();
    res.first = (await p.screenshot({ animations: 'disabled', caret: 'hide' })).toString('base64');
  }
  if (opts.tall === false) return res;
  const tall = Math.min(6000, height + Math.max(0, extra));
  if (tall !== height) {
    await p.setViewportSize({ width, height: tall });
    await p.waitForTimeout(300);
  }
  await settle();
  const mask = (opts.mask || []).map((s) => p.locator(s));
  const png = await p.screenshot({ animations: 'disabled', caret: 'hide', mask, maskColor: '#888888' });
  if (tall !== height) await p.setViewportSize({ width, height });
  return Object.assign(res, { png: png.toString('base64'), height: tall, cut: height + Math.max(0, extra) > 6000 });
})
