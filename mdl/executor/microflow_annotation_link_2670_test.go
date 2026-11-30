// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2670 (mendixlabs/mxcli#1982): a note linked to the start event, or
// to another note, could not be stated in MDL. The first was described
// unattached with a warning; the second was dropped in silence, and the note
// at its origin was given an `id:` nothing referenced. Both are now stated with
// `link:` on the line's origin note, so describe → exec keeps the line and its
// direction.

// linkEnds lists each AnnotationFlow as "origin caption -> destination", the
// destination named by its caption, or "start" / an activity's ID.
func linkEnds(notes []*microflows.Annotation, flows []*microflows.AnnotationFlow, startID model.ID) []string {
	captions := map[model.ID]string{startID: "start"}
	for _, n := range notes {
		captions[n.ID] = n.Caption
	}
	var out []string
	for _, f := range flows {
		dest := captions[f.DestinationID]
		if dest == "" {
			dest = "activity"
		}
		out = append(out, captions[f.OriginID]+" -> "+dest)
	}
	sort.Strings(out)
	return out
}

func TestNoteLinks_RoundTrip_2670(t *testing.T) {
	tests := []struct {
		name  string
		flows []*microflows.AnnotationFlow
		want  []string
	}{
		{
			name: "note linked to the start event",
			flows: append(sharedNote2Flows(),
				&microflows.AnnotationFlow{OriginID: "note1", DestinationID: "start"}),
			want: []string{"Note1 -> start", "Note2 -> activity", "Note2 -> activity"},
		},
		{
			name: "free note linked to an attached note",
			flows: append(sharedNote2Flows(),
				&microflows.AnnotationFlow{OriginID: "note1", DestinationID: "note2"}),
			want: []string{"Note1 -> Note2", "Note2 -> activity", "Note2 -> activity"},
		},
		{
			// The report: the line was stored from the attached note to the
			// free one, so no warning reached the free note.
			name: "attached note linked to a free note (the report)",
			flows: []*microflows.AnnotationFlow{
				{OriginID: "note2", DestinationID: "a1"},
				{OriginID: "note2", DestinationID: "note1"},
			},
			want: []string{"Note2 -> Note1", "Note2 -> activity"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n1, n2 := reporterNotes()
			body := describeWithFreeNotes(t, mfWithNotes(tc.flows, n1, n2))
			if strings.Contains(body, "-- WARNING") {
				t.Errorf("a link MDL now states is still flagged:\n%s", body)
			}
			if !strings.Contains(body, "link: ") {
				t.Fatalf("no link: in the description:\n%s", body)
			}

			rebuilt := rebuildMicroflow(t, body)
			notes, flows := rebuiltNotes(rebuilt)
			if len(notes) != 2 {
				t.Fatalf("rebuilt %d notes, want 2:\n%s", len(notes), body)
			}
			if got := linkEnds(notes, flows, startOf(rebuilt)); strings.Join(got, "; ") != strings.Join(tc.want, "; ") {
				t.Errorf("lines = %v\nwant    %v\n%s", got, tc.want, body)
			}

			// Describing the rebuilt flow says the same again: a fixpoint.
			if again := describeWithFreeNotes(t, rebuilt); linkLines(again) != linkLines(body) {
				t.Errorf("second describe differs:\nfirst:\n%s\nsecond:\n%s", body, again)
			}
		})
	}
}

// The note at a line's origin is not shared by it: only a note wired to two
// activities needs an id to name it (the stray `id: n1` of the report).
func TestNoteLinks_OriginGetsNoStrayID_2670(t *testing.T) {
	n1, n2 := reporterNotes()
	body := describeWithFreeNotes(t, mfWithNotes([]*microflows.AnnotationFlow{
		{OriginID: "note2", DestinationID: "a1"},
		{OriginID: "note2", DestinationID: "note1"},
	}, n1, n2))
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, "'Note2'") && strings.Contains(line, "id: ") {
			t.Errorf("Note2 is declared with an id nothing names: %s\n%s", line, body)
		}
	}
	if !strings.Contains(body, "id: n1, text: 'Note1'") || !strings.Contains(body, "link: n1") {
		t.Errorf("want Note1 declared as n1 and Note2 linked to it:\n%s", body)
	}
}

// rebuildMicroflow builds a described body back into a microflow, as exec
// does, failing on any builder error.
func rebuildMicroflow(t *testing.T, body string) *microflows.Microflow {
	t.Helper()
	src := "create microflow M.F ()\nbegin\n" + body + "\nend;"
	prog, parseErrs := visitor.Build(src)
	if len(parseErrs) > 0 {
		t.Fatalf("DESCRIBE output does not parse: %v\n%s", parseErrs, src)
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	fb := &flowBuilder{posX: 100, posY: 100, spacing: HorizontalSpacing,
		varTypes: map[string]string{}, declaredVars: map[string]string{}}
	oc := fb.buildFlowGraph(mf.Body, nil)
	if errs := fb.GetErrors(); len(errs) > 0 {
		t.Fatalf("rebuild reported errors: %v\n%s", errs, body)
	}
	return &microflows.Microflow{ObjectCollection: oc}
}

func rebuiltNotes(mf *microflows.Microflow) ([]*microflows.Annotation, []*microflows.AnnotationFlow) {
	var notes []*microflows.Annotation
	for _, o := range mf.ObjectCollection.Objects {
		if a, ok := o.(*microflows.Annotation); ok {
			notes = append(notes, a)
		}
	}
	return notes, mf.ObjectCollection.AnnotationFlows
}

func startOf(mf *microflows.Microflow) model.ID {
	for _, o := range mf.ObjectCollection.Objects {
		if s, ok := o.(*microflows.StartEvent); ok {
			return s.ID
		}
	}
	return ""
}

// linkLines keeps the description's @annotation lines without geometry, which
// the rebuild may place differently for a note it positions itself.
func linkLines(body string) string {
	var out []string
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "@annotation") {
			continue
		}
		if i := strings.Index(l, ", position:"); i >= 0 {
			rest := l[i:]
			if j := strings.Index(rest, ", link:"); j >= 0 {
				l = l[:i] + rest[j:]
			} else {
				l = l[:i] + ")"
			}
		}
		out = append(out, l)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}
