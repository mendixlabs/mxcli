// SPDX-License-Identifier: Apache-2.0

package main

import (
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
	"image/color"
	"strings"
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

// What breaks only with longer text becomes layout findings of its own; a
// failed pass says why; a page not stretched has none.
func TestUIStretched_FromTheProbe(t *testing.T) {
	if l := uiStretched(docker.PageSignals{}); l != nil {
		t.Errorf("stretched without --stretch-text: %+v", l)
	}
	l := uiStretched(docker.PageSignals{LayoutStretched: []docker.LayoutResult{
		{Width: 1280, Cut: []docker.LayoutText{{Widget: "txtAddress", Text: "Delivery address", By: "clip", Axis: "x", Px: 18}}},
		{Width: 390, Cut: []docker.LayoutText{{Widget: "txtAddress", Text: "Delivery address", By: "clip", Axis: "x", Px: 30}}},
	}})
	if l == nil || len(l.Findings) != 1 || l.Findings[0].Widget != "txtAddress" || len(l.Findings[0].Widths) != 2 {
		t.Errorf("stretched: %+v", l)
	}
	if l := uiStretched(docker.PageSignals{StretchError: "boom"}); l == nil || l.Error != "boom" {
		t.Errorf("a failed pass: %+v", l)
	}
}

// The column walk becomes column balance findings, the counts of the reason
// it was found for; a failed width says so; none run, none reported.
func TestUIColumns_FromTheProbe(t *testing.T) {
	if c := uiColumns(nil); c != nil {
		t.Errorf("columns without the walk: %+v", c)
	}
	c := uiColumns([]docker.ColumnResult{
		{Width: 1280, Tables: 2, Findings: []docker.ColumnFinding{
			{Widget: "gridRows", Column: "Title", Why: "cut", Rows: 5, Cut: 4, CutAfter: 1, Width: 263, Widest: 525, Freed: 628,
				Idle: []docker.ColumnIdle{{Column: "Code", Width: 263, Widest: 53}}},
			{Widget: "tblTasks", Column: "Description", Why: "wraps", Rows: 3, Wrapped: 3, Lines: 9, LinesAfter: 3, CutAfter: 0, Width: 192, Widest: 518, Freed: 330}}},
		{Width: 390, Error: "boom"},
	})
	if c == nil || c.Tables != 2 || len(c.Findings) != 2 || !strings.Contains(c.Error, "390 px: boom") {
		t.Fatalf("columns: %+v", c)
	}
	if f := c.Findings[0]; f.Count != 4 || f.After != 1 || len(f.Idle) != 1 || f.Idle[0].Needs != 53 {
		t.Errorf("cut: %+v", f)
	}
	if f := c.Findings[1]; f.Count != 3 || f.Lines != 9 || f.After != 3 {
		t.Errorf("wraps: %+v", f)
	}
}

// --score-weights is recorded in the data, so the page and its JSON agree
// and a saved run is re-scored; the rest of the data is kept; an empty list
// is equal weights again; a bad weight is refused.
func TestUISetScoreWeights(t *testing.T) {
	env, err := projectreport.NewEnvelope("ui", "Shop", "2026-12-06T10:00:00Z", "test",
		projectreport.UIData{BaseURL: "http://localhost:8080", Pages: []projectreport.UIPage{{Name: "Shop.Home"}}}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := uiSetScoreWeights(env, []string{"palette=2", "density=0"}); err != nil {
		t.Fatal(err)
	}
	var d projectreport.UIData
	if err := env.Decode(&d); err != nil {
		t.Fatal(err)
	}
	if d.ScoreWeights["palette"] != 2 || d.ScoreWeights["density"] != 0 || len(d.ScoreWeights) != 2 ||
		d.BaseURL != "http://localhost:8080" || len(d.Pages) != 1 {
		t.Errorf("data: %+v", d)
	}
	if err := uiSetScoreWeights(env, nil); err != nil || strings.Contains(string(env.Data), "scoreWeights") {
		t.Errorf("equal weights again: %v, %s", err, env.Data)
	}
	if err := uiSetScoreWeights(env, []string{"colour=2"}); err == nil {
		t.Errorf("an unknown part is accepted")
	}
}
