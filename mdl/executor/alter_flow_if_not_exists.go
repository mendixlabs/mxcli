// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/mfmutator"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// fragmentAlreadyAt decides an `insert if not exists` on a flow
// (mendixlabs/mxcli#1691): whether the fragment's statements already sit right
// after the target (insert after) or right before it (insert before) in the
// stored flow. Both sides are rendered as describe prints an activity, so "the
// same statement" means what a reader of describe would call the same.
//
// The guard compares a straight run of activities. A fragment with a decision,
// a loop or a merge in it has no single "right after", so it is refused rather
// than inserted a second time on the next run.
func (a *alterFlowContext) fragmentAlreadyAt(ctx *ExecContext, op *ast.AlterFlowOperation, target mfmutator.Candidate, frag *backend.MicroflowFragment) (bool, error) {
	want, ok := fragmentRun(frag)
	if !ok {
		return false, fmt.Errorf("insert if not exists takes a straight run of activities; " +
			"this fragment holds a decision, loop or merge, so a second run cannot tell whether it is already there")
	}
	oc := a.collectionOf(target.ID)
	if oc == nil || len(want) == 0 {
		return false, nil
	}
	byID := make(map[model.ID]microflows.MicroflowObject, len(oc.Objects))
	for _, o := range oc.Objects {
		byID[o.GetID()] = o
	}
	forward := op.Op == ast.AlterFlowInsertAfter
	got := make([]microflows.MicroflowObject, 0, len(want))
	cur := target.ID
	for range want {
		id, ok := soleNeighbour(oc.Flows, cur, forward)
		if !ok || byID[id] == nil {
			return false, nil
		}
		got = append(got, byID[id])
		cur = id
	}
	if !forward {
		for i, j := 0, len(got)-1; i < j; i, j = i+1, j-1 {
			got[i], got[j] = got[j], got[i]
		}
	}
	render := func(o microflows.MicroflowObject) string {
		return strings.Join(strings.Fields(formatActivity(ctx, o, a.entityNames, a.microflowNames)), " ")
	}
	for i := range want {
		if render(want[i]) != render(got[i]) {
			return false, nil
		}
	}
	return true, nil
}

// fragmentRun lists a fragment's activities from its entry to its exit along
// the flows between them. ok is false when the fragment is not a straight run:
// an activity with more than one way on, or one reached twice.
func fragmentRun(frag *backend.MicroflowFragment) ([]microflows.MicroflowObject, bool) {
	byID := make(map[model.ID]microflows.MicroflowObject, len(frag.Objects))
	for _, o := range frag.Objects {
		byID[o.GetID()] = o
	}
	var run []microflows.MicroflowObject
	seen := map[model.ID]bool{}
	for cur := frag.Entry; cur != ""; {
		o := byID[cur]
		if o == nil || seen[cur] {
			return nil, false
		}
		switch o.(type) {
		case *microflows.ExclusiveSplit, *microflows.InheritanceSplit, *microflows.ExclusiveMerge, *microflows.LoopedActivity:
			return nil, false
		}
		seen[cur] = true
		run = append(run, o)
		if cur == frag.Exit {
			return run, true
		}
		next, ok := soleNeighbour(frag.Flows, cur, true)
		if !ok {
			return nil, false
		}
		cur = next
	}
	return nil, false
}

// soleNeighbour is the one activity a sequence flow leads to from id (forward)
// or comes from into id (backward), error-handler flows aside. ok is false when
// there is none or more than one.
func soleNeighbour(flows []*microflows.SequenceFlow, id model.ID, forward bool) (model.ID, bool) {
	var found model.ID
	n := 0
	for _, f := range flows {
		if f.IsErrorHandler {
			continue
		}
		if forward && f.OriginID == id {
			found, n = f.DestinationID, n+1
		} else if !forward && f.DestinationID == id {
			found, n = f.OriginID, n+1
		}
	}
	return found, n == 1
}
