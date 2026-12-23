// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 11, f223 f224 f226 f228 f229 f230: expression typing. Every
// case below, reported and control, was measured on MxBuild 11.18.0, one
// project per case.

const x11Head = `mdl 1;
create module X11;
create persistent entity X11.Item ( Name: String(100), Qty: Integer, Amount: Decimal );
create constant X11.IntC ( Type: Integer, DefaultValue: 3 );
create constant X11.StrC ( Type: String, DefaultValue: 'a' );
`

func x11Flow(body string) string {
	return x11Head + "create microflow X11.M ($I: X11.Item) returns String as $R begin\n" + body + "\nreturn 'x';\nend;\n"
}

func TestSweep11ExpressionGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"if-expression with an Integer condition", x11Flow("declare $s String = if 1 then 'a' else 'b';"), "condition must be a Boolean, and this one is an Integer"},
		{"if-expression with a String attribute condition", x11Flow("declare $s String = if $I/Name then 'a' else 'b';"), "condition must be a Boolean, and this one is a String"},
		{"if-expression with Integer and String branches", x11Flow("declare $s String = if true then 1 else 'a';"), "branches must give the same type"},
		{"if-expression with Boolean and String branches", x11Flow("declare $s String = if true then true else 'a';"), "branches must give the same type"},
		{"Integer constant into a String", x11Flow("declare $s String = @X11.IntC;"), "This position holds a String, but the expression is an Integer"},
		{"String constant into an Integer", x11Flow("declare $n Integer = @X11.StrC;"), "This position holds an Integer, but the expression is a String"},
		{"toString of an object", x11Flow("declare $s String = toString($I);"), "toString() converts a value, not an object"},
		{"empty plus a number", x11Flow("declare $n Integer = empty + 1;"), "one operand is empty"},
		{"a number minus empty", x11Flow("declare $n Integer = 1 - empty;"), "one operand is empty"},
		{"an attribute plus empty", x11Flow("declare $n Integer = $I/Qty + empty;"), "one operand is empty"},
		{"true plus a number", x11Flow("declare $n Integer = true + 1;"), "one operand is a Boolean"},
		{"true plus false", x11Flow("declare $b Boolean = true + false;"), "one operand is a Boolean"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"if-expression on a comparison", x11Flow("declare $s String = if $I/Qty > 1 then 'a' else 'b';")},
		{"if-expression mixing numbers into a Decimal", x11Flow("declare $d Decimal = if true then 1 else 2.5;")},
		{"if-expression with an empty branch", x11Flow("declare $s String = if true then 'a' else empty;")},
		{"Integer constant into a Decimal", x11Flow("declare $d Decimal = @X11.IntC;")},
		{"Integer constant concatenated", x11Flow("declare $s String = 'n' + @X11.IntC;")},
		{"toString of a constant", x11Flow("declare $s String = toString(@X11.IntC);")},
		{"toString of an Integer and a Boolean", x11Flow("declare $s String = toString($I/Qty) + toString(true);")},
		{"comparison with empty", x11Flow("declare $b Boolean = $I/Qty = empty;")},
		{"one plus one", x11Flow("declare $n Integer = 1 + 1;")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, s := range []string{"condition must be a Boolean", "branches must give", "This position holds", "converts a value, not an object", "is arithmetic on numbers", "concatenates Strings"} {
				if strings.Contains(got, s) {
					t.Errorf("check -p must accept this, reported:\n%s", got)
					break
				}
			}
		})
	}
}
