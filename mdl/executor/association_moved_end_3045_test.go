// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3045 (mendixlabs/mxcli#2117): `create or modify association` with
// a different FROM entity reported "already in sync" and changed nothing —
// describe still showed the old FROM entity. The ends of a stored association
// are not something create or modify changes in place (the association's
// GUID is the database's identity, and moving an end moves its column or
// join table), so a statement that names other ends is refused, in check and
// exec alike, pointing to drop + create.
package executor

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

const assoc3045 = `mdl 1;
create persistent entity MyFirstModule.Task3045 (Description: String(200));
create persistent entity MyFirstModule.SimpleTask3045 extends MyFirstModule.Task3045 (Note: String(200));
create persistent entity MyFirstModule.Target3045 (Name: String(100));
create persistent entity MyFirstModule.Other3045 (Name: String(100));
create association MyFirstModule.task_target3045
from MyFirstModule.Task3045 to MyFirstModule.Target3045
on delete cascade;`

func TestCreateOrModifyAssociationRefusesMovedEnds(t *testing.T) {
	exec, out := openPedAppFixture(t)
	dir := filepath.Dir(exec.newExecContext(context.Background()).Backend.Path())
	if err := agreeExec(t, exec, assoc3045); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, tc := range []struct{ name, from, to string }{
		{"FROM moved", "MyFirstModule.SimpleTask3045", "MyFirstModule.Target3045"},
		{"TO moved", "MyFirstModule.Task3045", "MyFirstModule.Other3045"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertAgree(t, exec, dir, "mdl 1;\ncreate or modify association MyFirstModule.task_target3045\nfrom "+
				tc.from+" to "+tc.to+"\non delete cascade;", "drop association")
			d := describeOut(t, exec, "describe association MyFirstModule.task_target3045;")
			if !strings.Contains(d, "from MyFirstModule.Task3045 to MyFirstModule.Target3045") {
				t.Errorf("the refused statement changed the association:\n%s", d)
			}
		})
	}
	// The control: the same ends, a different delete behaviour, is applied.
	assertAgree(t, exec, dir, "mdl 1;\ncreate or modify association MyFirstModule.task_target3045\n"+
		"from MyFirstModule.Task3045 to MyFirstModule.Target3045\non delete restrict;", "")
}

// Drop + create in one script is the way to move an end: check must not
// refuse the create that follows the drop.
func TestMovedAssociationEndsAfterDropIsAccepted(t *testing.T) {
	exec, out := openPedAppFixture(t)
	dir := filepath.Dir(exec.newExecContext(context.Background()).Backend.Path())
	if err := agreeExec(t, exec, assoc3045); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	assertAgree(t, exec, dir, "mdl 1;\ndrop association MyFirstModule.task_target3045;\n"+
		"create or modify association MyFirstModule.task_target3045\nfrom MyFirstModule.SimpleTask3045 to MyFirstModule.Target3045\non delete cascade;", "")
	if d := describeOut(t, exec, "describe association MyFirstModule.task_target3045;"); !strings.Contains(d, "from MyFirstModule.SimpleTask3045") {
		t.Errorf("drop + create did not move the association:\n%s", d)
	}
}
