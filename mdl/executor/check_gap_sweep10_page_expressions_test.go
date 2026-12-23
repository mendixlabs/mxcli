// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 10, f215-f218: page conditions and variable defaults, typed
// by the flow expression checker. Every case below, reported and control, was
// measured on MxBuild 11.18.0, one project per case.

const e10Head = `mdl 1;
create module E10;
create persistent entity E10.Item ( Name: String(100), Qty: Integer, Amount: Decimal );
`

func e10DataView(widget string) string {
	return e10Head + "create page E10.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default, Params: ( $I: E10.Item ) ) " +
		"{ dataview dv (DataSource: $I) { " + widget + " } };\n"
}

func e10Page(vars, widget string) string {
	v := ""
	if vars != "" {
		v = ", Variables: ( " + vars + " )"
	}
	return e10Head + "create page E10.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default" + v + " ) { " + widget + " };\n"
}

func TestSweep10PageExpressionGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"visible compares an Integer with a String", e10DataView("textbox t (Label: 'L', Attribute: Name, Visible: $currentObject/Qty > 'x')"), "Comparing a number with a String"},
		{"editable compares an Integer with a String", e10DataView("textbox t (Label: 'L', Attribute: Name, Editable: $currentObject/Qty > 'x')"), "Comparing a number with a String"},
		{"visible compares a Decimal with a String", e10DataView("textbox t (Label: 'L', Attribute: Name, Visible: $currentObject/Amount = 'x')"), "Comparing a number with a String"},
		{"visible is a String expression", e10DataView("textbox t (Label: 'L', Attribute: Name, Visible: $currentObject/Name + 'x')"), "the condition is a String, not a Boolean"},
		{"visible is an Integer variable", e10Page("$n: Integer = 1", "dynamictext t (Content: 'x', Visible: $n)"), "the condition is an Integer, not a Boolean"},
		{"visible is a String variable", e10Page("$s: String = '''a'''", "dynamictext t (Content: 'x', Visible: $s)"), "the condition is a String, not a Boolean"},
		{"container visible is an Integer variable", e10Page("$n: Integer = 1", "container c (Visible: $n) { }"), "the condition is an Integer, not a Boolean"},
		{"Boolean variable defaulting to an Integer", e10Page("$b: Boolean = 1", ""), "the default is an Integer, but $b is a Boolean"},
		{"Integer variable defaulting to a Boolean", e10Page("$n: Integer = true", ""), "the default is a Boolean, but $n is an Integer"},
		{"String variable defaulting to an Integer", e10Page("$s: String = 1", ""), "the default is an Integer, but $s is a String"},
		{"visible is an Integer page parameter", e10Head + "create page E10.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default, Params: ( $N: Integer ) ) { dynamictext t (Content: 'x', Visible: $N) };\n", "the condition is an Integer, not a Boolean"},
		{"Integer variable defaulting to a Decimal", e10Page("$n: Integer = 1.5", ""), "the default is a Decimal, but $n is an Integer"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	// Controls are held to the findings this batch adds; the pages also draw
	// unrelated warnings (an input outside a layout grid).
	controls := []struct{ name, src string }{
		{"visible compares an Integer with a number", e10DataView("textbox t (Label: 'L', Attribute: Name, Visible: $currentObject/Qty > 1)")},
		{"visible is a Boolean variable", e10Page("$b: Boolean = true", "dynamictext t (Content: 'x', Visible: $b)")},
		{"visible compares an Integer variable", e10Page("$n: Integer = 1", "dynamictext t (Content: 'x', Visible: $n > 0)")},
		{"Decimal variable defaulting to an Integer", e10Page("$d: Decimal = 1", "")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			got := dmCheck(t, c.src)
			for _, code := range []string{"[E009]", "E009:", "E018:", "E019:", "not a Boolean", "the default is"} {
				if strings.Contains(got, code) {
					t.Errorf("check -p must accept this, reported:\n%s", got)
					break
				}
			}
		})
	}
}
