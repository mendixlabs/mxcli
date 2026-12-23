// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/workflows"
)

// ako/mxcli#3279 (upstream mendixlabs/mxcli#2245): the notes of a microflow
// (activities_for()) and of a domain model (annotations()) were readable from a
// lint rule, a workflow's were in no table, so a "no TODO notes" rule passed a
// workflow full of them. workflows gains Annotation, the header note describe
// prints, and workflow_activities Annotation, each activity's own note — a
// standalone note's text included.
func TestWorkflowAnnotationsInCatalog(t *testing.T) {
	const modID = model.ID("mod-wf")
	act := func(a workflows.WorkflowActivity, id, name, note string) workflows.WorkflowActivity {
		type based interface {
			SetName(string)
			SetAnnotation(string)
		}
		a.(based).SetName(name)
		a.(based).SetAnnotation(note)
		switch x := a.(type) {
		case *workflows.StartWorkflowActivity:
			x.ID = model.ID(id)
		case *workflows.CallMicroflowTask:
			x.ID = model.ID(id)
		case *workflows.EndWorkflowActivity:
			x.ID = model.ID(id)
		case *workflows.WorkflowAnnotationActivity:
			x.ID = model.ID(id)
		}
		return a
	}
	sticky := &workflows.WorkflowAnnotationActivity{Description: "TODO sticky note"}
	// The header note as mxcli writes it since #1717: on the start activity.
	current := &workflows.Workflow{Name: "HandleBooking", Flow: &workflows.Flow{Activities: []workflows.WorkflowActivity{
		act(&workflows.StartWorkflowActivity{}, "a-start", "Start", "TODO workflow note"),
		act(&workflows.CallMicroflowTask{Microflow: "WF.ACT_Confirm"}, "a-call", "ACT_Confirm", "TODO activity note"),
		act(sticky, "a-sticky", "", ""),
		act(&workflows.EndWorkflowActivity{}, "a-end", "End", ""),
	}}}
	current.ID, current.ContainerID = "wf-1", modID
	// The header note as mxcli wrote it before #1717: the workflow's own.
	legacy := &workflows.Workflow{Name: "Legacy", Annotation: "TODO legacy note",
		Flow: &workflows.Flow{Activities: []workflows.WorkflowActivity{
			act(&workflows.StartWorkflowActivity{}, "l-start", "Start", ""),
		}}}
	legacy.ID, legacy.ContainerID = "wf-2", modID

	cat, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	tx, err := cat.CatalogDB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	b := &Builder{
		catalog: cat,
		reader: &mock.MockBackend{
			ListWorkflowsFunc: func() ([]*workflows.Workflow, error) {
				return []*workflows.Workflow{current, legacy}, nil
			},
		},
		snapshot: &Snapshot{ID: "snap-1"},
		hierarchy: &hierarchy{
			moduleIDs:       map[model.ID]bool{modID: true},
			moduleNames:     map[model.ID]string{modID: "WF"},
			containerParent: map[model.ID]model.ID{},
			folderNames:     map[model.ID]string{},
		},
		tx: wrapTx(tx),
	}
	if err := b.buildWorkflows(); err != nil {
		t.Fatalf("buildWorkflows: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	got := agentQueryRows(t, cat, `SELECT QualifiedName, Annotation FROM workflows ORDER BY QualifiedName`)
	want := []string{"WF.HandleBooking|TODO workflow note", "WF.Legacy|TODO legacy note"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("workflows.Annotation:\n got %q\nwant %q", got, want)
	}

	got = agentQueryRows(t, cat, `SELECT WorkflowQualifiedName, Id, ActivityType, Annotation
		FROM workflow_activities ORDER BY WorkflowQualifiedName, Sequence`)
	want = []string{
		"WF.HandleBooking|a-start|StartWorkflow|TODO workflow note",
		"WF.HandleBooking|a-call|CallMicroflow|TODO activity note",
		"WF.HandleBooking|a-sticky|WorkflowAnnotation|TODO sticky note",
		"WF.HandleBooking|a-end|EndWorkflow|",
		"WF.Legacy|l-start|StartWorkflow|",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("workflow_activities.Annotation:\n got %q\nwant %q", got, want)
	}
}
