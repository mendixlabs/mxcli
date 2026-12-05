// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
)

// A crop is keyed as its finding is annotated: the page goes in after the
// kind, "home" when the page has no name.
func TestUIEvidence_KeysCarryThePage(t *testing.T) {
	s := docker.PageSignals{Evidence: []docker.EvidenceShot{
		{Key: "contrast:txtFaint", Mode: "light", Width: 1280, PNG: "x"},
		{Key: "layout:cut:lblCut", Mode: "light", Width: 390, PNG: "y"},
	}, EvidenceSkipped: 3}
	shots, skipped, _ := uiEvidence("Shop.Home", s)
	if len(shots) != 2 || shots[0].Key != "contrast:Shop.Home:txtFaint" || shots[1].Key != "layout:Shop.Home:cut:lblCut" ||
		shots[1].Width != 390 || shots[1].PNG != "y" || skipped != 3 {
		t.Errorf("shots %+v, skipped %d", shots, skipped)
	}
	if shots, _, _ := uiEvidence("", s); shots[0].Key != "contrast:home:txtFaint" {
		t.Errorf("an unnamed page: %s", shots[0].Key)
	}
}
