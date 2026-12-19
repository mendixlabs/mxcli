// SPDX-License-Identifier: Apache-2.0

package xpathrefs

import "testing"

// ako/mxcli#3056: the association is renamed where it is a whole qualified
// token, outside string literals.
func TestReplaceQualifiedToken(t *testing.T) {
	const old, repl = "M.Order_Customer", "M.Order_Client"
	cases := []struct{ in, want string }{
		{"[M.Order_Customer = $C]", "[M.Order_Client = $C]"},
		{"$Order/M.Order_Customer != empty", "$Order/M.Order_Client != empty"},
		{"[M.Order_Customer/M.Customer/Name = 'x']", "[M.Order_Client/M.Customer/Name = 'x']"},
		{"$O/M.Order_Customer/M.Customer = $O/M.Order_Customer/M.Customer", "$O/M.Order_Client/M.Customer = $O/M.Order_Client/M.Customer"},
		// Left alone: a longer name, another module's name, a member through it,
		// a string literal (with an escaped quote before it).
		{"$O/M.Order_CustomerExtra", "$O/M.Order_CustomerExtra"},
		{"$O/XM.Order_Customer", "$O/XM.Order_Customer"},
		{"M.Order_Customer.Attr", "M.Order_Customer.Attr"},
		{"'it''s M.Order_Customer' + toString($O/M.Order_Customer)", "'it''s M.Order_Customer' + toString($O/M.Order_Client)"},
	}
	for _, c := range cases {
		if got, _ := replaceQualifiedToken(c.in, old, repl); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

// ako/mxcli#3187: an entity is one step of an XPath path. A constant reference
// that happens to spell the same qualified name (`@M.Customer`) is a different
// document and is left alone.
func TestReplaceQualifiedToken_Entity(t *testing.T) {
	const old, repl = "M.Customer", "M.Client"
	cases := []struct{ in, want string }{
		{"[M.Order_Customer/M.Customer/Name = 'Acme']", "[M.Order_Customer/M.Client/Name = 'Acme']"},
		{"[M.Order_Customer/M.Customer[Name = 'x']]", "[M.Order_Customer/M.Client[Name = 'x']]"},
		{"[M.Customer_Order/M.Order/Number > 1]", "[M.Customer_Order/M.Order/Number > 1]"},
		{"[M.Order_Customer/M.Customer/Name = @M.Customer]", "[M.Order_Customer/M.Client/Name = @M.Customer]"},
		{"[M.Order_Customer/M.CustomerNote/Text != empty]", "[M.Order_Customer/M.CustomerNote/Text != empty]"},
	}
	for _, c := range cases {
		if got, _ := replaceQualifiedToken(c.in, old, repl); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}
