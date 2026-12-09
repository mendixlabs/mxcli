// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"strings"
	"testing"
)

// TestFormatXPathConstraint_KeepsArithmetic is the write-path half of
// ako/mxcli#2977: a constraint over the layout width is re-rendered from its
// parse, and the XPath rules have no arithmetic, so error recovery dropped
// everything after the first `+` and the layout stored `[Code = $Name]`. A
// group that does not parse cleanly is now kept as written.
func TestFormatXPathConstraint_KeepsArithmetic(t *testing.T) {
	in := "[Code = $Name + 'x' and Kind = 'Red' and Description = $Prefix + ' ' + $Suffix]"
	got := FormatXPathConstraintWidth(in, 40)
	for _, part := range []string{"$Name + 'x'", "Kind = 'Red'", "$Prefix + ' ' + $Suffix"} {
		if !strings.Contains(got, part) {
			t.Errorf("layout lost %q:\n%s", part, got)
		}
	}
	// Control: without arithmetic the same constraint is still laid out.
	ctl := FormatXPathConstraintWidth("[Code = $Name and Kind = 'Red' and Description = $Prefix]", 40)
	if !strings.Contains(ctl, "\n") {
		t.Errorf("control not laid out: %q", ctl)
	}
}

// TestParseXPathConstraint_RefusesRecoveredParse: a parse the parser recovered
// from is not a parse, even when recovery reached the end of the input.
func TestParseXPathConstraint_RefusesRecoveredParse(t *testing.T) {
	for _, in := range []string{"[Code = $Name + 'x']", "[A = 1 - $B]", "[LastName = 'L' FirstName]"} {
		if _, ok := ParseXPathConstraint(in); ok {
			t.Errorf("ParseXPathConstraint(%q) = ok, want refused", in)
		}
	}
	if _, ok := ParseXPathConstraint("[Code = $Name and Kind = 'Red']"); !ok {
		t.Error("control: a clean constraint was refused")
	}
}
