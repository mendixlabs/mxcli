// SPDX-License-Identifier: Apache-2.0

package wfnames

import (
	"slices"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// The activities of an ad-hoc sub-process sit in its flows, and every reader of
// a workflow (refs, activity counts, callers) reaches them through SubFlows.
func TestWalkActivitiesVisitsAdHocSubProcess(t *testing.T) {
	flow := func(name string) *workflows.Flow {
		a := &workflows.CallMicroflowTask{}
		a.Name = name
		return &workflows.Flow{Activities: []workflows.WorkflowActivity{a}}
	}
	adhoc := &workflows.AdHocSubProcessActivity{Flows: []*workflows.Flow{flow("first"), nil, flow("second")}}
	adhoc.Name = "adHoc"
	wf := &workflows.Workflow{Flow: &workflows.Flow{Activities: []workflows.WorkflowActivity{adhoc}}}

	var visited []string
	WalkActivities(wf, func(a workflows.WorkflowActivity) { visited = append(visited, a.GetName()) })
	if want := []string{"adHoc", "first", "second"}; !slices.Equal(visited, want) {
		t.Errorf("visited %v, want %v", visited, want)
	}
	if c := CountActivities(wf); c.Total != 3 || c.MicroflowCalls != 2 {
		t.Errorf("counts = %+v, want 3 activities, 2 microflow calls", c)
	}
}
