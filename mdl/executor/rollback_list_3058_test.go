// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3058 (mendixlabs/mxcli#2129): `rollback $Notes` on a retrieved list
// passed check and exec; mx check rejected it with CE0856 "Variable 'Notes' is
// of type List of MyFirstModule.Note, but should be of type Object." — the
// Rollback object activity takes one object, where commit and delete take a
// list too. Check and exec now refuse it and point to a loop.
package executor

import (
	"context"
	"path/filepath"
	"testing"
)

const rollback3058 = `mdl 1;
create persistent entity MyFirstModule.Log3058 (Date: DateTime, Sticky: Boolean);
create persistent entity MyFirstModule.Note3058 extends MyFirstModule.Log3058 (Text: String(200));`

func TestRollbackOfAListRefused(t *testing.T) {
	exec, out := openPedAppFixture(t)
	dir := filepath.Dir(exec.newExecContext(context.Background()).Backend.Path())
	if err := agreeExec(t, exec, rollback3058); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	const want = "rollback takes one object"
	for _, tc := range []struct{ name, src, want string }{
		{"RetrievedList", `create microflow MyFirstModule.SUB_UndoA3058 ()
begin
  retrieve $Notes from MyFirstModule.Note3058 where [Sticky = true];
  rollback $Notes;
end;`, want},
		{"ListParameter", `create microflow MyFirstModule.SUB_UndoB3058 ($Notes: list of MyFirstModule.Note3058)
begin
  rollback $Notes;
end;`, want},
		// Controls: one object, and the loop the refusal points to.
		{"FirstObject", `create microflow MyFirstModule.SUB_UndoC3058 ()
begin
  retrieve $Note from MyFirstModule.Note3058 where [Sticky = true] first;
  rollback $Note;
end;`, ""},
		{"Loop", `create microflow MyFirstModule.SUB_UndoD3058 ($Notes: list of MyFirstModule.Note3058)
begin
  loop $Note in $Notes begin
    rollback $Note;
  end loop;
end;`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertAgree(t, exec, dir, "mdl 1;\n"+tc.src, tc.want)
		})
	}
}
