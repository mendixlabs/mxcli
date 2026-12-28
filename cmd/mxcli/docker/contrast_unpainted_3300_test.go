// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"sort"
	"strings"
	"testing"
)

// ako/mxcli#3300: a Combo box was reported as text #ffffff on #ffffff (and
// #161b22 on #161b22 in dark mode), 1.00:1, and its field boundary as 1.00:1,
// where the text reads at about 6.5:1 and the boundary at 4.18:1. The report
// suspected its color(srgb …) colours; they are read correctly. Both 1.00:1s
// are something else, and this fixture uses color-mix() tokens throughout to
// keep that suspicion ruled out:
//
//   - The closed menu is laid out at opacity 0. checkVisibility() does not
//     look at opacity unless asked, so its options were measured as painted
//     — with the menu's opacity 0 over both the text and its ground, which
//     leaves both the page colour: 1.00:1. Text nobody can see is not
//     measured (cbMenu), nor text painted in a transparent colour
//     (txtSizer). The control, faint text on the page, still fails.
//   - The empty combo box collapses its input to 0 px wide (Atlas:
//     `max-width: 0` on a placeholder-shown input) and draws the boundary on
//     the box round it. The box was looked for only up to 96 px wider than
//     the field — so never, for a field 0 px wide — and the borderless field
//     measured on its own: 1.00:1. The box's border is the field's
//     (cbEmpty); a bare borderless field with no box is still a finding
//     (txtBare), the control.
const unpaintedFixture = `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
:root { --bg: color-mix(in srgb, #ffffff 100%, #000000); --text: color-mix(in srgb, #0a1325 90%, #ffffff);
  --line: color-mix(in srgb, #0a1325 55%, #ffffff); --faint: color-mix(in srgb, #0a1325 15%, #ffffff); }
body { margin: 0; background: var(--bg); color: var(--text); font: 14px sans-serif; }
.form-control { display: flex; box-sizing: border-box; height: 34px; padding: 6px 10px; border: 1px solid var(--line); background-color: var(--bg); }
.widget-combobox { position: relative; display: flex; width: 300px; margin: 8px; }
.widget-combobox-input-container { flex-grow: 1; }
.widget-combobox-selected-items { position: relative; display: flex; flex-grow: 1; align-items: center; }
.widget-combobox-input { flex-grow: 1; border: none; padding: 0; background: transparent; color: var(--text); font: inherit; }
.widget-combobox-input:placeholder-shown:not(:focus) { max-width: 0; }
.widget-combobox-placeholder-text { position: absolute; inset-inline-start: 0; inset-inline-end: 0; color: var(--text); pointer-events: none; white-space: nowrap; }
.widget-combobox-menu { position: absolute; top: 40px; left: 0; width: 300px; margin: 0; padding: 0; list-style: none; background: var(--bg); opacity: 0; }
.bare { border: none; background: transparent; margin: 8px; }
.sizer { position: absolute; color: transparent; }
</style></head><body><div class="mx-page"><h1>Floors</h1>
<div class="widget-combobox mx-name-cbEmpty"><div class="form-control widget-combobox-input-container"><div class="widget-combobox-selected-items">
<input class="widget-combobox-input" aria-label="Floor" placeholder="" value=""><div class="widget-combobox-placeholder-text">Floor 3</div>
</div></div><ul class="widget-combobox-menu mx-name-cbMenu"><li>Floor 1</li><li>Floor 2</li></ul></div>
<div class="mx-name-txtBare"><input class="bare" aria-label="Bare"></div>
<div class="mx-name-txtSizer"><span class="sizer">Measuring text</span></div>
<p class="mx-name-txtFaint" style="color: var(--faint)">Faint text on the page</p>
</div></body></html>`

func TestContrastWalk_TextNobodyCanSeeIsNotMeasured(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/unpainted": unpaintedFixture})
	sigs, err := ProbePages(ProbeOptions{Pages: []PageTarget{{URL: srv.URL + "/unpainted"}}, Contrast: true, ColorScheme: "light", WaitMs: 1000})
	if err != nil {
		t.Skipf("the probe could not run here: %v", err)
	}
	c := sigs[0].Contrast
	if c == nil || c.Error != "" {
		t.Fatalf("no contrast result: %+v", c)
	}
	var failed []string
	for _, f := range c.Failed {
		failed = append(failed, f.Widget+":"+f.Text)
	}
	sort.Strings(failed)
	if got, want := strings.Join(failed, " | "), "txtFaint:Faint text on the page"; got != want {
		t.Errorf("failed = %q, want %q", got, want)
	}
	if len(c.Unchecked) != 0 {
		t.Errorf("unchecked = %+v, want none: every colour here is readable", c.Unchecked)
	}
	// The heading and the combo box's own text pass: color-mix() colours
	// are read.
	if c.Passed != 2 {
		t.Errorf("passed = %d, want 2 (the heading and the combo box's text)", c.Passed)
	}
	// The two options in the closed menu and the transparent sizer.
	if c.Skipped["hidden"] != 3 {
		t.Errorf("skipped hidden = %d, want 3: %+v", c.Skipped["hidden"], c.Skipped)
	}
}

func TestWcagWalk_CollapsedFieldIsMeasuredByItsBox(t *testing.T) {
	srv := serveFixtures(t, map[string]string{"/unpainted": unpaintedFixture})
	got := probeWcag(t, srv.URL+"/unpainted")
	var keys []string
	for _, f := range got.Findings {
		if f.Check == "boundary" {
			keys = append(keys, f.Check+":"+f.Widget)
		}
	}
	if got, want := strings.Join(keys, " "), "boundary:txtBare"; got != want {
		t.Errorf("boundary findings = %q, want %q", got, want)
	}
	if got.Checked.Fields != 2 {
		t.Errorf("fields measured = %d, want 2", got.Checked.Fields)
	}
}
