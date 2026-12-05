// SPDX-License-Identifier: Apache-2.0

package main

import (
	"image/color"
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

// The first screen is measured into the advisory measures; none taken, none
// measured; a broken one says so.
func TestUIAdvisory_FromTheFirstScreen(t *testing.T) {
	if a := uiAdvisory(docker.PageSignals{}); a != nil {
		t.Errorf("measured with no screenshot: %+v", a)
	}
	a := uiAdvisory(docker.PageSignals{FirstScreen: shotOf(t, color.RGBA{220, 30, 30, 255}).PNG})
	if a == nil || a.Error != "" || a.Width != 200 || !a.Content || a.Complexity < 2 {
		t.Errorf("a red dot on white: %+v", a)
	}
	if a := uiAdvisory(docker.PageSignals{FirstScreen: "bm90IGEgcG5n"}); a == nil || a.Error == "" {
		t.Errorf("a broken screenshot: %+v", a)
	}
}
