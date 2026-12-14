// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

func visibleRolePage(role string) string {
	return "mdl 1;\ncreate or modify page MyFirstModule.ZzP (Title: 'P', Layout: Atlas_Core.Atlas_TopBar) {\n" +
		"  actionbutton btnA (Caption: 'Go', Action: close page, Visible: roles (" + role + "))\n};"
}

// ako/mxcli#3078 (mendixlabs/mxcli#2140): a bare role in `Visible: roles (…)`
// was never resolved by check, and exec stored it unqualified, though Mendix
// stores a by-name Module.Role reference there and only a role of the
// document's own module is valid (CE0149, MDL-GRANT04). A bare name now means
// a role of the document's module, in check and exec alike.
func TestCheckVisibleBareRole_UnknownRoleIsRefused(t *testing.T) {
	exec, _, dir := openPedAppCopy(t)
	got := strings.Join(agreeCheck(t, exec, dir, visibleRolePage("NoSuchRoleAtAll")), "\n")
	if !strings.Contains(got, "MyFirstModule.NoSuchRoleAtAll") {
		t.Fatalf("check -p must resolve the bare role against the page's module and refuse it, reported:\n%s", got)
	}
}

// The control: a bare role the page's module has passes check, and exec
// stores it qualified.
func TestCheckVisibleBareRole_OwnModuleRoleIsQualified(t *testing.T) {
	exec, out, dir := openPedAppCopy(t)
	src := visibleRolePage("User")
	if got := agreeCheck(t, exec, dir, src); len(got) != 0 {
		t.Fatalf("a bare role of the page's own module must pass, check reported: %v", got)
	}
	if err := agreeExec(t, exec, src); err != nil {
		t.Fatalf("exec: %v", err)
	}
	out.Reset()
	if err := exec.Execute(&ast.DescribeStmt{ObjectType: ast.DescribePage, Name: ast.QualifiedName{Module: "MyFirstModule", Name: "ZzP"}}); err != nil {
		t.Fatalf("describe: %v", err)
	}
	if !strings.Contains(out.String(), "roles (MyFirstModule.User)") {
		t.Fatalf("exec must store the bare role qualified with the page's module, describe printed:\n%s", out.String())
	}
}
