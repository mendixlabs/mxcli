// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3056 (mendixlabs/mxcli#2127): `rename association` reported success
// and left every use inside an XPath constraint and an expression on the old
// name — mx check CE1613 "The selected association 'M.Order_Customer' no longer
// exists." at the retrieve and the end event. RenameReferences replaces a
// string only when the whole string is the name (or starts with "name."); an
// XPath or an expression holds the name as one token among others.
//
// Studio Pro rewrites these uses. So does mxcli now, token-wise: a string
// literal that happens to spell the name, and free text such as documentation,
// are left alone.
const rename3056 = `mdl 1;
create module R3056;
create module role R3056.User;
create persistent entity R3056.Customer (Name: String(100));
create persistent entity R3056.Order (Title: String(100));
create association R3056.Order_Customer from R3056.Order to R3056.Customer type Reference;
create association R3056.Order_CustomerExtra from R3056.Order to R3056.Customer type Reference;
grant R3056.User on R3056.Order (read *) where '[R3056.Order_Customer/R3056.Customer/Name != empty]';
create microflow R3056.SUB_OrdersOf ($Customer: R3056.Customer) returns List of R3056.Order as $Orders
begin
  retrieve $Orders from R3056.Order where [R3056.Order_Customer = $Customer];
  return $Orders;
end;
/** Reads R3056.Order_Customer. */
create microflow R3056.SUB_HasCustomer ($Order: R3056.Order) returns Boolean
begin
  declare $Label String = 'R3056.Order_Customer';
  return $Order/R3056.Order_Customer != empty and $Order/R3056.Order_CustomerExtra != empty;
end;
`

func TestRenameAssociationRewritesXPathAndExpressions(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := afRun(t, exec, rename3056); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := afRun(t, exec, "rename association R3056.Order_Customer to Order_Client;"); err != nil {
		t.Fatalf("rename: %v\n%s", err, out.String())
	}

	ordersOf := describeOut(t, exec, "describe microflow R3056.SUB_OrdersOf")
	if !strings.Contains(ordersOf, "where R3056.Order_Client = $Customer") {
		t.Errorf("retrieve XPath not rewritten:\n%s", ordersOf)
	}
	has := describeOut(t, exec, "describe microflow R3056.SUB_HasCustomer")
	if !strings.Contains(has, "$Order/R3056.Order_Client != empty") {
		t.Errorf("end-event expression not rewritten:\n%s", has)
	}
	// A longer name that starts with the old one, a string literal and the
	// documentation keep what they say.
	for _, keep := range []string{"$Order/R3056.Order_CustomerExtra", "'R3056.Order_Customer'", "Reads R3056.Order_Customer."} {
		if !strings.Contains(has, keep) {
			t.Errorf("%q changed by the rename:\n%s", keep, has)
		}
	}
	access := describeOut(t, exec, "describe entity R3056.Order")
	if !strings.Contains(access, "[R3056.Order_Client/R3056.Customer/Name != empty]") {
		t.Errorf("access-rule XPath not rewritten:\n%s", access)
	}
	if strings.Contains(ordersOf+access, "R3056.Order_Customer =") || strings.Contains(access, "[R3056.Order_Customer/") ||
		strings.Contains(has, "$Order/R3056.Order_Customer !=") {
		t.Errorf("a use still names the old association")
	}
}
