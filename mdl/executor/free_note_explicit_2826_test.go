// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2826 (mendixlabs/mxcli#2053): whether a note written on the first
// statement came out free or attached depended on whether a layout line —
// `@position` and the like — followed it on that statement. Nothing in the
// MDL said which, so a generated script (which leaves positions to mxcli)
// attached every note it meant to be free. `free: true` states it, and
// DESCRIBE writes it on every free note.

// noteLinks is the number of note links a built flow has.
func noteLinks(fb *flowBuilder) int { return len(fb.annotationFlows) }

// storedNoteLinks is the number of note links a stored flow has.
func storedNoteLinks(oc *microflows.MicroflowObjectCollection) int {
	if oc == nil {
		return 0
	}
	return len(oc.AnnotationFlows)
}

func TestFreeNote_FreeTrueIsFreeWithoutAPosition(t *testing.T) {
	const body = `  @annotation(text: 'Free note', position: (500, 0), size: (200, 50)%s)
  log info node 'Repro' 'A';
  return;`
	// Control: the same note without `free:` is attached, as reported.
	if n := noteLinks(buildFlowFromMDL(t, strings.Replace(body, "%s", "", 1))); n != 1 {
		t.Fatalf("control: a note with no layout line after it has %d link(s), want 1 (attached)", n)
	}
	fb := buildFlowFromMDL(t, strings.Replace(body, "%s", ", free: true", 1))
	if len(fb.errors) > 0 {
		t.Fatalf("build errors: %v", fb.errors)
	}
	if n := noteLinks(fb); n != 0 {
		t.Errorf("`free: true` note has %d link(s), want 0 (free)", n)
	}
}

func TestFreeNote_FreeFalseIsAttachedDespiteAPosition(t *testing.T) {
	fb := buildFlowFromMDL(t, `  @annotation(text: 'On the log', position: (500, 0), free: false)
  @position(360, 200)
  log info node 'Repro' 'C';
  return;`)
	if n := noteLinks(fb); n != 1 {
		t.Errorf("`free: false` note has %d link(s), want 1 (attached)", n)
	}
}

// Describe writes `free: true`, and the canonical description no longer needs
// the first statement's @position to keep the note free: a copy made from it
// has the note free too.
func TestFreeNote_DescribeStatesFreeAndCopyKeepsIt(t *testing.T) {
	exec, out := describeExecutor(t)
	const name = "MyFirstModule.Note2826"
	run(t, exec, `create microflow `+name+` ($S: String)
begin
  @annotation(text: 'Free note', position: (500, 0), size: (200, 50), free: true)
  log info node 'Repro' 'A';
  return;
end;`)
	mdl := describeText(t, exec, out, "describe microflow "+name+";")
	if !strings.Contains(mdl, "free: true)") {
		t.Fatalf("description does not state the note free:\n%s", mdl)
	}
	if strings.Contains(mdl, "@position(") {
		t.Errorf("the description pins a derived @position only to keep the note free:\n%s", mdl)
	}
	copyName := name + "Copy"
	run(t, exec, strings.Replace(withoutGrant(mdl), "microflow "+name+" ", "microflow "+copyName+" ", 1))
	for _, n := range []string{name, copyName} {
		_, g := rawFlow(t, exec, "microflow", n)
		if k := storedNoteLinks(g.objects); k != 0 {
			t.Errorf("%s: the note is linked (%d annotation flow(s)), want free", n, k)
		}
	}
	// Re-executing the description changes nothing.
	run(t, exec, withoutGrant(mdl))
	if again := describeText(t, exec, out, "describe microflow "+name+";"); again != mdl {
		t.Errorf("second describe differs:\nfirst:\n%s\nsecond:\n%s", mdl, again)
	}
}
