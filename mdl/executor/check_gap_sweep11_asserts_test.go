// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 11, f234 f235: a testflow assert decides on a Boolean.
// Measured on MxBuild 11.18.0, one project per case: a String, an Integer or a
// Decimal attribute is CE0117 "Error(s) in expression."; a comparison, a Boolean call
// result and the corpus in the controls below are clean. Testflow bodies were
// not expression-checked at all before.

const a11Head = `mdl 1;
create module A11;
create persistent entity A11.Item ( Name: String(100), Qty: Integer, Amount: Decimal );
create microflow A11.IsBig ($I: A11.Item) returns Boolean as $R begin return $I/Qty > 10; end;
`

func a11Testflow(body string) string {
	return a11Head + "create testflow A11.TF begin\n$I = create A11.Item (Name = 'n', Qty = 12);\n" + body + "\nend;\n"
}

func TestSweep11AssertGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"assert on a String", a11Testflow("assert 'x';"), "has kind String"},
		{"assert on an Integer attribute", a11Testflow("assert $I/Qty;"), "has kind Integer"},
		{"assert on a Decimal attribute", a11Testflow("assert $I/Amount;"), "has kind Decimal"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			if !strings.Contains(got, "E009") || !strings.Contains(got, c.want) {
				t.Errorf("check -p must report E009 %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"a comparison", a11Testflow("assert $I/Qty = 12;")},
		{"a Boolean call result", a11Testflow("$B = call microflow A11.IsBig (I = $I);\nassert $B;")},
		{"a combined condition", a11Testflow("assert $I/Qty > 0 and $I/Name != empty;")},
		{"a function", a11Testflow("assert contains($I/Name, 'n');")},
		{"a failure message", a11Testflow("assert $I/Qty = 12 (FailureMessage: 'got {1}' with ({1} = toString($I/Qty)));")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); strings.Contains(got, "E009") || strings.Contains(got, "✗") {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
