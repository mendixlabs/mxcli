// SPDX-License-Identifier: Apache-2.0

package xpathrefs

import "testing"

// A flow named by a string literal — the name a Java action is given to invoke
// it dynamically — kept the old name on `rename microflow`, so the call broke
// at runtime (the remainder of ako/mxcli#3259). Only a literal that IS the
// qualified name is rewritten, the same rule the catalog's by_name edge uses.
func TestReplaceQualifiedLiteral(t *testing.T) {
	const old, repl = "Shop.SUB_Tick", "Shop.SUB_TickRenamed"
	cases := []struct {
		in, want string
		n        int
	}{
		{"'Shop.SUB_Tick'", "'Shop.SUB_TickRenamed'", 1},
		{"$Name = 'Shop.SUB_Tick' or $Name = 'Shop.SUB_Tick'", "$Name = 'Shop.SUB_TickRenamed' or $Name = 'Shop.SUB_TickRenamed'", 2},
		{"if $x then 'Shop.SUB_Tick' else 'Shop.Other'", "if $x then 'Shop.SUB_TickRenamed' else 'Shop.Other'", 1},
		// Case-insensitive, as the catalog's by_name edge resolves it.
		{"'shop.sub_tick'", "'Shop.SUB_TickRenamed'", 1},
		// Left alone: an assembled name, a longer name, prose that contains the
		// name, a literal whose escaped quote makes it longer, a bare token
		// (not a literal — the token pass's), and another module's name.
		{"'Shop.SUB_' + $Suffix", "'Shop.SUB_' + $Suffix", 0},
		{"'Shop.SUB_TickTock'", "'Shop.SUB_TickTock'", 0},
		{"'calls Shop.SUB_Tick daily'", "'calls Shop.SUB_Tick daily'", 0},
		{"'Shop.SUB_Tick''s'", "'Shop.SUB_Tick''s'", 0},
		{"'it''s' + 'Shop.SUB_Tick'", "'it''s' + 'Shop.SUB_TickRenamed'", 1},
		{"Shop.SUB_Tick", "Shop.SUB_Tick", 0},
		{"'XShop.SUB_Tick'", "'XShop.SUB_Tick'", 0},
	}
	for _, c := range cases {
		got, n := replaceQualifiedLiteral(c.in, old, repl)
		if got != c.want || n != c.n {
			t.Errorf("%s\n got %s (%d)\nwant %s (%d)", c.in, got, n, c.want, c.n)
		}
	}
}
