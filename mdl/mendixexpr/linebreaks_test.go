// SPDX-License-Identifier: Apache-2.0

package mendixexpr

import "testing"

// mendixlabs/mxcli#2107 (ako/mxcli#3007).
func TestSameLineBreaks(t *testing.T) {
	for _, c := range []struct {
		declared, stored string
		same             bool
	}{
		// The issue: a stored one-line condition reformatted over two lines.
		{"$L/Name != empty\n    and $L/City != empty", "$L/Name != empty and $L/City != empty", false},
		{"$L/Name != empty and\n$L/City != empty", "$L/Name != empty\nand $L/City != empty", false},
		// Controls: what is not layout the author chose.
		{"$L/Name != empty\n  and $L/City != empty", "$L/Name != empty\n    and $L/City != empty", true}, // re-indented
		{"$L/Name!=empty\nand $L/City != empty", "$L/Name != empty\nand $L/City != empty", true},         // spacing in a line
		{"$L/Name != empty\n", "$L/Name != empty", true},                                                 // trailing break
		{"$L/Name != empty and $L/City != empty", "$L/Name != empty\nand $L/City != empty", true},        // one line states no layout
		{"'a\nb' + $X", "'a\nb' + $X", true},                                                             // a break in a literal is data
		{"'a b'\n+ $X", "'a b' + $X", false},
		{"a\n\n\nb", "a\nb", true}, // a run of breaks is one break
	} {
		if got := SameLineBreaks(c.declared, c.stored); got != c.same {
			t.Errorf("SameLineBreaks(%q, %q) = %v, want %v", c.declared, c.stored, got, c.same)
		}
	}
}
