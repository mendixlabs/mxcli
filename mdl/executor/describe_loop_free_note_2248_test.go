// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// upstream mendixlabs/mxcli#2248: a free note (an annotation linked to
// nothing) placed inside a loop body was missing from `describe microflow`,
// with no warning. The top-level free-note prefix only walks the microflow's
// own collection, and the loop body's traversal only prints notes attached to
// an activity, so a note on the loop's canvas fell between the two.

func loopWithFreeNote(caption string, attached bool) *microflows.Microflow {
	act := loopBodyLog("body-1", 100, 100, "in the loop")
	free := note("free-1", caption, model.Point{X: 40, Y: 20}, model.Size{Width: 180, Height: 60})
	inner := &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{free, act},
	}
	if attached {
		inner.AnnotationFlows = []*microflows.AnnotationFlow{{OriginID: "free-1", DestinationID: "body-1"}}
	}
	loop := &microflows.LoopedActivity{
		BaseMicroflowObject: microflows.BaseMicroflowObject{
			BaseElement: model.BaseElement{ID: "loop"}, Position: model.Point{X: 200, Y: 100}},
		ObjectCollection: inner,
		LoopSource:       &microflows.IterableList{ListVariableName: "Items", VariableName: "Item"},
	}
	return &microflows.Microflow{ObjectCollection: &microflows.MicroflowObjectCollection{
		Objects: []microflows.MicroflowObject{
			&microflows.StartEvent{BaseMicroflowObject: microflows.BaseMicroflowObject{
				BaseElement: model.BaseElement{ID: "start"}, Position: model.Point{X: 0, Y: 100}}},
			loop,
			&microflows.EndEvent{BaseMicroflowObject: microflows.BaseMicroflowObject{
				BaseElement: model.BaseElement{ID: "end"}, Position: model.Point{X: 600, Y: 100}}},
		},
		Flows: []*microflows.SequenceFlow{
			{OriginID: "start", DestinationID: "loop"},
			{OriginID: "loop", DestinationID: "end"},
		},
	}}
}

// Control: drop the emitLoopBody free-note prefix and the note is absent from
// the description — the reported symptom.
func TestDescribeLoop_FreeNoteInBodyIsDescribed(t *testing.T) {
	body := describeWithFreeNotes(t, loopWithFreeNote("loop canvas note", false))

	if got := strings.Count(body, "'loop canvas note'"); got != 1 {
		t.Fatalf("the loop-body free note is described %d times, want once:\n%s", got, body)
	}
	noteAt := strings.Index(body, "'loop canvas note'")
	beginAt := strings.Index(body, "begin")
	endAt := strings.Index(body, "end loop")
	if beginAt < 0 || endAt < 0 || noteAt < beginAt || noteAt > endAt {
		t.Fatalf("the free note must be described inside the loop body:\n%s", body)
	}
	if !strings.Contains(body, "position: (40, 20)") || !strings.Contains(body, "free: true") {
		t.Errorf("the free note must keep its geometry and say it is free:\n%s", body)
	}
}

// The text is the contract: the description re-executes into a loop whose own
// collection holds the note, unattached.
func TestDescribeLoop_FreeNoteInBodyRoundTrips(t *testing.T) {
	body := describeWithFreeNotes(t, loopWithFreeNote("loop canvas note", false))

	src := "create microflow M.F ($Items: list of M.Item)\nbegin\n" + body + "\nend;"
	prog, parseErrs := visitor.Build(src)
	if len(parseErrs) > 0 {
		t.Fatalf("DESCRIBE output does not parse: %v\n%s", parseErrs, src)
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	fb := &flowBuilder{posX: 100, posY: 100, spacing: HorizontalSpacing, measurer: &layoutMeasurer{},
		varTypes: map[string]string{"Items": "List of M.Item"}, declaredVars: map[string]string{}}
	oc := fb.buildFlowGraph(mf.Body, nil)
	if errs := fb.GetErrors(); len(errs) > 0 {
		t.Fatalf("rebuild reported errors: %v\n%s", errs, body)
	}

	var loop *microflows.LoopedActivity
	for _, o := range oc.Objects {
		if _, isNote := o.(*microflows.Annotation); isNote {
			t.Errorf("the note came back outside the loop:\n%s", body)
		}
		if l, ok := o.(*microflows.LoopedActivity); ok {
			loop = l
		}
	}
	if loop == nil {
		t.Fatalf("rebuild produced no loop:\n%s", body)
	}
	var found *microflows.Annotation
	for _, o := range loop.ObjectCollection.Objects {
		if a, ok := o.(*microflows.Annotation); ok && a.Caption == "loop canvas note" {
			found = a
		}
	}
	if found == nil {
		t.Fatalf("the note is not in the rebuilt loop body:\n%s", body)
	}
	if found.Position != (model.Point{X: 40, Y: 20}) {
		t.Errorf("position = %v, want (40, 20)", found.Position)
	}
	for _, af := range append(append([]*microflows.AnnotationFlow(nil), oc.AnnotationFlows...), loop.ObjectCollection.AnnotationFlows...) {
		if af.OriginID == found.ID {
			t.Errorf("the free note came back attached to %s:\n%s", af.DestinationID, body)
		}
	}
}

// A note attached to a body activity is described there, not again as free.
func TestDescribeLoop_AttachedNoteIsNotAlsoFree(t *testing.T) {
	body := describeWithFreeNotes(t, loopWithFreeNote("attached note", true))
	if got := strings.Count(body, "'attached note'"); got != 1 {
		t.Fatalf("the attached note is described %d times, want once:\n%s", got, body)
	}
	if strings.Contains(body, "free: true") {
		t.Errorf("an attached note must not be described as free:\n%s", body)
	}
}

// A body that holds nothing but the note has no statement to carry it: say
// so rather than drop it in silence.
func TestDescribeLoop_FreeNoteInEmptyBodyWarns(t *testing.T) {
	mf := loopWithFreeNote("lonely note", false)
	loop := mf.ObjectCollection.Objects[1].(*microflows.LoopedActivity)
	loop.ObjectCollection.Objects = loop.ObjectCollection.Objects[:1]

	body := describeWithFreeNotes(t, mf)
	if !strings.Contains(body, "-- WARNING:") || !strings.Contains(body, "lonely note") {
		t.Fatalf("a free note in an otherwise empty loop body must be warned about:\n%s", body)
	}
}
