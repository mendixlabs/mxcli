// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// TestEnrichXPathGroups_KeepsArithmetic is ako/mxcli#2977
// (mendixlabs/mxcli#2076): on an entity with an enumeration attribute,
// describe printed a retrieve constraint only up to the operand before the
// first `+` — `[Code = $Name + 'x' and Kind = 'Red']` came back as
// `[Code = $Name]`, and a rebuild from describe stored that, matching more
// objects. The XPath grammar has no arithmetic, and the parse recovered by
// deleting the tail; a group with a syntax error must now come back verbatim
// (its enum values in the stored spelling, which re-executes to the same
// constraint), while one that parses is still enriched.
func TestEnrichXPathGroups_KeepsArithmetic(t *testing.T) {
	enums := map[string]string{"Kind": "MyModule.Color"}
	cases := []struct{ in, want string }{
		{"[Code = $Name + 'x' and Kind = 'Red']", "[Code = $Name + 'x' and Kind = 'Red']"},
		{"[Code = $Name + 'x']", "[Code = $Name + 'x']"},
		{"[Kind = 'Red' and Code = $Name + 'x' + $Suffix]", "[Kind = 'Red' and Code = $Name + 'x' + $Suffix]"},
		{"[Total > $Base - 1 and Kind = 'Green']", "[Total > $Base - 1 and Kind = 'Green']"},
		{"[Total > $Base * 2 and Kind = 'Green']", "[Total > $Base * 2 and Kind = 'Green']"},
		// Control: no arithmetic, enriched as before.
		{"[Kind = 'Red']", "[Kind = MyModule.Color.Red]"},
	}
	for _, c := range cases {
		if got := enrichXPathGroups(c.in, enums); got != c.want {
			t.Errorf("enrichXPathGroups(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}
