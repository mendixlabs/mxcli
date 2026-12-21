// SPDX-License-Identifier: Apache-2.0

package canon

import "testing"

// mendixlabs/mxcli#2107 (ako/mxcli#3007): putting each `and` of a long
// condition on its own line, for review in Studio Pro, reported Unchanged and
// wrote nothing — the stored one-line spelling was carried back because the
// two differed "only in whitespace". Line breaks the script writes are
// authored and land; spacing within a line, and a one-line spelling of a
// stored multi-line value, are still carried.

func TestUnexpressed_AuthoredLineBreaksLand_Issue3007(t *testing.T) {
	oneLine := "$Lead/Name != empty and $Lead/City != empty"
	wrapped := "$Lead/Name != empty\n    and $Lead/City != empty"
	assertLands(t, "expression wrapped", widget(wrapped, nil), widget(oneLine, nil))
	assertLands(t, "dynamic classes wrapped",
		appearance("if $currentObject/Paid then 'paid'\n  else 'open'"),
		appearance("if $currentObject/Paid then 'paid' else 'open'"))
	assertLands(t, "line break moved", widget("$Lead/Name != empty and\n$Lead/City != empty", nil), widget(wrapped, nil))
}

// CONTROLS: what MDL does not author is still carried.
func TestUnexpressed_UnauthoredWhitespaceCarried_Issue3007(t *testing.T) {
	wrapped := "$Lead/Name != empty\n    and $Lead/City != empty"
	// A describe re-indents continuation lines to the statement's depth.
	assertElided(t, "indentation only", widget("$Lead/Name != empty\n  and $Lead/City  != empty", nil), widget(wrapped, nil))
	// Surrounding whitespace cannot be written.
	assertElided(t, "trailing newline", widget(wrapped, nil), widget(wrapped+"\n", nil))
	// A one-line spelling may be MDL's normalised form of the stored layout.
	assertElided(t, "one-line spelling", widget("$Lead/Name != empty and $Lead/City != empty", nil), widget(wrapped, nil))
}
