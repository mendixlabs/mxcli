// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
)

// ako/mxcli#2918: a pop-up page is measured where a page's button opened it.
// A page measured already keeps its result; a dialog that did not open fails
// its page with why; a page the model does not have is reported.
func TestUIApplyDialogProbes(t *testing.T) {
	notChecked := func(n string) projectreport.UIPage {
		return projectreport.UIPage{Name: n, Status: projectreport.UIPageNotChecked, Reason: "needs a page parameter, so it cannot be opened on its own"}
	}
	plan := []projectreport.UIPage{
		{Name: "Obs.Overview", URL: "/p/overview", Status: projectreport.UIPageChecked},
		notChecked("Obs.Waarneming_New"),
		notChecked("Obs.Notice"),
		notChecked("Obs.Info"),
		notChecked("Obs.Cart"),
		{Name: "Obs.Done", Status: projectreport.UIPageChecked, Via: "journey A, step b"},
	}
	sig := &docker.PageSignals{Contrast: &docker.ContrastResult{Checked: 7}, ContrastDark: &docker.ContrastResult{Checked: 7, FailedCount: 1,
		Failed: []docker.ContrastFailure{{ContrastSample: docker.ContrastSample{Widget: "dlgTitle"}}}}}
	warn := uiApplyDialogProbes(plan, "Obs.Overview", []docker.DialogProbe{
		{Widget: "btnNew", Page: "Obs.Waarneming_New", Signals: sig},
		{Widget: "lnkNotice", Page: "Obs.Notice", Error: "clicking lnkNotice opened no dialog"},
		{Widget: "btnDone", Page: "Obs.Done", Signals: sig},
		{Widget: "btnGone", Page: "Obs.Gone", Signals: sig},
		{Widget: "ctnInfo", Page: "Obs.Info", Flow: "Obs.ACT_Info", Signals: sig},
		{Widget: "ctnCart", Page: "Obs.Cart", Flow: "Obs.NF_Cart", NotOpened: true, Error: `clicking ctnCart opened a dialog titled "Error", not this page ("Cart")`},
	}, nil)

	if p := plan[1]; p.Status != projectreport.UIPageChecked || p.Reason != "" || p.Checked != 7 || p.Via != "`btnNew` on `Obs.Overview`" {
		t.Errorf("measured as a pop-up: %+v", p)
	}
	if p := plan[2]; p.Status != projectreport.UIPageFailed || !strings.Contains(p.Reason, "opened no dialog") {
		t.Errorf("a dialog that did not open: %+v", p)
	}
	// ako/mxcli#2946: through a flow.
	if p := plan[3]; p.Status != projectreport.UIPageChecked || p.Via != "`ctnInfo` on `Obs.Overview`, calling `Obs.ACT_Info`" {
		t.Errorf("measured through a flow: %+v", p)
	}
	if p := plan[4]; p.Status != projectreport.UIPageNotChecked || p.Via != "" ||
		p.Reason != "`ctnCart` on `Obs.Overview` calls `Obs.NF_Cart`, which did not open it: clicking ctnCart opened a dialog titled \"Error\", not this page (\"Cart\")" {
		t.Errorf("a flow that opened another dialog leaves it not checked: %+v", p)
	}
	if p := plan[5]; p.Via != "journey A, step b" {
		t.Errorf("a page measured already keeps its result: %+v", p)
	}
	if len(warn) != 1 || !strings.Contains(warn[0], "Obs.Gone") {
		t.Errorf("warnings = %q", warn)
	}
}

// ako/mxcli#2965: a planned pop-up whose opener page failed says so, with
// the opener's reason; one whose opener was measured, or that was measured
// by another route, keeps what it has.
func TestUIDialogOpenerFailed(t *testing.T) {
	const param = "needs a page parameter, so it cannot be opened on its own"
	plan := []projectreport.UIPage{
		{Name: "Obs.Admin", URL: "/p/admin", Status: projectreport.UIPageFailed, Reason: "the page did not load: 403"},
		{Name: "Obs.Overview", URL: "/p/overview", Status: projectreport.UIPageChecked},
		{Name: "Obs.Account_Edit", Status: projectreport.UIPageNotChecked, Reason: param},
		{Name: "Obs.Done", Status: projectreport.UIPageChecked, Via: "journey A, step b"},
		{Name: "Obs.Cart", Status: projectreport.UIPageNotChecked, Reason: "`ctnCart` on `Obs.Overview` calls `Obs.NF_Cart`, which did not open it: no dialog"},
	}
	uiDialogOpenerFailed(plan, map[string][]projectreport.UIDialogTarget{
		"Obs.Admin":    {{Widget: "btnEditAcc", Page: "Obs.Account_Edit"}, {Widget: "btnDone", Page: "Obs.Done"}},
		"Obs.Overview": {{Widget: "ctnCart", Page: "Obs.Cart", Flow: "Obs.NF_Cart"}},
	})
	want := []string{"the page did not load: 403", "",
		"a pop-up, to be opened by `btnEditAcc` on `Obs.Admin`, which was not measured: the page did not load: 403",
		"", "`ctnCart` on `Obs.Overview` calls `Obs.NF_Cart`, which did not open it: no dialog"}
	for i, w := range want {
		if plan[i].Reason != w {
			t.Errorf("%s: got %q, want %q", plan[i].Name, plan[i].Reason, w)
		}
	}
}
