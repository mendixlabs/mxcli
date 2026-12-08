// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"sort"
	"strings"
	"testing"
)

// dialogFixture is a page with a planted dark-mode failure of its own and a
// button that opens a dialog the way the Mendix client does: a
// div.modal-dialog.mx-window.mx-window-active under body, an .mx-underlay
// behind it, closed by Escape or its close button. The dialog's header keeps
// a white background in dark mode while its title turns light: unreadable.
// Behind it, a faint text fails in light mode; its theme transitions
// visibility, as GitPizza's does, so hiding it takes effect only later.
const dialogFixture = `<!doctype html><html><head><style>
body { margin: 0; background: #f4f6f8; color: #14181f; font: 14px sans-serif; }
.mx-window { position: fixed; top: 40px; left: 40px; width: 400px; background: #ffffff; color: #14181f; z-index: 10; }
.modal-header { padding: 8px; background: #ffffff; }
.modal-header h4 { color: #14181f; margin: 0; }
.mx-underlay { position: fixed; inset: 0; background: rgba(0,0,0,.5); z-index: 5; }
@media (prefers-color-scheme: dark) {
  body { background: #121212; color: #e8e8e8; }
  .mx-window { background: #1e1e1e; color: #e8e8e8; }
  .modal-header h4 { color: #f0f0f0; }
}
</style></head><body><div id="root"><div class="mx-page">
<div class="mx-name-ctnBehind" style="background:#ffffff">Planted behind the dialog: literal white background</div>
<div class="mx-name-ctnFaint" style="color:#cccccc;background:#ffffff;transition:visibility 4s">Planted behind the dialog: faint in light mode, and its theme fades visibility</div>
<button class="mx-name-btnOpen" onclick="openDialog()">Open</button>
<button class="mx-name-btnNothing" onclick="void 0">Nothing</button>
</div></div><script>
function openDialog() {
  const d = document.createElement('div');
  d.className = 'modal-dialog mx-window mx-window-active';
  d.innerHTML = '<div class="modal-header"><button class="close" onclick="closeDialog()">x</button><h4 class="mx-name-dlgTitle">Waarneming</h4></div>' +
    '<div class="modal-body mx-page"><div class="mx-name-dlgBody">Omschrijving</div></div>';
  const u = document.createElement('div');
  u.className = 'mx-underlay';
  setTimeout(() => { document.body.appendChild(d); document.body.appendChild(u); }, 200);
}
function closeDialog() { document.querySelectorAll('.mx-window, .mx-underlay').forEach(e => e.remove()); }
document.addEventListener('keydown', e => { if (e.key === 'Escape') closeDialog(); });
</script></body></html>`

func TestProbeDialogs(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/start": dialogFixture})
	sigs, err := ProbePages(ProbeOptions{
		Pages: []PageTarget{{URL: srv.URL + "/start", Dialogs: []DialogTarget{
			{Widget: "btnOpen", Page: "Obs.Waarneming_NewEdit"},
			{Widget: "btnMissing", Page: "Obs.Other"},
			// ako/mxcli#2946: through a flow, the dialog must carry the
			// page's title; a dialog with another, or none, is not the page.
			{Widget: "btnOpen", Page: "Obs.Waarneming_Flow", Flow: "Obs.ACT_Open", Title: " Waarneming "},
			{Widget: "btnOpen", Page: "Obs.Message", Flow: "Obs.ACT_Message", Title: "Something else"},
			{Widget: "btnNothing", Page: "Obs.Nothing", Flow: "Obs.ACT_Nothing", Title: "Nothing"},
		}}},
		Contrast: true, Dark: true, WaitMs: 3000, Focus: true, StretchText: true, Layout: []int{1280},
	})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	s := sigs[0]
	// The page itself is measured as before: its own planted failure.
	if s.ContrastDark == nil || !hasWidget(s.ContrastDark, "ctnBehind") {
		t.Fatalf("the page's own dark failure: %+v", s.ContrastDark)
	}
	if len(s.Dialogs) != 5 {
		t.Fatalf("%d dialogs, want 5: %+v", len(s.Dialogs), s.Dialogs)
	}
	d := s.Dialogs[0]
	if d.Page != "Obs.Waarneming_NewEdit" || d.Widget != "btnOpen" || d.Error != "" || d.Signals == nil {
		t.Fatalf("dialog = %+v", d)
	}
	ds := d.Signals
	if ds.Contrast == nil || ds.ContrastDark == nil || ds.Contrast.Error != "" || ds.ContrastDark.Error != "" {
		t.Fatalf("both modes measured: %+v %+v", ds.Contrast, ds.ContrastDark)
	}
	// The header title fails in dark mode, and nothing behind the dialog is
	// counted as the dialog's.
	var failed []string
	for _, f := range ds.ContrastDark.Failed {
		failed = append(failed, f.Widget)
	}
	sort.Strings(failed)
	if got := strings.Join(failed, " "); got != "dlgTitle" {
		t.Errorf("dialog dark failures = %q, want dlgTitle only", got)
	}
	if ds.Contrast.FailedCount != 0 {
		t.Errorf("light mode passes: %+v", ds.Contrast.Failed)
	}
	// The walks that act on a page are off for a dialog.
	if strings.Contains(string(ds.Wcag), `"focusWalked":true`) || ds.LayoutStretched != nil {
		t.Errorf("focus walk or stretched text ran on the dialog")
	}
	// A widget that is not on the page is an error for that dialog alone.
	if m := s.Dialogs[1]; m.Error == "" || m.Signals != nil || !strings.Contains(m.Error, "btnMissing") || m.NotOpened {
		t.Errorf("missing widget = %+v", m)
	}
	if f := s.Dialogs[2]; f.Error != "" || f.Signals == nil || f.Flow != "Obs.ACT_Open" || f.NotOpened {
		t.Errorf("flow opening the page's dialog = %+v", f)
	}
	if f := s.Dialogs[3]; !f.NotOpened || f.Signals != nil || !strings.Contains(f.Error, `titled "Waarneming"`) {
		t.Errorf("flow opening another dialog = %+v", f)
	}
	if f := s.Dialogs[4]; !f.NotOpened || f.Signals != nil || !strings.Contains(f.Error, "opened no dialog") {
		t.Errorf("flow opening nothing = %+v", f)
	}
}

func hasWidget(c *ContrastResult, w string) bool {
	for _, f := range c.Failed {
		if f.Widget == w {
			return true
		}
	}
	return false
}
