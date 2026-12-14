// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3053 (mendixlabs/mxcli#2124): a message definition member that
// follows an association to an entity in another module was refused at exec
// ("the association … does not exist") after check passed. A cross-module
// association is stored on the FROM entity's module as a CrossAssociation,
// which lookupAssociation treated as unresolvable. The control is the same
// member over a same-module association.
func TestMessageDefinition_CrossModuleAssociation_3053(t *testing.T) {
	exec, out, dir := openPedAppCopy(t)
	const setup = `mdl 1;
create module MdOther;
create module MdMain;
create persistent entity MdMain.Order (Number: String(50));
create persistent entity MdOther.Customer (Name: String(100));
create persistent entity MdMain.Contact (Name: String(100));
create association MdMain.Order_Customer from MdMain.Order to MdOther.Customer type Reference;
create association MdMain.Order_Contact from MdMain.Order to MdMain.Contact type Reference;`
	if err := agreeExec(t, exec, setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	const md = `mdl 1;
create message definition collection MdMain.MD_%s {
  definition OrderMsg for MdMain.Order {
    Number,
    %s { Name }
  }
};`
	cases := []struct{ name, member string }{
		{"Same", "MdMain.Order_Contact/MdMain.Contact"},
		{"Cross", "MdMain.Order_Customer/MdOther.Customer"},
	}
	for _, tc := range cases {
		assertAgree(t, exec, dir, strings.Replace(strings.Replace(md, "%s", tc.name, 1), "%s", tc.member, 1), "")
		got := describeOut(t, exec, "describe message definition collection MdMain.MD_"+tc.name)
		if !strings.Contains(got, tc.member) {
			t.Errorf("%s: describe does not show the member %s:\n%s", tc.name, tc.member, got)
		}
	}
}
