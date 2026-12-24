// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 13, f245-f248 f252 f253 f255: a list set to a list of
// another entity, all/any and reduce expressions of the wrong kind, an object
// or list returned as a primitive, non-String message texts, and range-rule
// bounds the attribute cannot hold. Every case below, reported and control,
// was measured on MxBuild 11.18.0, one project per case.

const x13Head = `mdl 1;
create module X13;
create persistent entity X13.Item ( Name: String(100), Qty: Integer, Amount: Decimal, When: DateTime );
create persistent entity X13.Sub extends X13.Item ( Z: String(10) );
create persistent entity X13.Other ( L: String(10) );
`

func x13Flow(params, ret, body string) string {
	return x13Head + "create microflow X13.M (" + params + ") " + ret + " begin\n" + body + "\nend;\n"
}

func TestSweep13MicroflowGaps(t *testing.T) {
	k := func(want, got string) string { return "requires " + want + ", but the expression has kind " + got }
	reported := []struct{ name, src, want string }{
		{"set a list to a list of another entity", x13Flow("$A: List of X13.Item, $B: List of X13.Other", "", "set $A = $B;"), "MDL130:"},
		{"all on an Integer attribute", x13Flow("$L: List of X13.Item", "", "$a = all $L where $currentObject/Qty;"), k("Boolean", "Integer")},
		{"any on an Integer attribute", x13Flow("$L: List of X13.Item", "", "$a = any $L where $currentObject/Qty;"), k("Boolean", "Integer")},
		{"reduce with a String initial value for an Integer", x13Flow("$L: List of X13.Item", "", "$r = reduce $L from 'a' as Integer using $currentResult + $currentObject/Qty;"), "This position holds an Integer, but the expression is a String"},
		{"a list returned as an Integer", x13Flow("$L: List of X13.Item", "returns Integer as $R", "return $L;"), "returns Integer"},
		{"a list returned as a String", x13Flow("$L: List of X13.Item", "returns String as $R", "return $L;"), "returns String"},
		{"an object returned as an Integer", x13Flow("$I: X13.Item", "returns Integer as $R", "return $I;"), "returns Integer"},
		{"an Integer show-message text", x13Flow("$N: Integer", "", "show message $N type information;"), k("String", "Integer")},
		{"a Decimal show-message text", x13Flow("$D: Decimal", "", "show message $D type information;"), k("String", "Decimal")},
		{"an Integer validation-feedback message", x13Flow("$I: X13.Item", "", "validation feedback $I/Name message $I/Qty;"), k("String", "Integer")},
		{"a Decimal validation-feedback message", x13Flow("$I: X13.Item", "", "validation feedback $I/Name message $I/Amount;"), k("String", "Decimal")},
		{"range rule with Integer bounds on a DateTime", x13Head + "create validation rule for X13.Item.When range from 1 to 10 error message 'r';", "MDL142:"},
		{"range rule with one Integer bound on a DateTime", x13Head + "create validation rule for X13.Item.When range from 1 error message 'r';", "MDL142:"},
		// ako/mxcli#3315, measured on MxBuild 11.18.0 once the bound is stored unquoted.
		{"range rule with a non-date bound on a DateTime", x13Head + "create validation rule for X13.Item.When range from 'tomorrow' error message 'r';", "MDL142:"},
		{"range rule with a dd-mm-yyyy bound on a DateTime", x13Head + "create validation rule for X13.Item.When range from '01-01-2020' error message 'r';", "MDL142:"},
		{"range rule with single-digit date fields", x13Head + "create validation rule for X13.Item.When range from '2020-1-5' error message 'r';", "MDL142:"},
		{"range rule with an ISO T separator", x13Head + "create validation rule for X13.Item.When range from '2020-01-01T12:00' error message 'r';", "MDL142:"},
		{"range rule with an hour and no minutes", x13Head + "create validation rule for X13.Item.When range from '2020-01-01 12' error message 'r';", "MDL142:"},
		{"range rule with a day the month lacks", x13Head + "create validation rule for X13.Item.When range from '2020-02-30' error message 'r';", "MDL142:"},
		{"range rule with a Decimal bound on an Integer", x13Head + "create validation rule for X13.Item.Qty range from 1.5 to 10 error message 'r';", "MDL142:"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"set a list to a list of the same entity", x13Flow("$A: List of X13.Item, $B: List of X13.Item", "", "set $A = $B;")},
		{"set a list to a list of a specialization", x13Flow("$A: List of X13.Item, $B: List of X13.Sub", "", "set $A = $B;")},
		{"all on a comparison", x13Flow("$L: List of X13.Item", "", "$a = all $L where $currentObject/Qty > 1;")},
		{"any on a comparison", x13Flow("$L: List of X13.Item", "", "$a = any $L where $currentObject/Qty > 1;")},
		{"reduce whose initial value matches", x13Flow("$L: List of X13.Item", "", "$r = reduce $L from 0 as Integer using $currentResult + $currentObject/Qty;")},
		{"reduce with an Integer initial value for a Decimal", x13Flow("$L: List of X13.Item", "", "$r = reduce $L from 0 as Decimal using $currentResult + $currentObject/Amount;")},
		{"reduce over Strings", x13Flow("$L: List of X13.Item", "", "$r = reduce $L from '' as String using $currentResult + $currentObject/Name;")},
		{"count returned as the Integer", x13Flow("$L: List of X13.Item", "returns Integer as $R", "$c = count($L);\nreturn $c;")},
		{"a String show-message text", x13Flow("$S: String", "", "show message $S type information;")},
		{"a String attribute show-message text", x13Flow("$I: X13.Item", "", "show message $I/Name type information;")},
		{"a String validation-feedback message", x13Flow("$I: X13.Item", "", "validation feedback $I/Name message $I/Name;")},
		{"a literal validation-feedback message", x13Flow("$I: X13.Item", "", "validation feedback $I/Name message 'bad';")},
		{"a validation-feedback message converted with toString", x13Flow("$I: X13.Item", "", "validation feedback $I/Name message toString($I/Qty);")},
		{"range rule with Integer bounds on an Integer", x13Head + "create validation rule for X13.Item.Qty range from 1 to 10 error message 'r';"},
		{"range rule with Integer bounds on a Decimal", x13Head + "create validation rule for X13.Item.Amount range from 1 to 10 error message 'r';"},
		{"range rule on a String", x13Head + "create validation rule for X13.Item.Name range from 1 to 10 error message 'r';"},
		{"range rule with quoted date bounds on a DateTime", x13Head + "create validation rule for X13.Item.When range from '2020-01-01' to '2030-01-01' error message 'r';"},
		{"range rule with a date and time bound", x13Head + "create validation rule for X13.Item.When range from '2020-01-01 12:30' error message 'r';"},
		{"range rule with a date, time and seconds bound", x13Head + "create validation rule for X13.Item.When range to '2030-12-31 23:59:59' error message 'r';"},
		{"range rule with quoted Integer bounds", x13Head + "create validation rule for X13.Item.Qty range from '5' to '10' error message 'r';"},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, bad := range []string{"This position requires", "MDL130:", "MDL142:"} {
				if strings.Contains(got, bad) {
					t.Errorf("check -p must accept this, reported:\n%s", got)
				}
			}
		})
	}
}
