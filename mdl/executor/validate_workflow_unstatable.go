// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// Settings a Studio Pro author can give a workflow that MDL has no words for, so
// a rebuild from a statement resets them without a word (ako/mxcli#1713).
// Measured on mxbuild 11.15.0: a stored workflow given each of them passed mx
// check; describe printed none of them, and replaying the description with
// `create or modify` reported "Modified workflow" and left none of them:
//
//	a user task's task name 'Review {1}' (caption 'Review')   reset to 'Review' (stated since #1714)
//	its parameter {1} = $WorkflowContext/Name                 dropped (stated since #1714)
//	a timer boundary event's caption                          blanked (stated since #1715)
//	a non-interrupting timer's recurrence                     dropped (stated since #1716)
//
// The rebuild writes a boundary event without its annotation, which is refused
// until MDL can state it. A user task's task name and the texts' parameters
// are stated since ako/mxcli#1714 (`task name '…'`, `… with ({1} = …)`), and a
// timer's recurrence since ako/mxcli#1716 (`repeat every …`); describe prints
// them.

// rawBoundaryEventLosses lists what rebuilding a stored activity resets on its
// boundary events: an annotation. A timer's caption (ako/mxcli#1715) and
// recurrence (#1716) are stated, and printed by describe.
func rawBoundaryEventLosses(d map[string]any) []string {
	var out []string
	for _, be := range rawList(d["BoundaryEvents"]) {
		bm, ok := be.(map[string]any)
		if !ok {
			continue
		}
		kind := rawBoundaryEventKind(bm)
		if a, ok := bm["Annotation"].(map[string]any); ok {
			text, _ := a["Description"].(string)
			out = append(out, fmt.Sprintf("its %s boundary event has annotation '%s', which MDL cannot state", kind, text))
		}
	}
	return out
}

// rawBoundaryEventKind is a stored boundary event's kind as MDL writes it after
// `boundary event`: "interrupting timer", "non interrupting notification", ….
func rawBoundaryEventKind(bm map[string]any) string {
	t, _ := bm["$Type"].(string)
	t = strings.TrimSuffix(strings.TrimPrefix(t, "Workflows$"), "BoundaryEvent")
	kind := "interrupting"
	if strings.HasPrefix(t, "NonInterrupting") {
		kind = "non interrupting"
		t = strings.TrimPrefix(t, "NonInterrupting")
	} else {
		t = strings.TrimPrefix(t, "Interrupting")
	}
	return kind + " " + strings.ToLower(t)
}

// modelledWorkflowActivities are the stored activity kinds the reader models, so
// describe prints them, or leaves out a marker the rebuild writes again. The
// event sub-process starts are matched by EventSubProcessStartFromStorageType.
var modelledWorkflowActivities = map[string]bool{
	"Workflows$StartWorkflowActivity":          true,
	"Workflows$EndWorkflowActivity":            true,
	"Workflows$EndOfParallelSplitPathActivity": true,
	"Workflows$EndOfBoundaryEventPathActivity": true,
	"Workflows$UserTask":                       true,
	"Workflows$SingleUserTaskActivity":         true,
	"Workflows$MultiUserTaskActivity":          true,
	"Workflows$CallMicroflowTask":              true,
	"Workflows$CallMicroflowActivity":          true,
	"Workflows$AIAgentTaskActivity":            true,
	"Workflows$CallWorkflowActivity":           true,
	"Workflows$ExclusiveSplitActivity":         true,
	"Workflows$ParallelSplitActivity":          true,
	"Workflows$JumpToActivity":                 true,
	"Workflows$WaitForTimerActivity":           true,
	"Workflows$WaitForNotificationActivity":    true,
	"Workflows$NotificationActivity":           true,
	// Mendix 11.18's ad-hoc sub-process, stated since ako/mxcli#3229.
	"Workflows$AdHocSubProcessActivity": true,
}

// rawUnknownActivities lists the activities in any flow below d whose kind mxcli
// does not model. describe prints one
// as a comment, so a rebuild deletes it with everything in it. It lists what is
// known rather than what is not, so a kind a later Mendix adds is refused too.
func rawUnknownActivities(d map[string]any) []string {
	var out []string
	walkRawDocs(d, func(flow map[string]any) {
		for _, a := range rawList(flow["Activities"]) {
			am, ok := a.(map[string]any)
			if !ok {
				continue
			}
			kind, _ := am["$Type"].(string)
			if _, _, start := workflows.EventSubProcessStartFromStorageType(kind); start || modelledWorkflowActivities[kind] {
				continue
			}
			name, _ := am["Name"].(string)
			out = append(out, fmt.Sprintf("activity '%s' (%s), which mxcli does not support and would delete with everything in it", name, kind))
		}
	})
	return out
}

// rawUnstatableWorkflowState lists, for CREATE OR MODIFY WORKFLOW, what the
// stored workflow holds that rebuilding it resets. Boundary-event state counts
// wherever it is, since a boundary event the statement does not restate is
// refused already.
func rawUnstatableWorkflowState(raw map[string]any) []string {
	var out []string
	walkRawDocs(raw, func(d map[string]any) {
		name, _ := d["Name"].(string)
		for _, r := range rawBoundaryEventLosses(d) {
			out = append(out, fmt.Sprintf("activity '%s': %s", name, r))
		}
	})
	return append(out, rawUnknownActivities(raw)...)
}

// rawUnstatableActivityState lists, for REPLACE ACTIVITY, what the stored
// activity holds that rebuilding it from the replacement resets or deletes.
func rawUnstatableActivityState(d map[string]any) []string {
	return append(rawBoundaryEventLosses(d), rawUnknownActivities(d)...)
}
