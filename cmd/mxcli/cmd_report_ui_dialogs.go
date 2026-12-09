// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
)

// uiApplyDialogProbes records the pop-ups opened from one measured page
// (ako/mxcli#2918) on their own rows in the plan: each pop-up page that was
// not measured otherwise is measured now, as the dialog alone, or failed
// with why the dialog did not open. A dialog a flow did not open
// (ako/mxcli#2946) leaves its page not checked, with why: the flow's logic
// chose otherwise, which is not a defect of the page. It returns a warning
// for a probe of a page that is not in the plan.
func uiApplyDialogProbes(plan []projectreport.UIPage, from string, probes []docker.DialogProbe, scss *projectreport.SCSSIndex) []string {
	byName := map[string]int{}
	for i, p := range plan {
		if p.Name != "" {
			byName[p.Name] = i
		}
	}
	var warn []string
	for _, dp := range probes {
		i, ok := byName[dp.Page]
		if !ok {
			warn = append(warn, fmt.Sprintf("%s on %s opened %s, which is not a page in this model", dp.Widget, from, dp.Page))
			continue
		}
		p := &plan[i]
		if p.Status != projectreport.UIPageNotChecked {
			continue
		}
		if dp.Flow != "" && dp.NotOpened {
			p.Reason = fmt.Sprintf("`%s` on `%s` calls `%s`, which did not open it: %s", dp.Widget, from, dp.Flow, dp.Error)
			continue
		}
		p.Via = fmt.Sprintf("`%s` on `%s`", dp.Widget, from)
		if dp.Flow != "" {
			p.Via += fmt.Sprintf(", calling `%s`", dp.Flow)
		}
		p.Reason = ""
		if dp.Error != "" || dp.Signals == nil {
			p.Status, p.Reason = projectreport.UIPageFailed, "the pop-up probe failed: "+dp.Error
			continue
		}
		p.Status = projectreport.UIPageChecked
		uiApplySignals(p, *dp.Signals, docker.EvaluatePage(*dp.Signals, docker.CheckSpec{AllowConsoleErrors: true}), scss)
	}
	return warn
}

// uiDialogOpenerFailed gives each planned pop-up whose opener page was not
// measured — it failed to load or to be measured — the reason it was not
// opened (ako/mxcli#2965), instead of the reason it cannot be loaded on its
// own: the opener is what to fix first.
func uiDialogOpenerFailed(plan []projectreport.UIPage, dialogPlan map[string][]projectreport.UIDialogTarget) {
	byName := map[string]int{}
	for i, p := range plan {
		if p.Name != "" {
			byName[p.Name] = i
		}
	}
	for from, ds := range dialogPlan {
		i, ok := byName[from]
		if !ok || plan[i].Status == projectreport.UIPageChecked {
			continue
		}
		for _, d := range ds {
			j, ok := byName[d.Page]
			if !ok || plan[j].Status != projectreport.UIPageNotChecked {
				continue
			}
			plan[j].Reason = fmt.Sprintf("a pop-up, to be opened by `%s` on `%s`, which was not measured: %s", d.Widget, from, plan[i].Reason)
		}
	}
}
