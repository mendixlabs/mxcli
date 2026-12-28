// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
)

// ako/mxcli#2901: the alignment checks become findings that say by how much,
// and only on the axis that differs.
func TestUILayout_AlignmentFindings(t *testing.T) {
	got := uiLayout([]docker.LayoutResult{{Width: 1280,
		Mismatched: []docker.LayoutGroup{{Widget: "dgOrders › div.filter-container", Parts: []string{"dgOrders › =", "dgOrders › input.form-control"}, Heights: []int{38, 32}, Edge: 6}},
		Unequal: []docker.LayoutUnequal{
			{Widget: "kpiRow", Kind: "div.card", N: 4, MinH: 88, MaxH: 149},
			{Widget: "tiles", Kind: "div.tile", N: 2, MinH: 80, MaxH: 80, MinW: 150, MaxW: 200},
		},
	}})
	want := map[string]string{
		"mismatched:dgOrders › div.filter-container": "`dgOrders › =`, `dgOrders › input.form-control`: 38, 32 px tall, edges up to 6 px apart",
		"unequal:kpiRow": "4 × `div.card` in one row, 88–149 px tall",
		"unequal:tiles":  "2 × `div.tile` in one row, 150–200 px wide",
	}
	if len(got.Findings) != len(want) {
		t.Fatalf("findings = %+v", got.Findings)
	}
	for _, f := range got.Findings {
		if w := want[f.Check+":"+f.Widget]; w != f.Detail {
			t.Errorf("%s %s: %q, want %q", f.Check, f.Widget, f.Detail, w)
		}
	}
	for _, f := range got.Findings {
		switch f.Widget {
		case "kpiRow":
			if f.Fix != projectreport.UIUnequalFix(true, false) {
				t.Errorf("the KPI row differs in height and is advised on height: %q", f.Fix)
			}
		case "tiles":
			if f.Fix != projectreport.UIUnequalFix(false, true) {
				t.Errorf("the tiles differ in width and are advised on width: %q", f.Fix)
			}
		}
	}
	if got.Findings[0].Check != projectreport.UILayoutMismatched {
		t.Errorf("the mismatched group lists first: %+v", got.Findings)
	}
}
