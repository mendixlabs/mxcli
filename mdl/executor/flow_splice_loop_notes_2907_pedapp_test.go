// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2907 (mendixlabs/mxcli#2061): `create or modify` restated from
// describe with only the text of a note on a LOOP changed replaced the loop —
// "spliced: 1 replaced with new element IDs" — while the same change on a note
// on a plain activity was edited in place. The loop, its body and their flows
// came back with the same content under new $IDs, and `diff` showed only the
// note line. The loop is now kept, like a decision (mendixlabs/mxcli#1517):
// its notes are set in place and its body diffed as before.

const loopNotesFlow = `mdl 1;
create or modify microflow MyFirstModule.LoopNotes ($Items: List of System.User)
begin
  @annotation 'Note on the log'
  log info node 'App' 'start';
  @annotation 'Note on the loop'
  loop $It in $Items
  begin
    log info node 'App' 'item';
  end loop;
end;`

// loopNotesState is the loop's $ID, the captions of the notes attached to it,
// and every non-note object's $ID, loop body included.
func loopNotesState(t *testing.T, exec *Executor) (model.ID, []string, map[model.ID]bool) {
	t.Helper()
	mf := loopEditFlowOf(t, exec, "LoopNotes")
	var loop model.ID
	captions := map[model.ID]string{}
	for _, obj := range mf.ObjectCollection.Objects {
		switch o := obj.(type) {
		case *microflows.Annotation:
			captions[o.ID] = o.Caption
		case *microflows.LoopedActivity:
			loop = o.ID
		}
	}
	var notes []string
	for _, af := range mf.ObjectCollection.AnnotationFlows {
		if af.DestinationID == loop {
			notes = append(notes, captions[af.OriginID])
		} else if af.OriginID == loop {
			notes = append(notes, captions[af.DestinationID])
		}
	}
	ids := map[model.ID]bool{}
	for id := range flowObjectIDs(mf.ObjectCollection) {
		if _, isNote := captions[id]; !isNote {
			ids[id] = true
		}
	}
	return loop, notes, ids
}

func TestCreateOrModify_NoteOnALoopChangesInPlace(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := agreeExec(t, exec, loopNotesFlow); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	step := func(t *testing.T, src string) {
		t.Helper()
		out.Reset()
		if err := agreeExec(t, exec, src); err != nil {
			t.Fatalf("refused: %v\n%s", err, out.String())
		}
		if s := out.String(); !strings.Contains(s, "(spliced") || strings.Contains(s, "replaced with new element IDs") {
			t.Errorf("want a splice that replaces nothing:\n%s", s)
		}
		out.Reset()
		if err := agreeExec(t, exec, src); err != nil {
			t.Fatalf("re-run: %v", err)
		}
		if !strings.Contains(out.String(), "Unchanged microflow: MyFirstModule.LoopNotes") {
			t.Errorf("re-run is not Unchanged:\n%s", out.String())
		}
	}
	kept := func(t *testing.T, loop model.ID, ids map[model.ID]bool) {
		t.Helper()
		now, _, after := loopNotesState(t, exec)
		if now != loop {
			t.Errorf("the loop was replaced: %s -> %s", loop, now)
		}
		for id := range ids {
			if !after[id] {
				t.Errorf("object %s (loop body included) was rebuilt", id)
			}
		}
	}

	t.Run("note reworded, restated from describe", func(t *testing.T) {
		loop, _, ids := loopNotesState(t, exec)
		src := describeFlow(t, exec, "LoopNotes")
		if !strings.Contains(src, "'Note on the loop'") {
			t.Fatalf("describe does not print the loop's note:\n%s", src)
		}
		step(t, strings.Replace(src, "'Note on the loop'", "'Changed note on the loop'", 1))
		kept(t, loop, ids)
		if _, notes, _ := loopNotesState(t, exec); len(notes) != 1 || notes[0] != "Changed note on the loop" {
			t.Errorf("loop notes %v, want [Changed note on the loop]", notes)
		}
	})
	t.Run("note reworded and the body changed", func(t *testing.T) {
		loop, _, ids := loopNotesState(t, exec)
		src := strings.Replace(loopNotesFlow, "'Note on the loop'", "'Loop note, third wording'", 1)
		src = strings.Replace(src, "'item'", "'each item'", 1)
		step(t, src)
		kept(t, loop, ids)
		if _, notes, _ := loopNotesState(t, exec); len(notes) != 1 || notes[0] != "Loop note, third wording" {
			t.Errorf("loop notes %v", notes)
		}
	})
	t.Run("note taken off", func(t *testing.T) {
		loop, _, ids := loopNotesState(t, exec)
		src := strings.Replace(loopNotesFlow, "  @annotation 'Note on the loop'\n", "", 1)
		src = strings.Replace(src, "'item'", "'each item'", 1)
		step(t, src)
		kept(t, loop, ids)
		if _, notes, _ := loopNotesState(t, exec); len(notes) != 0 {
			t.Errorf("loop notes %v, want none", notes)
		}
	})
}

// A loop inside a loop body is compared without its notes too, and a body node
// has none set in place: a reworded note there is refused, as before, rather
// than dropped with "Unchanged".
func TestCreateOrModify_NoteOnANestedLoopIsRefused(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	src := `mdl 1;
create or modify microflow MyFirstModule.NestedNotes ($Items: List of System.User)
begin
  loop $It in $Items
  begin
    @annotation 'Inner note'
    loop $In in $Items
    begin
      log info node 'App' 'item';
    end loop;
  end loop;
end;`
	if err := agreeExec(t, exec, src); err != nil {
		t.Fatalf("setup: %v", err)
	}
	// Drawn by hand: a flow still in mxcli's own layout is rebuilt instead,
	// note and all (ako/mxcli#1399).
	driftStoredLayout(t, exec, "NestedNotes")
	before := flowObjectIDs(loopEditFlowOf(t, exec, "NestedNotes").ObjectCollection)
	out.Reset()
	err := agreeExec(t, exec, strings.Replace(src, "Inner note", "Inner note reworded", 1))
	if err == nil || !strings.Contains(err.Error(), "the notes on the Loop") {
		t.Fatalf("want the note change refused, got %v\n%s", err, out.String())
	}
	if desc := describeFlow(t, exec, "NestedNotes"); !strings.Contains(desc, "'Inner note'") {
		t.Errorf("the stored note changed:\n%s", desc)
	}
	after := flowObjectIDs(loopEditFlowOf(t, exec, "NestedNotes").ObjectCollection)
	for id := range before {
		if _, ok := after[id]; !ok {
			t.Errorf("object %s was rebuilt", id)
		}
	}
}
