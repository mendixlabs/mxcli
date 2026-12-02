// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 5, batch B (f99 f100 f114 f117 f119 f125): f114 f117 f119
// passed check -p and MxBuild 11.16.1 rejected the project; f99 f100 f125
// passed check -p and exec refused them. Every case was measured there.

const s5bHead = `mdl 1;
create module SB;
create persistent entity SB.Base ( N: String(10) );
create persistent entity SB.Item extends SB.Base ( Name: String(100), Qty: Integer );
`

func TestCalculatedAttributes(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"non-persistent entity", s5bHead + `create non-persistent entity SB.E ( N: Integer calculated );`,
			"only supported on persistent entities"},
		{"microflow takes another entity", s5bHead + `create microflow SB.Calc ($I: SB.Item) returns Integer as $R begin return 1; end;
create persistent entity SB.E ( N: Integer calculated by SB.Calc );`, "it must take the owning entity 'SB.E'"},
		{"microflow returns the wrong type", s5bHead + `create microflow SB.Calc () returns String as $R begin return 'x'; end;
create persistent entity SB.E ( N: Integer calculated by SB.Calc );`, "returns String; the attribute is Integer"},
		{"microflow created later", s5bHead + `create persistent entity SB.E ( N: Integer calculated by SB.Calc );
create microflow SB.Calc ($C: SB.E) returns Integer as $R begin return 1; end;`, "creates only later"},
		{"index on a calculated attribute", s5bHead + `create persistent entity SB.E ( X: Integer );
create microflow SB.Calc ($C: SB.E) returns Integer as $R begin return 1; end;
alter entity SB.E add attribute N: Integer calculated by SB.Calc;
alter entity SB.E add index (N);`, "CE0083"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			got := mbViolations(t, c.src, "MDL131")
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Errorf("want one MDL131 containing %q, got %q", c.want, got)
			}
		})
	}
	accepted := []string{
		s5bHead + `create microflow SB.Calc () returns Integer as $R begin return 1; end;
create persistent entity SB.E ( N: Integer calculated by SB.Calc );`,
		s5bHead + `create microflow SB.Calc () returns Long as $R begin return 1; end;
create persistent entity SB.E ( N: Integer calculated by SB.Calc );`,
		s5bHead + `create persistent entity SB.E ( X: Integer );
create microflow SB.Calc ($C: SB.E) returns Integer as $R begin return 1; end;
alter entity SB.E add attribute N: Integer calculated by SB.Calc;
alter entity SB.E add index (X);`,
		s5bHead + `create persistent entity SB.E ( X: Integer, Y: Integer ) index (X);`,
	}
	for _, src := range accepted {
		t.Run(src[len(s5bHead):], func(t *testing.T) {
			if got := mbViolations(t, src, "MDL131"); len(got) != 0 {
				t.Errorf("control reported %q", got)
			}
		})
	}
}

func s5bGrid(where string) string {
	return s5bHead + "create page SB.P ( title: 'p', layout: Atlas_Core.Atlas_Default ) { datagrid g (datasource: database SB.Item where " +
		where + ") { column (attribute: Name) } };\n"
}

func s5bView(sel, extra string) string {
	return s5bViewOf("String(100)", sel, extra)
}

func s5bViewOf(colType, sel, extra string) string {
	return s5bHead + "create view entity SB.V ( X: " + colType + " ) as ( select " + sel + " as X from SB.Item as i " + extra + ");\n"
}

// f114: a data grid constraint comparing an attribute with a literal of
// another type — CE0161. f117: a view entity's OQL reading a member the source
// entity does not have — CE0174.
func TestPageXPathLiteralsAndViewMembers(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"grid: Integer with a string", s5bGrid("[Qty = 'abc']"), "CE0161"},
		{"grid: String with a number", s5bGrid("[Name = 5]"), "CE0161"},
		{"view: missing select member", s5bView("i.Nope", ""), "has no attribute Nope"},
		{"view: missing where member", s5bView("i.Name", "where i.Nope = 'x' "), "has no attribute Nope"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	for _, src := range []string{
		s5bGrid("[Qty = 5]"), s5bGrid("[Name = 'abc']"), s5bGrid("[N = 'abc']"),
		s5bView("i.Name", ""), s5bViewOf("String(10)", "i.N", ""),
	} {
		t.Run(src[len(s5bHead):], func(t *testing.T) {
			if got := wfgCheck(t, src); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
