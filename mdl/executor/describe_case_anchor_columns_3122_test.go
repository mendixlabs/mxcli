// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3122: in a project whose layout-config.yaml sets
// `case-split: first-right-rest-columns`, DESCRIBE judged a CASE outcome's side
// against the lane layout's defaults. The sides the script wrote are the lane
// defaults (top, right, bottom), so they were left out of the description, and
// re-executing it drew the column defaults: a change the loop-body splice
// refuses (MDL-V1-REBUILD).
func TestEnumCaseAnchorFragments_ColumnLayout_3122(t *testing.T) {
	side := func(s ast.AnchorSide) *ast.FlowAnchors {
		return &ast.FlowAnchors{From: s, To: ast.AnchorSideUnset}
	}
	s := enumSplit([]ast.EnumSplitCase{
		enumCase("InsertDrop", logStatements(1)),
		enumCase("RemoveBlock", logStatements(1)),
		enumCase("(empty)", logStatements(1)),
	}, nil)
	s.Annotations = &ast.ActivityAnnotations{CaseAnchors: []ast.CaseAnchor{
		{Value: "InsertDrop", Anchors: side(ast.AnchorSideTop)},
		{Value: "RemoveBlock", Anchors: side(ast.AnchorSideRight)},
	}}
	fb := buildWithLayout(t, []ast.MicroflowStatement{s}, caseColumnsLayout())
	split, _ := firstOfType[*microflows.ExclusiveSplit](fb.objects)
	objects := map[model.ID]microflows.MicroflowObject{}
	for _, o := range fb.objects {
		objects[o.GetID()] = o
	}
	byOrigin := map[model.ID][]*microflows.SequenceFlow{}
	for _, f := range fb.flows {
		byOrigin[f.OriginID] = append(byOrigin[f.OriginID], f)
	}

	ctx := &ExecContext{describedFlowLayout: caseColumnsLayout()}
	got := enumCaseAnchorFragments(ctx, split.GetID(), byOrigin, objects, nil)
	want := []string{"InsertDrop: (from: top)", "RemoveBlock: (from: right)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("column layout: fragments %q, want %q", got, want)
	}

	// The lane layout, built the same way, needs none: its defaults are the
	// sides written.
	fb = buildWithLayout(t, []ast.MicroflowStatement{s}, nil)
	split, _ = firstOfType[*microflows.ExclusiveSplit](fb.objects)
	objects = map[model.ID]microflows.MicroflowObject{}
	for _, o := range fb.objects {
		objects[o.GetID()] = o
	}
	byOrigin = map[model.ID][]*microflows.SequenceFlow{}
	for _, f := range fb.flows {
		byOrigin[f.OriginID] = append(byOrigin[f.OriginID], f)
	}
	if got := enumCaseAnchorFragments(&ExecContext{}, split.GetID(), byOrigin, objects, nil); len(got) != 0 {
		t.Fatalf("lane layout: fragments %q, want none", got)
	}
}
