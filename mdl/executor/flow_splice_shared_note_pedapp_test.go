// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3313 (upstream mendixlabs/mxcli#2254): one note wired to two
// activities blocked every note change on them. `create or modify` refused
// both adding a second note beside the shared one and rewording the shared
// note with MDL-V1-REBUILD, although neither changes what the note is attached
// to: the shared note can stay as stored (its $ID and both lines), with the new
// note added, or its caption set in place.

const sharedNoteFlow = `mdl 1;
create or modify microflow MyFirstModule.SharedNote ($S: String)
begin
  @annotation(id: n1, text: 'Shared note')
  log info node 'X' 'one';
  @annotation(id: n1)
  log info node 'X' 'two';
end;`

// sharedNoteState is each note's caption -> its $ID and the log messages of
// the activities it is attached to, sorted.
type sharedNoteState map[string]struct {
	id      model.ID
	targets []string
}

func sharedNotes(t *testing.T, exec *Executor) sharedNoteState {
	t.Helper()
	mf := loopEditFlowOf(t, exec, "SharedNote")
	notes := map[model.ID]string{}
	logs := map[model.ID]string{}
	for _, obj := range mf.ObjectCollection.Objects {
		switch o := obj.(type) {
		case *microflows.Annotation:
			notes[o.ID] = o.Caption
		case *microflows.ActionActivity:
			if l, ok := o.Action.(*microflows.LogMessageAction); ok && l.MessageTemplate != nil {
				for _, msg := range l.MessageTemplate.Translations {
					logs[o.ID] = strings.Trim(msg, "'")
				}
			}
		}
	}
	out := sharedNoteState{}
	for id, caption := range notes {
		var targets []string
		for _, af := range mf.ObjectCollection.AnnotationFlows {
			switch id {
			case af.OriginID:
				targets = append(targets, logs[af.DestinationID])
			case af.DestinationID:
				targets = append(targets, logs[af.OriginID])
			}
		}
		sort.Strings(targets)
		out[caption] = struct {
			id      model.ID
			targets []string
		}{id, targets}
	}
	return out
}

func TestCreateOrModify_SharedNoteChanges(t *testing.T) {
	setup := func(t *testing.T) (*Executor, string, model.ID) {
		t.Helper()
		exec, out, _ := openPedAppCopy(t)
		if err := agreeExec(t, exec, sharedNoteFlow); err != nil {
			t.Fatalf("setup: %v\n%s", err, out.String())
		}
		described := describeFlow(t, exec, "SharedNote")
		if !strings.Contains(described, "@annotation(id: n1)") {
			t.Fatalf("setup: the note is not described as shared:\n%s", described)
		}
		return exec, described, sharedNotes(t, exec)["Shared note"].id
	}

	t.Run("a note added beside the shared one", func(t *testing.T) {
		exec, described, shared := setup(t)
		edited := strings.Replace(described, "  log node 'X' 'one';", "  @annotation 'Second note'\n  log node 'X' 'one';", 1)
		if edited == described {
			t.Fatalf("setup: no first activity in\n%s", described)
		}
		if err := agreeExec(t, exec, edited); err != nil {
			t.Fatalf("adding a note beside a shared one: %v", err)
		}
		got := sharedNotes(t, exec)
		if s := got["Shared note"]; s.id != shared || strings.Join(s.targets, ",") != "one,two" {
			t.Errorf("shared note %s on %v, want %s kept on one,two", s.id, s.targets, shared)
		}
		if s := got["Second note"]; strings.Join(s.targets, ",") != "one" {
			t.Errorf("second note on %v, want on one", s.targets)
		}
		if len(got) != 2 {
			t.Errorf("notes %v, want two", got)
		}
		// The new note is stacked after the kept one, not drawn on top of
		// it, so describe gives back the statement as written.
		if after := describeFlow(t, exec, "SharedNote"); after != edited {
			t.Errorf("describe after the change:\n%s\nwant:\n%s", after, edited)
		}
	})

	t.Run("the shared note reworded", func(t *testing.T) {
		exec, described, shared := setup(t)
		edited := strings.Replace(described, "text: 'Shared note'", "text: 'Shared note, reworded'", 1)
		if err := agreeExec(t, exec, edited); err != nil {
			t.Fatalf("rewording a shared note: %v", err)
		}
		got := sharedNotes(t, exec)
		if s := got["Shared note, reworded"]; s.id != shared || strings.Join(s.targets, ",") != "one,two" {
			t.Errorf("reworded note %s on %v, want %s kept on one,two", s.id, s.targets, shared)
		}
		if len(got) != 1 {
			t.Errorf("notes %v, want one", got)
		}
		// Re-running the statement writes the same flow.
		if err := agreeExec(t, exec, edited); err != nil {
			t.Fatalf("re-running: %v", err)
		}
		if again := sharedNotes(t, exec); again["Shared note, reworded"].id != shared || len(again) != 1 {
			t.Errorf("after a re-run: %v", again)
		}
	})

	// Control: taking the shared note off one activity would change the
	// other one too, and is still refused.
	t.Run("control: the shared note taken off one activity", func(t *testing.T) {
		exec, described, _ := setup(t)
		edited := strings.Replace(described, "  @annotation(id: n1)\n", "", 1)
		if edited == described {
			t.Fatalf("setup: no second mention in\n%s", described)
		}
		err := agreeExec(t, exec, edited)
		if err == nil || !strings.Contains(err.Error(), "shared") {
			t.Errorf("got %v, want a refusal naming the shared note", err)
		}
	})
}
