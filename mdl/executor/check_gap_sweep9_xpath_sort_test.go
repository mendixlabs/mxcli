// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 9, f206-f210: each passed check -p, and MxBuild 11.16.1
// rejected the project. Every case below, reported and control, was measured
// there, one project per case.

const z9Head = `mdl 1;
create module Z9;
create enumeration Z9.E ( A 'A' );
create persistent entity Z9.Item ( Name: String(100), Qty: Integer, Amount: Decimal, D: DateTime, S: Enumeration(Z9.E), B: Boolean );
create persistent entity Z9.U ( P: HashedString );
create persistent entity Z9.O ( N: String(10) );
create persistent entity Z9.OSub extends Z9.O ( M: String(10) );
create persistent entity Z9.Q ( N: String(10) );
create association Z9.Item_O from Z9.Item to Z9.O;
create association Z9.Item_OS from Z9.Item to Z9.OSub;
`

func z9Retrieve(entity, where string) string {
	return z9Head + "create microflow Z9.M () begin retrieve $L from " + entity + " where " + where + "; end;\n"
}

func z9Page(widget string) string {
	return z9Head + "create page Z9.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default ) { " + widget + " };\n"
}

func TestSweep9XPathSortGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"hashed attribute compared", z9Retrieve("Z9.U", "P = 'x'"), "a hashed string"},
		{"hashed attribute against empty", z9Retrieve("Z9.U", "P != empty"), "a hashed string"},
		{"hashed attribute in a list view source", z9Page("listview lv (DataSource: database Z9.U where [P = 'x']) { }"), "a hashed string"},
		{"contains on an Integer", z9Retrieve("Z9.Item", "contains(Qty, 'x')"), "to contains()"},
		{"starts-with on an Integer", z9Retrieve("Z9.Item", "starts-with(Qty, '1')"), "to starts-with()"},
		{"contains on a Decimal", z9Retrieve("Z9.Item", "contains(Amount, '1')"), "to contains()"},
		{"contains on a DateTime", z9Retrieve("Z9.Item", "contains(D, 'x')"), "to contains()"},
		{"contains on an enumeration", z9Retrieve("Z9.Item", "contains(S, 'x')"), "to contains()"},
		{"contains on a Boolean", z9Retrieve("Z9.Item", "contains(B, 'tr')"), "to contains()"},
		{"unrelated entity step", z9Retrieve("Z9.Item", "Z9.Item_O/Z9.Q/N = 'x'"), "steps from Z9.O to Z9.Q"},
		{"generalization step", z9Retrieve("Z9.Item", "Z9.Item_OS/Z9.O/N = 'x'"), "steps from Z9.OSub to Z9.O"},
		{"unrelated step in a list view source", z9Page("listview lv (DataSource: database Z9.Item where [Z9.Item_O/Z9.Q/N = 'x']) { }"), "steps from Z9.O to Z9.Q"},
		{"data grid sorted by an unknown attribute", z9Page("datagrid g (DataSource: database Z9.Item sort by Nope asc) { column (Attribute: Name) }"), "CE1613"},
		{"list view sorted by an unknown attribute, descending", z9Page("listview lv (DataSource: database Z9.Item where [Qty > 1] sort by Nope desc) { }"), "CE1613"},
		{"list view sorted by a qualified unknown attribute", z9Page("listview lv (DataSource: database Z9.Item sort by Z9.Item.Nope asc) { }"), "CE1613"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"contains on a String", z9Retrieve("Z9.Item", "contains(Name, 'x')")},
		{"specialization step", z9Retrieve("Z9.Item", "Z9.Item_O/Z9.OSub/M = 'x'")},
		{"data grid sorted by a known attribute", z9Page("datagrid g (DataSource: database Z9.Item sort by Name asc) { column (Attribute: Name) }")},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
}
