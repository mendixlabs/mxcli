// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

// ako/mxcli#2903: each page's load, banded as Core Web Vitals; a journey
// step shows what a step has, and a page with no reading is not listed.
func TestRenderUI_PageLoad(t *testing.T) {
	d := UIData{BaseURL: "http://localhost:8080", Modes: []string{"light"}, Pages: []UIPage{
		{Name: "Shop.Home", Home: true, URL: "/", Status: UIPageChecked, Load: &UILoad{Since: "load", Cold: true,
			TTFBMs: 40, FCPMs: 850, LCPMs: 1200, LCPWidget: "h1", ReadyMs: 2300, CLS: 0.03,
			ShiftWidgets: []UIShift{{Widget: "tab3", Value: 0.02}}, Requests: 61, Xas: 9, TransferBytes: 9 << 20, WeightBytes: 9 << 20}},
		{Name: "Shop.Menu", URL: "/p/menu", Status: UIPageChecked, Load: &UILoad{Since: "load",
			TTFBMs: 30, FCPMs: 900, LCPMs: 4300, LCPWidget: "hero", ReadyMs: 5000, CLS: 0.31, Requests: 58, Xas: 7, TransferBytes: 250 << 10, WeightBytes: 6 << 20}},
		{Name: "Shop.Cart_Drawer", Status: UIPageChecked, Via: "journey Browse, step cart", Load: &UILoad{Since: "step",
			CLS: 0.12, Requests: 10, Xas: 4, TransferBytes: 600 << 10, WeightBytes: 600 << 10}},
		{Name: "Shop.ItemInfo", Status: UIPageChecked, Via: "journey Browse, step info", Load: &UILoad{Since: "load",
			CLS: 0.02, ShiftWidgets: []UIShift{{Widget: "dbgFoot", Value: 0.01}, {Widget: "grepInput", Value: 0.0001}}, Requests: 62, Xas: 13, TransferBytes: 8 << 20, WeightBytes: 8 << 20}},
		{Name: "Shop.Broken", URL: "/p/broken", Status: UIPageChecked, Load: &UILoad{Error: "Execution context was destroyed"}},
		{Name: "Shop.NoLoad", URL: "/p/none", Status: UIPageChecked},
	}}
	_, md := renderUIMarkdown(t, d, nil)
	mustContain(t, md,
		"## Page load",
		"| `Shop.Home` (home page, `/`) | page load, empty cache | 40 ms | 850 ms | 1.2 s (`h1`) | 2.3 s | 0.030 | `tab3` 0.020 | 61 (9) | 9.0 MB | 9.0 MB |",
		"| `Shop.Menu` | page load | 30 ms | 900 ms | 4.3 s (`hero`) | 5.0 s | 0.310 |  | 58 (7) | 250 KB | 6.0 MB |",
		"| `Shop.Cart_Drawer` | Browse, step cart |  |  |  |  | 0.120 |  | 10 (4) | 600 KB | 600 KB |",
		"| `Shop.ItemInfo` | Browse, step info, from the page load |  |  |  |  | 0.020 | `dbgFoot` 0.010 | 62 (13) | 8.0 MB | 8.0 MB |",
		"Not read: Shop.Broken: Execution context was destroyed.",
		// Menu is poor (LCP and CLS), the drawer needs improvement (CLS).
		"| page load, poor | 1 — of 4 read: LCP over 4 s or CLS over 0.25; 1 needing improvement",
	)
	if strings.Contains(md, "Shop.NoLoad` | page load") {
		t.Error("a page with no reading is listed")
	}

	// No page read: no section and no stat.
	for i := range d.Pages {
		d.Pages[i].Load = nil
	}
	if _, md := renderUIMarkdown(t, d, nil); strings.Contains(md, "## Page load") || strings.Contains(md, "page load, poor") {
		t.Error("a run without --load shows the section")
	}
}

func TestBandClass(t *testing.T) {
	for _, c := range []struct {
		v    float64
		want string
	}{{2500, "ok"}, {2501, "warn"}, {4000, "warn"}, {4001, "bad"}} {
		if got := bandClass(c.v, lcpBand); got != c.want {
			t.Errorf("LCP %v = %s, want %s", c.v, got, c.want)
		}
	}
}
