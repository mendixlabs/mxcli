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
		{Name: "Obs.Done", Status: projectreport.UIPageChecked, Via: "journey A, step b"},
	}
	sig := &docker.PageSignals{Contrast: &docker.ContrastResult{Checked: 7}, ContrastDark: &docker.ContrastResult{Checked: 7, FailedCount: 1,
		Failed: []docker.ContrastFailure{{ContrastSample: docker.ContrastSample{Widget: "dlgTitle"}}}}}
	warn := uiApplyDialogProbes(plan, "Obs.Overview", []docker.DialogProbe{
		{Widget: "btnNew", Page: "Obs.Waarneming_New", Signals: sig},
		{Widget: "lnkNotice", Page: "Obs.Notice", Error: "clicking lnkNotice opened no dialog"},
		{Widget: "btnDone", Page: "Obs.Done", Signals: sig},
		{Widget: "btnGone", Page: "Obs.Gone", Signals: sig},
	}, nil)

	if p := plan[1]; p.Status != projectreport.UIPageChecked || p.Reason != "" || p.Checked != 7 || p.Via != "`btnNew` on `Obs.Overview`" {
		t.Errorf("measured as a pop-up: %+v", p)
	}
	if p := plan[2]; p.Status != projectreport.UIPageFailed || !strings.Contains(p.Reason, "opened no dialog") {
		t.Errorf("a dialog that did not open: %+v", p)
	}
	if p := plan[3]; p.Via != "journey A, step b" {
		t.Errorf("a page measured already keeps its result: %+v", p)
	}
	if len(warn) != 1 || !strings.Contains(warn[0], "Obs.Gone") {
		t.Errorf("warnings = %q", warn)
	}
}
