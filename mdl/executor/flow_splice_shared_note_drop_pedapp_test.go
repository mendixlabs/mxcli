// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3358 (upstream mendixlabs/mxcli#2274): dropping one of two
// activities that share a note, with `create or modify` stating the note on the
// one that stays, was refused with MDL-V1-REBUILD. The refusal named the
// activity that stays ("the Declare dropped at (400, 200)": the diff had paired
// the dropped call with the remaining declare) and said `alter` could not make
// the change either, while `alter … drop` + `@annotation(existing: …)` did. The
// note can stay as stored, on the activity that keeps it.

// noteLine is the full mention of the shared note, `@annotation(id: n1, …)`.
var noteLine = regexp.MustCompile(`(?m)^  @annotation\(id: n1, text: 'Shared note'[^\n]*\)\n`)

// sharedNoteDrawnFlow is sharedNoteFlow drawn by hand, as in the report:
// every activity at a stated position, so a rebuild would lose the drawing and
// the change has to be spliced.
const sharedNoteDrawnFlow = `mdl 1;
create or modify microflow MyFirstModule.SharedNote ($S: String)
begin
  @start(40, 200)
  @position(200, 200)
  @annotation(id: n1, text: 'Shared note', position: (300, 80), size: (200, 50))
  log info node 'X' 'one';
  @position(400, 200)
  @annotation(id: n1)
  log info node 'X' 'two';
  @position(600, 200)
  return;
end;`

func TestCreateOrModify_DropActivitySharingANote(t *testing.T) {
	setup := func(t *testing.T) (*Executor, string, string, model.ID) {
		t.Helper()
		exec, out, _ := openPedAppCopy(t)
		if err := agreeExec(t, exec, sharedNoteDrawnFlow); err != nil {
			t.Fatalf("setup: %v\n%s", err, out.String())
		}
		described := describeFlow(t, exec, "SharedNote")
		full := noteLine.FindString(described)
		if full == "" || !strings.Contains(described, "  @annotation(id: n1)\n") {
			t.Fatalf("setup: the note is not described as shared:\n%s", described)
		}
		return exec, described, full, sharedNotes(t, exec)["Shared note"].id
	}
	// dropFirst takes out the first activity (with the note's full mention)
	// and states the note in full on the second, as describe prints a note on
	// one activity — with or without its id.
	dropFirst := func(t *testing.T, described, full string, keepID bool) string {
		t.Helper()
		lines := strings.Split(described, "\n")
		var out []string
		for i := 0; i < len(lines); i++ {
			l := lines[i]
			switch {
			case l+"\n" == full:
				// the full mention, then the first activity's lines up to its statement
				for i++; i < len(lines) && !strings.Contains(lines[i], "'one'"); i++ {
				}
				// and the first activity's @position, printed before its note
				for len(out) > 0 && strings.HasPrefix(strings.TrimSpace(out[len(out)-1]), "@position") {
					out = out[:len(out)-1]
				}
			case l == "  @annotation(id: n1)":
				n := strings.TrimSuffix(full, "\n")
				if !keepID {
					n = strings.Replace(n, "id: n1, ", "", 1)
				}
				out = append(out, n)
			default:
				out = append(out, l)
			}
		}
		return strings.Join(out, "\n")
	}
	for _, c := range []struct {
		name   string
		keepID bool
		reword bool
	}{
		{"the first activity dropped, the note stated with its id", true, false},
		{"the first activity dropped, the note stated without an id", false, false},
		{"the first activity dropped and the second changed", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			exec, described, full, shared := setup(t)
			edited := dropFirst(t, described, full, c.keepID)
			if c.reword {
				edited = strings.Replace(edited, "'two'", "'three'", 1)
			}
			if strings.Contains(edited, "'one'") || !strings.Contains(edited, "text: 'Shared note'") {
				t.Fatalf("setup: edit failed:\n%s\nfrom:\n%s", edited, described)
			}
			if err := agreeExec(t, exec, edited); err != nil {
				t.Fatalf("dropping an activity that shares a note: %v\n%s", err, edited)
			}
			want := "two"
			if c.reword {
				want = "three"
			}
			got := sharedNotes(t, exec)
			if s := got["Shared note"]; s.id != shared || strings.Join(s.targets, ",") != want {
				t.Errorf("note %s on %v, want %s kept on %s", s.id, s.targets, shared, want)
			}
			if len(got) != 1 {
				t.Errorf("notes %v, want one", got)
			}
			if err := agreeExec(t, exec, edited); err != nil {
				t.Fatalf("re-running: %v", err)
			}
		})
	}

	// Control: dropping the first activity without stating the note on the
	// second takes the note off the second as well, and is still refused —
	// naming the activity that is dropped, not the one that stays.
	t.Run("control: the note not stated on the activity that stays", func(t *testing.T) {
		exec, described, full, _ := setup(t)
		edited := dropFirst(t, described, full, true)
		edited = noteLine.ReplaceAllString(edited, "")
		err := agreeExec(t, exec, edited)
		if err == nil || !strings.Contains(err.Error(), "shared") {
			t.Fatalf("got %v, want a refusal naming the shared note", err)
		}
		if strings.Contains(err.Error(), "runs the same splice") {
			t.Errorf("the refusal must not say alter cannot make the change: %v", err)
		}
	})
}
