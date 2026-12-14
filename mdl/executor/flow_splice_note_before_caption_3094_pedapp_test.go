// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3094 (mendixlabs/mxcli#2156): restating a stored flow with the
// decision's `@annotation '…'` written before its `@caption` read the note as
// a free one, so the unchanged flow was rebuilt and the note detached. With
// @caption first it was Unchanged. The order of the two must not matter.

const noteCaptionFlow = `mdl 1;
create or modify microflow MyFirstModule.NoteCaption3094 ($X: String)
begin
  log info node 'X' 'start';
  @caption 'No settings row yet?'
  @annotation 'Explains the check'
  if $X = empty then
    log info node 'X' 'empty';
  else
    log info node 'X' 'set';
  end if;
end;`

func TestCreateOrModify_NoteBeforeCaptionIsUnchanged(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := agreeExec(t, exec, noteCaptionFlow); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	swapped := strings.Replace(noteCaptionFlow,
		"  @caption 'No settings row yet?'\n  @annotation 'Explains the check'\n",
		"  @annotation 'Explains the check'\n  @caption 'No settings row yet?'\n", 1)
	if swapped == noteCaptionFlow {
		t.Fatal("swap did not apply")
	}

	// Control: the stored order itself re-runs as Unchanged.
	out.Reset()
	if err := agreeExec(t, exec, noteCaptionFlow); err != nil {
		t.Fatalf("control re-run: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Unchanged") {
		t.Fatalf("control: the stored order is not Unchanged:\n%s", out.String())
	}

	out.Reset()
	if err := agreeExec(t, exec, swapped); err != nil {
		t.Fatalf("swapped order refused: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Unchanged") {
		t.Errorf("@annotation before @caption is not Unchanged:\n%s", out.String())
	}
	if desc := describeFlow(t, exec, "NoteCaption3094"); strings.Contains(desc, "free: true") ||
		!strings.Contains(desc, "@annotation 'Explains the check'") {
		t.Errorf("want the note still attached to the decision:\n%s", desc)
	}
}

// A note that spells its own position before @caption is still describe's
// free-note form, so it reads free — and the refusal names @caption, the
// annotation that made it so, not @position, which the statement need not
// even carry (ako/mxcli#3094).
func TestCreateOrModify_PositionedNoteBeforeCaptionNamesCaption(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	const note = "  @annotation(text: 'Explains the check', position: (200, 100), size: (150, 60))\n"
	const caption = "  @caption 'No settings row yet?'\n"
	src := strings.Replace(noteCaptionFlow, caption+"  @annotation 'Explains the check'\n", caption+note, 1)
	if err := agreeExec(t, exec, src); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	swapped := strings.Replace(src, caption+note, note+caption, 1)
	const want = "is written before @caption on its statement"
	checkSays(t, exec, swapped, want)
	err := agreeExec(t, exec, swapped)
	if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "write it after @caption") {
		t.Fatalf("want the refusal to name @caption, got %v", err)
	}
}
