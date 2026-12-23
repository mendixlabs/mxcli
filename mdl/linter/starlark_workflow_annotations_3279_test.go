// SPDX-License-Identifier: Apache-2.0

package linter_test

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#3279: a "no TODO notes" rule read the notes of microflows and
// domain models but no workflow's, so it passed a workflow full of them.
func TestStarlarkWorkflowAnnotations(t *testing.T) {
	cat := emptyCatalog(t)
	for _, stmt := range []string{
		`INSERT INTO modules_data (Id, Name, QualifiedName, ModuleName, Source) VALUES ('m1', 'Shop', 'Shop', 'Shop', '')`,
		`INSERT INTO workflows_data (Id, Name, QualifiedName, ModuleName, Annotation) VALUES
			('wf', 'HandleBooking', 'Shop.HandleBooking', 'Shop', 'TODO workflow note')`,
		`INSERT INTO workflow_activities_data (Id, Sequence, WorkflowId, WorkflowQualifiedName, ModuleName, Name,
			ActivityType, Annotation) VALUES
			('a1', 0, 'wf', 'Shop.HandleBooking', 'Shop', 'Start', 'StartWorkflow', ''),
			('a2', 1, 'wf', 'Shop.HandleBooking', 'Shop', 'Confirm', 'CallMicroflow', 'TODO activity note')`,
	} {
		if _, err := cat.CatalogDB().Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	ctx := linter.NewLintContext(cat, nil)

	got := runDump(t, ctx, `    return [violation(message = w.annotation) for w in workflows() if "TODO" in w.annotation] + [
        violation(message = "%s|%s" % (a.name, a.annotation)) for a in workflow_activities()]`)
	want := "TODO workflow note,Start|,Confirm|TODO activity note"
	if strings.Join(got, ",") != want {
		t.Errorf("workflow notes = %v, want %s", got, want)
	}
}
