// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3187 (upstream mendixlabs/mxcli#2217): `rename entity` reported
// success and left the entity's name inside every XPath path that walked to it —
// `[M.Order_Customer/M.Customer/Name = 'Acme']` kept `M.Customer`, and mx check
// reported CE1613 "The selected entity 'M.Customer' no longer exists." at the
// retrieve. The reference sweep replaces whole strings only; ako/mxcli#3056 added
// the token-wise pass for `rename association`, and the entity rename never ran it.
const rename3187 = `mdl 1;
create module R3187;
create module role R3187.User;
create persistent entity R3187.Customer (Name: String(100));
create persistent entity R3187.CustomerNote (Text: String(100));
create persistent entity R3187.Order (Number: Integer);
create association R3187.Order_Customer from R3187.Order to R3187.Customer type Reference;
grant R3187.User on R3187.Order (read *) where '[R3187.Order_Customer/R3187.Customer/Name != empty]';
create microflow R3187.SUB_Orders_ForAcme () returns Boolean
begin
  retrieve $Orders from R3187.Order
    where R3187.Order_Customer/R3187.Customer/Name = 'Acme';
  declare $Label String = 'R3187.Customer';
  declare $Any Boolean = $Orders != empty;
  return $Any;
end;
`

func TestRenameEntityRewritesXPathPaths_3187(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := afRun(t, exec, rename3187); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := afRun(t, exec, "rename entity R3187.Customer to Client;"); err != nil {
		t.Fatalf("rename: %v\n%s", err, out.String())
	}

	mf := describeOut(t, exec, "describe microflow R3187.SUB_Orders_ForAcme")
	if !strings.Contains(mf, "R3187.Order_Customer/R3187.Client/Name = 'Acme'") {
		t.Errorf("retrieve XPath not rewritten:\n%s", mf)
	}
	if strings.Contains(mf, "/R3187.Customer/") {
		t.Errorf("retrieve XPath still names the old entity:\n%s", mf)
	}
	// A string literal that spells the name is the author's text, and the
	// association whose name merely contains the entity's is a different name.
	if !strings.Contains(mf, "'R3187.Customer'") {
		t.Errorf("string literal changed by the rename:\n%s", mf)
	}
	access := describeOut(t, exec, "describe entity R3187.Order")
	if !strings.Contains(access, "[R3187.Order_Customer/R3187.Client/Name != empty]") {
		t.Errorf("access-rule XPath not rewritten:\n%s", access)
	}
	if describeOut(t, exec, "describe entity R3187.CustomerNote") == "" {
		t.Errorf("a longer entity name starting with the old one was lost")
	}
}
