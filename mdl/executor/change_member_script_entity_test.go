// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"
	"testing"
)

// A `change` or `create` member that an entity the SCRIPT declares does not
// have passed check -p --references: checkMembers asked only the project, and
// an entity the project does not have yet resolved to memberUnknown, which is
// silent. mxbuild then rejected the build. Measured on MxBuild 11.16.1, one
// project per case (Sp.Item extends Sp.Base, Sp.Item_Other to Sp.Other, all
// declared by the script):
//
//	change $I (Nope = 1)              CE1613 "The selected attribute 'Sp.Item.Nope' no longer exists."
//	$n = create Sp.Item (Nope = 1)    CE1613
//	change $I (name = 'a')            CE1613 (the attribute is Name: case-sensitive)
//	change $I (Code = 'a')            clean (inherited from Sp.Base)
//	change $I (Item_Other = $O)       clean (an association by its bare name)
//
// The script's declarations now answer what the project cannot, through the
// member walk expressions already use (scriptMemberModel).
const scriptEntityMemberHead = `mdl 1;
create module SEM;
create persistent entity SEM.Base (Code: String(50));
create persistent entity SEM.Item extends SEM.Base (Name: String(100), Qty: Integer);
create persistent entity SEM.Other (Label: String(50));
create association SEM.Item_Other from SEM.Item to SEM.Other;
`

const scriptEntityMemberFlow = `create microflow SEM.F ($I: SEM.Item, $O: SEM.Other)
begin
  %s
end;
`

func TestChangeMemberOnScriptEntity_Reported(t *testing.T) {
	cases := []struct{ stmt, want string }{
		{"change $I (Nope = 1);", `SEM.Item has no member "Nope" (in change $I)`},
		{"$n = create SEM.Item (Nope = 1);", `SEM.Item has no member "Nope" (in create SEM.Item)`},
		{"change $I (name = 'a');", `SEM.Item has no member "name" (in change $I)`},
		{"change $O (Code = 'a');", `SEM.Other has no member "Code" (in change $O)`},
	}
	for _, c := range cases {
		t.Run(c.stmt, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			got := strings.Join(agreeCheck(t, exec, dir, scriptEntityMemberHead+fmt.Sprintf(scriptEntityMemberFlow, c.stmt)), "\n")
			if !strings.Contains(got, c.want) {
				t.Errorf("check -p --references must report %q, reported:\n%s", c.want, got)
			}
		})
	}
}

func TestChangeMemberOnScriptEntity_ControlsAccepted(t *testing.T) {
	stmts := []string{
		"change $I (Name = 'a');",
		"change $I (Code = 'a');",
		"change $I (Item_Other = $O);",
		"$n = create SEM.Item (Name = 'a', Qty = 1, Code = 'b');",
	}
	for _, stmt := range stmts {
		t.Run(stmt, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			if got := agreeCheck(t, exec, dir, scriptEntityMemberHead+fmt.Sprintf(scriptEntityMemberFlow, stmt)); len(got) != 0 {
				t.Errorf("control must pass check -p --references, reported:\n%s", strings.Join(got, "\n"))
			}
		})
	}
	// An attribute a later `alter entity` adds is the script's too.
	t.Run("added by alter", func(t *testing.T) {
		exec, _, dir := openPedAppCopy(t)
		src := scriptEntityMemberHead + "alter entity SEM.Item add attribute Extra: String(20);\n" +
			fmt.Sprintf(scriptEntityMemberFlow, "change $I (Extra = 'x');")
		if got := agreeCheck(t, exec, dir, src); len(got) != 0 {
			t.Errorf("an added attribute must pass, reported:\n%s", strings.Join(got, "\n"))
		}
	})
}
