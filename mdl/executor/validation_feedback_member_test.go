// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"
	"testing"
)

// check-gap f25: `validation feedback $I/Nope` on a member the entity does not
// have passed check -p, check -p --references and exec, and mxbuild then
// failed the build. Measured on MxBuild 11.16.1, one project per case
// (Sp.Item extends Sp.Base, which stores createdDate):
//
//	validation feedback $I/Nope          CE1613 "The selected attribute 'Sp.Item.Nope' no longer exists."
//	validation feedback $I/name          CE1613 (the attribute is Name: matching is case-sensitive)
//	validation feedback $I/createdDate   CE1613 on an entity whose root does not store it
//	own attribute, inherited attribute, bare association,
//	createdDate where the root stores it                     clean
//
// The builder resolved the bare name and, finding nothing, wrote
// `<entity>.<name>` anyway. It now asks flowMemberVerdict first, as a list
// operation does (#1646), and check --references asks the same question.
const feedbackMemberHead = `mdl 1;
create module F25;
create persistent entity F25.Base (Code: String(50), createdDate: AutoCreatedDate);
create persistent entity F25.Item extends F25.Base (Name: String(100), Qty: Integer);
create persistent entity F25.Other (Label: String(50));
create persistent entity F25.Plain (Title: String(50));
create association F25.Item_Other from F25.Item to F25.Other;
`

const feedbackMemberFlow = `create or modify microflow F25.F ($I: F25.Item, $P: F25.Plain) returns Boolean
begin
  %s
  return true;
end;
`

func TestValidationFeedbackMissingMember_Refused(t *testing.T) {
	cases := []struct{ stmt, want string }{
		{"validation feedback $I/Nope message 'x';", `validation feedback $I/Nope: F25.Item has no member "Nope"`},
		{"validation feedback $I/name message 'x';", `validation feedback $I/name: F25.Item has no member "name"`},
		{"validation feedback $P/createdDate message 'x';", `validation feedback $P/createdDate: F25.Plain has no member "createdDate"`},
	}
	for _, c := range cases {
		t.Run(c.stmt, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			assertAgree(t, exec, dir, feedbackMemberHead+fmt.Sprintf(feedbackMemberFlow, c.stmt), c.want)
		})
	}
}

func TestValidationFeedbackMember_ControlsAccepted(t *testing.T) {
	stmts := []string{
		"validation feedback $I/Name message 'x';",
		"validation feedback $I/Code message 'x';",
		"validation feedback $I/Item_Other message 'x';",
		"validation feedback $I/F25.Item_Other message 'x';",
		"validation feedback $I/createdDate message 'x';",
	}
	for _, stmt := range stmts {
		t.Run(stmt, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			assertAgree(t, exec, dir, feedbackMemberHead+fmt.Sprintf(feedbackMemberFlow, stmt), "")
		})
	}
}

// One message from both: an exec that skipped the preflight says what check says.
func TestValidationFeedbackMissingMember_ExecSaysWhatCheckSays(t *testing.T) {
	exec, _, dir := openPedAppCopy(t)
	src := feedbackMemberHead + fmt.Sprintf(feedbackMemberFlow, "validation feedback $I/Nam message 'x';")
	checkSays := strings.Join(agreeCheck(t, exec, dir, src), "\n")
	err := agreeExec(t, exec, src)
	if err == nil {
		t.Fatal("exec accepted validation feedback on a missing member")
	}
	const msg = `validation feedback $I/Nam: F25.Item has no member "Nam"`
	if !strings.Contains(checkSays, msg) || !strings.Contains(err.Error(), msg) {
		t.Errorf("check and exec must both say %q\ncheck: %s\nexec: %v", msg, checkSays, err)
	}
}
