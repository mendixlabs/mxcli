// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3079 (mendixlabs/mxcli#2141): `retrieve $x from $obj/Mod.Assocz`
// — a misspelt association — passed check -p as "All references valid".
// retrieveAssociationStart only reported an association its start was not an
// end of, never one that does not exist, and said nothing at all when the
// start variable's entity was not known ($currentUser).
func TestCheckRetrieveAssociation_UnknownAssociationIsRefused(t *testing.T) {
	exec, _, dir := openPedAppCopy(t)
	for _, c := range []struct{ name, params, from, assoc string }{
		{"typed start, user module", "$Acc: Administration.AccountPasswordData", "$Acc",
			"Administration.AccountPasswordData_Accountz"},
		{"typed start, System", "$U: System.User", "$U", "System.UserRolez"},
		{"$currentUser, System", "", "$currentUser", "System.UserRolez"},
		{"$currentUser, unknown module", "", "$currentUser", "Nowherez.User_Thing"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(agreeCheck(t, exec, dir, "mdl 1;\ncreate microflow MyFirstModule.ZzM ("+c.params+
				") returns Boolean as $Result\nbegin\n  retrieve $Items from "+c.from+"/"+c.assoc+
				";\n  declare $Result Boolean = true;\n  return $Result;\nend;"), "\n")
			if !strings.Contains(got, "there is no association "+c.assoc) {
				t.Fatalf("check -p must name the unknown association %s, reported:\n%s", c.assoc, got)
			}
		})
	}
}

// The controls: stored associations from a typed start and from $currentUser,
// and an association created earlier in the same script.
func TestCheckRetrieveAssociation_KnownAssociationPasses(t *testing.T) {
	exec, _, dir := openPedAppCopy(t)
	for _, c := range []struct{ name, pre, params, from, assoc string }{
		{"typed start, user module", "", "$Acc: Administration.AccountPasswordData", "$Acc",
			"Administration.AccountPasswordData_Account"},
		{"typed start, System", "", "$U: System.User", "$U", "System.UserRoles"},
		{"$currentUser, System", "", "", "$currentUser", "System.UserRoles"},
		{"association created in the script",
			"create persistent entity MyFirstModule.ZzA (N: String(10));\ncreate association MyFirstModule.ZzA_User from MyFirstModule.ZzA to System.User;\n",
			"", "$currentUser", "MyFirstModule.ZzA_User"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := agreeCheck(t, exec, dir, "mdl 1;\n"+c.pre+"create microflow MyFirstModule.ZzM ("+c.params+
				") returns Boolean as $Result\nbegin\n  retrieve $Items from "+c.from+"/"+c.assoc+
				";\n  declare $Result Boolean = true;\n  return $Result;\nend;"); len(got) != 0 {
				t.Fatalf("control must pass, check reported: %v", got)
			}
		})
	}
}
