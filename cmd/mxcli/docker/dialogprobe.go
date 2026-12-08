// SPDX-License-Identifier: Apache-2.0

package docker

// The dialog probe opens the pop-ups a page can open without running logic
// (ako/mxcli#2918): a button or link whose action only shows a page, or
// creates an object and shows a page, where that page has a pop-up layout.
// Such a page has no URL, so the URL probe never loaded it; the report plans
// which widget opens which page from the model, and the probe clicks it.
//
// Each dialog is opened from a fresh load of its page, in light mode at the
// window's own size, and measured alone: every child of <body> that is not
// the dialog or its underlay is hidden (visibility), and the walks skip what
// is hidden. Measured on 11.16: the client puts the dialog in a
// div.modal-dialog.mx-window.mx-window-active directly under <body>, with an
// .mx-underlay over #root. It is closed afterwards by Escape, then by its
// close button: an object a create-object button made is rolled back, never
// saved.

// settleOpenPageJS waits for the page that is open to settle, from now: the
// same rule as the URL probe's (no same-origin request for 500 ms, nothing
// busy, the text unchanged over three polls). Requests that were already
// open are not seen, but the step that opened them ends when they answer.
const settleOpenPageJS = `
async function settleOpenPage(p, waitMs) {
  let origin = '';
  try { origin = new URL(p.url()).origin; } catch (e) {}
  const sameOrigin = u => { try { return new URL(u).origin === origin; } catch (e) { return false; } };
  const pathOf = u => { try { return new URL(u).pathname; } catch (e) { return u; } };
  const inflight = new Map();
  let lastNet = Date.now();
  const onReq = r => { if (sameOrigin(r.url())) { inflight.set(r, r.method() + ' ' + pathOf(r.url())); lastNet = Date.now(); } };
  const onDone = r => { if (inflight.delete(r)) lastNet = Date.now(); };
  p.on('request', onReq); p.on('requestfinished', onDone); p.on('requestfailed', onDone);
  const started = Date.now();
  const deadline = started + (waitMs || 15000);
  let last = -1, stable = 0, settled = false;
  try {
    while (Date.now() < deadline) {
      const st = await p.evaluate(() => ({
        len: (document.body && document.body.innerText || '').length,
        busy: document.querySelectorAll('.mx-progress, .mx-underlay-loading, [aria-busy="true"]').length,
      })).catch(() => ({ len: -2, busy: 0 }));
      const quiet = inflight.size === 0 && Date.now() - lastNet >= 500;
      if (st.len === last && st.busy === 0 && quiet) {
        if (++stable >= 3) { settled = true; break; }
      } else { stable = 0; }
      last = st.len;
      await p.waitForTimeout(250);
    }
  } finally {
    p.off('request', onReq); p.off('requestfinished', onDone); p.off('requestfailed', onDone);
  }
  return { settled, waitedMs: Date.now() - started, pending: [...inflight.values()].slice(0, 3) };
}
`

const dialogProbeJS = `
const dialogSel = '.mx-window.mx-window-active, .modal-dialog';

// dialogTitle is the open dialog's header text, its close button left out.
function dialogTitle(sel) {
  const dlg = [...document.querySelectorAll(sel)].pop();
  const h = dlg && dlg.querySelector('.modal-header, .mx-window-header');
  if (!h) return '';
  const c = h.cloneNode(true);
  c.querySelectorAll('.close, button').forEach(e => e.remove());
  return c.textContent;
}

async function probeDialogs(p, req, target) {
  const out = [];
  const vp = p.viewportSize();
  // The walks that act on a page stay off, as for a journey's page.
  const dreq = Object.assign({}, req, { focus: false, stretchText: false, pageShot: false });
  for (const d of target.dialogs) {
    const line = { widget: d.widget, page: d.page, flow: d.flow || '' };
    try {
      if (vp) await p.setViewportSize(vp);
      await p.emulateMedia({ colorScheme: req.colorScheme || 'light' });
      await p.goto(target.url, { waitUntil: 'domcontentloaded', timeout: 30000 });
      await p.waitForSelector('.mx-page', { timeout: 20000 }).catch(() => {});
      await settleOpenPage(p, req.waitMs);
      const button = p.locator('.mx-name-' + d.widget + ':visible').first();
      if (await button.count() === 0) throw new Error('no visible .mx-name-' + d.widget + ' on the page');
      await p.evaluate(() => { try { performance.setResourceTimingBufferSize(2000); } catch (e) {} performance.mark('mxcli-ui-step'); });
      await button.click({ timeout: 5000 });
      const opened = await p.waitForSelector(dialogSel, { state: 'visible', timeout: 10000 }).then(() => true, () => false);
      if (!opened) {
        line.notOpened = true;
        throw new Error('clicking ' + d.widget + ' opened no dialog');
      }
      const st = await settleOpenPage(p, req.waitMs);
      if (d.flow && d.title && !d.title.includes('{')) {
        // A flow may show another dialog than the page's (a message, or
        // another branch); the DOM does not name the page, its title does.
        const got = await p.evaluate(dialogTitle, dialogSel);
        const norm = s => String(s || '').replace(/\s+/g, ' ').trim();
        if (norm(got) !== norm(d.title)) {
          line.notOpened = true;
          throw new Error('clicking ' + d.widget + ' opened a dialog titled "' + norm(got) + '", not this page ("' + norm(d.title) + '")');
        }
      }
      const sig = { title: '', headings: [], alerts: [], errorAlerts: [], textLen: 0, rows: 0,
        consoleErrors: [], finalUrl: '', status: 0, httpErrors: [], loginForm: false,
        textFound: [], counts: [], screenshot: '',
        unsettled: !st.settled, pendingRequests: st.pending, waitedMs: st.waitedMs, dataWidgets: 0 };
      if (req.load) {
        // The click that opened it, as a journey's step counts.
        sig.load = await p.evaluate(loadWalk, { mark: 'mxcli-ui-step' }).catch(e => ({ error: String(e && e.message || e).split('\n')[0] }));
      }
      // Only the dialog: what is behind it is the page's, measured already.
      // Transitions go off first: a theme that fades visibility (GitPizza's
      // does) would otherwise leave the page showing through the light walk.
      await p.evaluate((sel) => {
        if (!document.getElementById('mxcli-no-transitions')) {
          const s = document.createElement('style');
          s.id = 'mxcli-no-transitions';
          s.textContent = '*,*::before,*::after{transition:none!important;animation:none!important}';
          document.head.appendChild(s);
        }
        const dlg = [...document.querySelectorAll(sel)].pop();
        for (const c of document.body.children) {
          if (c.contains(dlg) || c.classList.contains('mx-underlay')) continue;
          c.style.visibility = 'hidden';
        }
      }, dialogSel);
      await p.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))));
      await measurePage(p, dreq, sig, {});
      line.signals = sig;
    } catch (e) {
      line.error = String(e && e.message || e).split('\n')[0];
    }
    // Close it: nothing the dialog holds is saved.
    await p.keyboard.press('Escape').catch(() => {});
    if (await p.locator(dialogSel).count().catch(() => 0)) {
      await p.locator(dialogSel + ' .close').first().click({ timeout: 2000 }).catch(() => {});
    }
    out.push(line);
  }
  if (vp) await p.setViewportSize(vp).catch(() => {});
  return out;
}
`
