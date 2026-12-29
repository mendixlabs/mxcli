// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3355 (mendixlabs/mxcli#2271): a script that moves an entity and
// then uses its association under the new module name was refused by check -p
// and exec ("there is no association Other.Child_Parent"), although the script
// is valid — exec --no-check writes it and mx check reports 0 errors. Moving
// the FROM entity takes its association to the target module, and the check
// knew the moved entity but not the association that moves with it.
func TestCheckMoveEntity_AssociationFollowsItsOwner(t *testing.T) {
	setup := "mdl 1;\ncreate module ZzOther;\n" +
		"create persistent entity MyFirstModule.ZzParent ( Name: String(50) );\n" +
		"create persistent entity MyFirstModule.ZzChild ( Name: String(50) );\n" +
		"create association MyFirstModule.ZzChild_Parent from MyFirstModule.ZzChild to MyFirstModule.ZzParent;\n"
	for _, c := range []struct{ name, move, param, assoc, want string }{
		// The reported case: the FROM entity moves, the association goes with it.
		{"FROM end moves", "move entity MyFirstModule.ZzChild to ZzOther;", "$C: ZzOther.ZzChild",
			"ZzOther.ZzChild_Parent", ""},
		// The TO end moves: the association stays in the source module and now
		// points at the moved entity, so it is reached from the moved TO end.
		{"TO end moves", "move entity MyFirstModule.ZzParent to ZzOther;", "$C: ZzOther.ZzParent",
			"MyFirstModule.ZzChild_Parent", ""},
		// Control: the old name no longer exists after the FROM entity moved.
		{"old name after the move", "move entity MyFirstModule.ZzChild to ZzOther;", "$C: ZzOther.ZzChild",
			"ZzOther.ZzChild_Parentz", "there is no association ZzOther.ZzChild_Parentz"},
	} {
		t.Run(c.name, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			if err := agreeExec(t, exec, setup); err != nil {
				t.Fatalf("setup: %v", err)
			}
			src := "mdl 1;\n" + c.move + "\ncreate microflow ZzOther.ZzM (" + c.param +
				") returns Boolean as $Result\nbegin\n  retrieve $P from $C/" + c.assoc +
				";\n  declare $Result Boolean = true;\n  return $Result;\nend;"
			got := strings.Join(agreeCheck(t, exec, dir, src), "\n")
			if c.want == "" && got != "" {
				t.Fatalf("check -p must accept the moved association %s, reported:\n%s", c.assoc, got)
			}
			if c.want != "" && !strings.Contains(got, c.want) {
				t.Fatalf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
}
