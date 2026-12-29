// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mfmutator"
)

// sharedNotePair finds, in a run with fewer declared statements than stored
// ones where a stored one carries a shared note, the stored statement a
// declared one restates: drawn at the same stated position, equal but for
// its notes and layout, or else the one stored statement of its kind. ok is
// false when there is no such run or no pair to tell apart from the default
// (the first declared replacing the first stored).
//
// Without it a `create or modify` that drops the first of two activities
// sharing a note paired the dropped one with the declared survivor, and
// refused to drop the survivor (ako/mxcli#3358).
func sharedNotePair(ins, del []ast.MicroflowStatement) (int, int, bool) {
	if len(ins) == 0 || len(ins) >= len(del) {
		return 0, 0, false
	}
	shared := false
	for _, st := range del {
		for _, n := range statementNotes(st) {
			shared = shared || n.Label != ""
		}
	}
	if !shared {
		return 0, 0, false
	}
	pick := func(match func(d, st ast.MicroflowStatement) bool) (int, int, bool) {
		for i, d := range ins {
			found, at := 0, -1
			for j, st := range del {
				if match(d, st) {
					found++
					at = j
				}
			}
			if found == 1 {
				return i, at, true
			}
		}
		return 0, 0, false
	}
	samePosition := func(d, st ast.MicroflowStatement) bool {
		da, sa := statementAnnotations(d), statementAnnotations(st)
		return da != nil && sa != nil && da.Position != nil && sa.Position != nil && *da.Position == *sa.Position
	}
	sameButNotes := func(d, st ast.MicroflowStatement) bool {
		strip := func(a *ast.ActivityAnnotations) { a.Notes = nil }
		return statementKind(d) == statementKind(st) &&
			sameIgnoringLayout(withAnnotations(d, strip), withAnnotations(st, strip))
	}
	sameKind := func(d, st ast.MicroflowStatement) bool { return statementKind(d) == statementKind(st) }
	for _, m := range []func(d, st ast.MicroflowStatement) bool{samePosition, sameButNotes, sameKind} {
		if i, j, ok := pick(m); ok {
			if i == 0 && j == 0 {
				return 0, 0, false // the default pairing already
			}
			return i, j, true
		}
	}
	return 0, 0, false
}

// keepSharedNotesOfDropped returns del[j], the stored statement the declared d
// restates, with each mention of a shared note that a dropped statement of the
// run carries in full replaced by that full note — under the label d gives it
// — when d states that note. Its label is then kept: the drop leaves the note,
// and the stored note stays on del[j] as it is (describe prints the note in
// full on the activity that is left, which is what d restates).
func (pd *patchDiff) keepSharedNotesOfDropped(d ast.MicroflowStatement, del []ast.MicroflowStatement, j int) ast.MicroflowStatement {
	defs := map[string]ast.MicroflowAnnotation{}
	for k, st := range del {
		if k == j {
			continue
		}
		for _, n := range statementNotes(st) {
			if n.Label != "" && n.Text != "" {
				defs[n.Label] = n
			}
		}
	}
	stays := del[j]
	if len(defs) == 0 {
		return stays
	}
	declared := statementNotes(d)
	return withAnnotations(stays, func(a *ast.ActivityAnnotations) {
		notes := append([]ast.MicroflowAnnotation(nil), a.Notes...)
		for k, n := range notes {
			def, ok := defs[n.Label]
			if !ok || n.Text != "" {
				continue
			}
			for _, dn := range declared {
				if dn.Text != def.Text {
					continue
				}
				full := def
				full.Label = dn.Label
				notes[k] = full
				if pd.keptShared == nil {
					pd.keptShared = map[string]bool{}
				}
				pd.keptShared[n.Label] = true
				break
			}
		}
		a.Notes = notes
	})
}

// droppedSharedNotes refuses a drop that would take a shared note off the
// activities it is shared with: one no declared statement keeps
// (keepSharedNotesOfDropped), or one beside notes of the activity's own,
// which go out with it and cannot be removed apart from it.
func (pd *patchDiff) droppedSharedNotes(st ast.MicroflowStatement, c mfmutator.Candidate, notes []ast.MicroflowAnnotation) error {
	if pd.allKept(notes) {
		return nil
	}
	for _, n := range notes {
		if n.Label == "" {
			continue
		}
		return &notSpliceable{
			reason: fmt.Sprintf("the %s dropped at (%d, %d) carries an annotation shared with another activity (id: %s), "+
				"which dropping it would take from that activity too", statementKind(st),
				c.Object.GetPosition().X, c.Object.GetPosition().Y, n.Label),
			sharedNoteDrop: true, sharedNote: n.Text,
		}
	}
	return nil
}

// allKept reports notes that are all shared ones a declared statement keeps.
func (pd *patchDiff) allKept(notes []ast.MicroflowAnnotation) bool {
	if len(notes) == 0 {
		return false
	}
	for _, n := range notes {
		if n.Label == "" || !pd.keptShared[n.Label] {
			return false
		}
	}
	return true
}

// sharedNoteDropAdvice is the alter route for a drop refused because of a
// shared note: alter's drop leaves the note on the activities it is shared
// with, and `@annotation(existing: …)` attaches it to a replacement.
func sharedNoteDropAdvice(kind, name, text string) string {
	note := "'<note text>'"
	if text != "" {
		note = "'" + strings.ReplaceAll(text, "'", "''") + "'"
	}
	return fmt.Sprintf("`alter %s %s { drop …; }` takes the activity out and leaves the note on the activities it is "+
		"shared with; to keep it on a replaced activity, write `@annotation(existing: %s)` in the replacement", kind, name, note)
}
