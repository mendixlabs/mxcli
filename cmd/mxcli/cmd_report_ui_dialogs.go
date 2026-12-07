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
// with why the dialog did not open. It returns a warning for a probe of a
// page that is not in the plan.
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
		p.Via = fmt.Sprintf("`%s` on `%s`", dp.Widget, from)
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
