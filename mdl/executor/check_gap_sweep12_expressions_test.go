// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 12, f236 f237 f241-f244: message template arguments that are
// attributes, a bare attribute as a find/filter predicate, and range bounds.
// Every case below, reported and control, was measured on MxBuild 11.18.0, one
// project per case.

const x12Head = `mdl 1;
create module X12;
create persistent entity X12.Item ( Name: String(100), Qty: Integer, Amount: Decimal, Done: Boolean );
`

func x12Flow(params, body string) string {
	return x12Head + "create microflow X12.M (" + params + ") begin\n" + body + "\nend;\n"
}

func TestSweep12ExpressionGaps(t *testing.T) {
	const list = "retrieve $L from X12.Item;\n"
	reported := []struct{ name, src, want string }{
		{"feedback argument that is an Integer attribute", x12Flow("$I: X12.Item", "validation feedback $I/Name message 'q={1}' with ({1} = $I/Qty);"), "requires String, but the expression has kind Integer"},
		{"feedback argument that is a Decimal attribute", x12Flow("$I: X12.Item", "validation feedback $I/Name message 'a={1}' with ({1} = $I/Amount);"), "requires String, but the expression has kind Decimal"},
		{"show message argument that is an Integer attribute", x12Flow("$I: X12.Item", "show message 'q={1}' type information with ({1} = $I/Qty);"), "requires String, but the expression has kind Integer"},
		{"filter on a bare Integer attribute", x12Flow("", list+"$x = filter $L where Qty;"), "requires Boolean, but the expression has kind Integer"},
		{"find on a bare Integer attribute", x12Flow("", list+"$x = find $L where Qty;"), "requires Boolean, but the expression has kind Integer"},
		{"range offset that is a String", x12Flow("", list+"$x = range $L offset 'a' limit 2;"), "requires Integer, but the expression has kind String"},
		{"range amount that is a String", x12Flow("", list+"$x = range $L offset 0 limit 'b';"), "requires Integer, but the expression has kind String"},
		{"range offset that is a Decimal", x12Flow("", list+"$x = range $L offset 1.5 limit 2;"), "requires Integer, but the expression has kind Decimal"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"feedback argument that is a String attribute", x12Flow("$I: X12.Item", "validation feedback $I/Name message 'n={1}' with ({1} = $I/Name);")},
		{"feedback argument converted with toString", x12Flow("$I: X12.Item", "validation feedback $I/Name message 'q={1}' with ({1} = toString($I/Qty));")},
		{"show message argument that is a String attribute", x12Flow("$I: X12.Item", "show message 'n={1}' type information with ({1} = $I/Name);")},
		{"filter on a bare Boolean attribute", x12Flow("", list+"$x = filter $L where Done;")},
		{"filter on a comparison", x12Flow("", list+"$x = filter $L where Qty > 1;")},
		{"range with Integer literals", x12Flow("", list+"$x = range $L offset 0 limit 2;")},
		{"range with an Integer variable", x12Flow("$N: Integer", list+"$x = range $L offset $N limit 2;")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); strings.Contains(got, "This position requires") {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
