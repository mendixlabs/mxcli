// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3356 (mendixlabs/mxcli#2272): what a view entity's OQL names had no
// edge in the catalog, so `refs`, `impact` and the drop-in-use check (MDL108)
// missed it. Dropping an association the OQL navigates passed check, exec
// applied it, and mx check then reported CE0174 "Cannot resolve association"
// on the view entity.
func TestCheckDrop_UsedOnlyInViewEntityOQL(t *testing.T) {
	setup := "mdl 1;\n" +
		"create persistent entity MyFirstModule.ZzParent ( Name: String(50), IsClean: Boolean DEFAULT false );\n" +
		"create persistent entity MyFirstModule.ZzChild ( Name: String(50) );\n" +
		"create persistent entity MyFirstModule.ZzSpare ( Name: String(50) );\n" +
		"create association MyFirstModule.ZzChild_Parent from MyFirstModule.ZzChild to MyFirstModule.ZzParent;\n" +
		"create association MyFirstModule.ZzSpare_Parent from MyFirstModule.ZzSpare to MyFirstModule.ZzParent;\n" +
		"create view entity MyFirstModule.ZzVW_Child ( Name: String(50) ) as (\n" +
		"  select c.Name as Name\n  from MyFirstModule.ZzChild as c\n" +
		"  where c/MyFirstModule.ZzChild_Parent/MyFirstModule.ZzParent/IsClean = false\n);\n"
	for _, c := range []struct{ name, drop, want string }{
		{"association the OQL navigates", "drop association MyFirstModule.ZzChild_Parent;", "MyFirstModule.ZzVW_Child"},
		{"attribute at the end of the OQL path", "alter entity MyFirstModule.ZzParent drop attribute IsClean;", "MyFirstModule.ZzVW_Child"},
		{"attribute through an alias", "alter entity MyFirstModule.ZzChild drop attribute Name;", "MyFirstModule.ZzVW_Child"},
		{"entity the OQL selects from", "drop entity MyFirstModule.ZzChild;", "MyFirstModule.ZzVW_Child"},
		// Control: an association no view uses.
		{"control: an unused association", "drop association MyFirstModule.ZzSpare_Parent;", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			exec, _, _ := openPedAppCopy(t)
			if err := agreeExec(t, exec, setup); err != nil {
				t.Fatalf("setup: %v", err)
			}
			var lines []string
			for _, v := range exec.CheckDroppedMemberReferences(mustBuild(t, "mdl 1;\n"+c.drop)) {
				lines = append(lines, v.RuleID+": "+v.Message)
			}
			got := strings.Join(lines, "\n")
			if c.want == "" {
				if strings.Contains(got, "MDL108") {
					t.Fatalf("control must pass, reported:\n%s", got)
				}
				return
			}
			if !strings.Contains(got, "MDL108") || !strings.Contains(got, c.want) {
				t.Fatalf("check -p must refuse the drop naming %s (MDL108), reported:\n%s", c.want, got)
			}
		})
	}
}
