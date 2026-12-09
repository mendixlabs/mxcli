// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"testing"
)

// ako/mxcli#2962 (mendixlabs/mxcli#2074): an `alter microflow … replace`
// whose fragment carries a note added that note again on every run — the
// replace keeps the replaced activity's notes and adds the fragment's — so a
// second run wrote a duplicate where it must write nothing. A fragment note
// that reads the same as a note already on the replaced activity is that note:
// it is not added again. The stored notes are never taken off (an `alter`
// replace keeps them), so a note the script does not mention stays.

const replaceNoteFlow = `mdl 1;
create microflow MyFirstModule.ReplaceNoteRerun ()
begin
  @annotation 'Written in Studio Pro'
  log info node 'App' 'old';
end;`

const replaceWithNote = `mdl 1;
alter microflow MyFirstModule.ReplaceNoteRerun {
  replace log node 'App' * with begin
    @annotation(text: 'Changelog', position: (-250, 270), size: (400, 80))
    log info node 'App' 'new';
  end;
};`

func TestAlterMicroflowReplace_FragmentNoteIsNotAddedTwice(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := agreeExec(t, exec, replaceNoteFlow); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	if err := agreeExec(t, exec, replaceWithNote); err != nil {
		t.Fatalf("first run: %v\n%s", err, out.String())
	}
	first := flowUnitBytes(t, exec, "ReplaceNoteRerun")
	mf := loopEditFlowOf(t, exec, "ReplaceNoteRerun")
	if n := len(notesReading(mf, "Changelog")); n != 1 {
		t.Fatalf("first run: %d notes read 'Changelog', want 1", n)
	}
	if n := len(notesReading(mf, "Written in Studio Pro")); n != 1 {
		t.Fatalf("first run: the stored note must stay, %d read its text", n)
	}

	for run := 2; run <= 3; run++ {
		if err := agreeExec(t, exec, replaceWithNote); err != nil {
			t.Fatalf("run %d: %v\n%s", run, err, out.String())
		}
		mf = loopEditFlowOf(t, exec, "ReplaceNoteRerun")
		if n := len(notesReading(mf, "Changelog")); n != 1 {
			t.Errorf("run %d: %d notes read 'Changelog', want 1:\n%s", run, n, describeFlow(t, exec, "ReplaceNoteRerun"))
		}
		if n := len(notesReading(mf, "Written in Studio Pro")); n != 1 {
			t.Errorf("run %d: %d notes read 'Written in Studio Pro', want 1", run, n)
		}
	}
	if again := flowUnitBytes(t, exec, "ReplaceNoteRerun"); !bytes.Equal(first, again) {
		t.Errorf("a re-run of the same replace must write nothing; the stored flow changed:\n%s",
			describeFlow(t, exec, "ReplaceNoteRerun"))
	}

	// Control: a fragment note with other text is still added.
	other := `mdl 1;
alter microflow MyFirstModule.ReplaceNoteRerun {
  replace log node 'App' * with begin
    @annotation 'Second note'
    log info node 'App' 'new';
  end;
};`
	if err := agreeExec(t, exec, other); err != nil {
		t.Fatalf("control: %v\n%s", err, out.String())
	}
	mf = loopEditFlowOf(t, exec, "ReplaceNoteRerun")
	if n := len(notesReading(mf, "Second note")); n != 1 {
		t.Errorf("control: a new note must be added, %d read 'Second note'", n)
	}
	if n := len(notesReading(mf, "Changelog")); n != 1 {
		t.Errorf("control: the stored 'Changelog' note must stay, %d read it", n)
	}
}
