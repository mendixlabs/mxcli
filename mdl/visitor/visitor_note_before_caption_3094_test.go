// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3094 (mendixlabs/mxcli#2156): `@annotation 'text'` written before a
// decision's `@caption` read as a free note on the canvas, so an unchanged flow
// was rebuilt and the note detached from the `if`. Describe never printed a
// free note in that form — a free note always spells its `position:` — so the
// bare note is attached whichever of @caption, @color or @excluded comes first.
func TestNoteBeforeCaptionStaysAttached(t *testing.T) {
	for _, order := range []struct{ name, lines string }{
		{"caption first", "@caption 'No row?'\n  @annotation 'Explains the check'"},
		{"annotation first", "@annotation 'Explains the check'\n  @caption 'No row?'"},
		{"annotation before color", "@annotation 'Explains the check'\n  @color Green"},
		{"annotation before excluded", "@annotation 'Explains the check'\n  @excluded"},
	} {
		t.Run(order.name, func(t *testing.T) {
			ann := firstStatementAnnotations(t, `create microflow M.F ()
begin
  `+order.lines+`
  if 1 = 1 then log info node 'X' 'a'; end if;
end;`)
			if len(ann.FreeNotes) != 0 || len(ann.Notes) != 1 || ann.Notes[0].Text != "Explains the check" {
				t.Errorf("free %#v, attached %#v: want the note attached", ann.FreeNotes, ann.Notes)
			}
		})
	}

	// Controls: before @position the note is free (where pre-#2826 describe
	// printed one), and so is describe's own free-note form before @caption
	// (a derived layout prints no @position) — both name what made them free.
	for _, c := range []struct{ name, lines, by string }{
		{"before position", "@annotation 'Explains the check'\n  @position(100, 100)", "@position"},
		{"positioned before caption", "@annotation(text: 'Explains the check', position: (10, 10))\n  @caption 'No row?'", "@caption"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ann := firstStatementAnnotations(t, `create microflow M.F ()
begin
  `+c.lines+`
  if 1 = 1 then log info node 'X' 'a'; end if;
end;`)
			if len(ann.FreeNotes) != 1 || len(ann.Notes) != 0 {
				t.Fatalf("free %#v, attached %#v: want the note free", ann.FreeNotes, ann.Notes)
			}
			if got := ann.FreeNotes[0].FreeBefore; got != c.by {
				t.Errorf("FreeBefore = %q, want %q", got, c.by)
			}
		})
	}
}

func firstStatementAnnotations(t *testing.T, src string) *ast.ActivityAnnotations {
	t.Helper()
	prog, errs := Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	ann := ast.StatementAnnotations(mf.Body[0])
	if ann == nil {
		t.Fatal("no annotations")
	}
	return ann
}
