// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
)

// ako/mxcli#2894: a page the probe cannot open by URL is measured where a
// journey opened it. A URL result is kept over a journey's; a page no journey
// opened says so; a probe of a page the model does not have is reported.
func TestUIApplyJourneyProbes(t *testing.T) {
	measured := docker.PageSignals{Contrast: &docker.ContrastResult{Checked: 12}, FinalURL: "http://localhost:8080/p/orders"}
	plan := []projectreport.UIPage{
		{Name: "Shop.Home", Home: true, URL: "/", Status: projectreport.UIPageChecked},
		{Name: "Shop.Order_Edit", Status: projectreport.UIPageNotChecked, Reason: "needs a page parameter, so it cannot be opened on its own"},
		{Name: "Shop.Order_View", Status: projectreport.UIPageNotChecked, Reason: "needs a page parameter, so it cannot be opened on its own"},
		{Name: "Shop.Popup", Status: projectreport.UIPageNotChecked, Reason: "has no URL; it is reached only through navigation or another page"},
		{Name: "Shop.Busy", Status: projectreport.UIPageNotChecked, Reason: "needs a page parameter, so it cannot be opened on its own"},
	}
	probes := []docker.JourneyProbe{
		{Page: "Shop.Home", Journey: "Order", Step: "open", Signals: docker.PageSignals{Contrast: &docker.ContrastResult{Checked: 99}}},
		{Page: "Shop.Order_Edit", Journey: "Order", Step: "edit", Signals: measured},
		{Page: "Shop.Popup", Journey: "Order", Step: "pick", Signals: measured},
		{Page: "Shop.Busy", Journey: "Order", Step: "wait", Signals: docker.PageSignals{Unsettled: true, Contrast: &docker.ContrastResult{}}},
		{Page: "Shop.Gone", Journey: "Order", Step: "x", Signals: measured},
		{Page: "Shop.Order_View", Journey: "Order", Step: "view", Error: "Target page, context or browser has been closed"},
	}
	warn := uiApplyJourneyProbes(plan, probes, nil)

	if plan[0].Checked != 0 || plan[0].Via != "" {
		t.Errorf("the URL result is kept: %+v", plan[0])
	}
	if p := plan[1]; p.Status != projectreport.UIPageChecked || p.Reason != "" || p.Checked != 12 || p.Via != "journey Order, step edit" {
		t.Errorf("measured on the journey: %+v", p)
	}
	if p := plan[3]; p.Status != projectreport.UIPageChecked || p.Via != "journey Order, step pick" {
		t.Errorf("a page with no URL, measured on the journey: %+v", p)
	}
	if p := plan[4]; p.Status != projectreport.UIPageFailed || !strings.Contains(p.Reason, "still loading") || p.Via == "" {
		t.Errorf("a page that did not settle fails: %+v", p)
	}
	if p := plan[2]; p.Status != projectreport.UIPageFailed || !strings.Contains(p.Reason, "has been closed") {
		t.Errorf("a probe that errored fails the page: %+v", p)
	}
	if len(warn) != 1 || !strings.Contains(warn[0], "Shop.Gone") {
		t.Errorf("warnings = %q", warn)
	}

	// No journey reached it.
	plan = []projectreport.UIPage{{Name: "Shop.Lonely", Status: projectreport.UIPageNotChecked, Reason: "needs a page parameter, so it cannot be opened on its own"}}
	uiApplyJourneyProbes(plan, nil, nil)
	if !strings.HasSuffix(plan[0].Reason, "; no journey opened it") {
		t.Errorf("reason = %q", plan[0].Reason)
	}
}

// The load reading goes onto the page with the rest of its signals.
func TestUIApplySignals_Load(t *testing.T) {
	p := projectreport.UIPage{Name: "Shop.Menu", Status: projectreport.UIPageChecked}
	uiApplySignals(&p, docker.PageSignals{Contrast: &docker.ContrastResult{Checked: 3}, Load: &docker.PageLoad{
		Since: "load", LCPMs: 900, LCPWidget: "hero", CLS: 0.2, Xas: 3,
		ShiftWidgets: []docker.ShiftWidget{{Widget: "tab3", Value: 0.15}}}}, nil, nil)
	if l := p.Load; l == nil || l.LCPMs != 900 || l.LCPWidget != "hero" || l.CLS != 0.2 || l.Xas != 3 ||
		len(l.ShiftWidgets) != 1 || l.ShiftWidgets[0].Widget != "tab3" {
		t.Errorf("load = %+v", p.Load)
	}
}
