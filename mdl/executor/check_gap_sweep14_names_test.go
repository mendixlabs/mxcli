// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// Check-gap sweep 14, f260: a name outside Mendix's name grammar. Every case
// below, reported and control, was measured on MxBuild 11.18.0, one project per
// case: the reported ones are CE7247 "The name '…' is not valid. Names should
// start with a letter or underscore and can only contain letters, digits and
// underscores.", the controls build.

const x14nHead = `mdl 1;
create module X14n;
create persistent entity X14n.Item ( Name: String(100) );
create persistent entity X14n.Other ( L: String(10) );
`

func x14nViolations(t *testing.T, src string) string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	var out []string
	for _, stmt := range prog.Statements {
		for _, v := range validateElementNames(stmt) {
			out = append(out, v.RuleID+": "+v.Message)
		}
	}
	return strings.Join(out, "\n")
}

func TestSweep14InvalidElementNames(t *testing.T) {
	reported := []struct{ name, src, bad string }{
		{"attribute starting with a digit", `create persistent entity X14n.Y ( "1abc": String(10) );`, "1abc"},
		{"attribute with a dash", `create persistent entity X14n.Y ( "a-b": String(10) );`, "a-b"},
		{"attribute with a space", `create persistent entity X14n.Y ( "a b": String(10) );`, "a b"},
		{"attribute with a non-ASCII letter", `create persistent entity X14n.Y ( "café": String(10) );`, "café"},
		{"attribute added by alter entity", `alter entity X14n.Item add attribute "9x": String(10);`, "9x"},
		{"entity starting with a digit", `create persistent entity X14n."1Y" ( a: String(10) );`, "1Y"},
		{"entity with a dash", `create persistent entity X14n."Y-Z" ( a: String(10) );`, "Y-Z"},
		{"entity with a non-ASCII letter", `create persistent entity X14n."Ünit" ( a: String(10) );`, "Ünit"},
		{"entity renamed to a digit", `rename entity X14n.Item to "9Item";`, "9Item"},
		{"association starting with a digit", `create association X14n."1A" from X14n.Item to X14n.Other;`, "1A"},
		{"association with a dash", `create association X14n."A-B" from X14n.Item to X14n.Other;`, "A-B"},
		{"enumeration starting with a digit", `create enumeration X14n."1E" ( A 'A' );`, "1E"},
		{"enumeration value starting with a digit", `create enumeration X14n.E ( "1a" 'One' );`, "1a"},
		{"enumeration value with a dash", `create enumeration X14n.E ( "a-b" 'AB' );`, "a-b"},
		{"constant starting with a digit", `create constant X14n."1C" ( Type: Integer, DefaultValue: 1 );`, "1C"},
		{"module starting with a digit", `create module "1Mod";`, "1Mod"},
		{"microflow starting with a digit", `create microflow X14n."1M" () begin end;`, "1M"},
		{"nanoflow starting with a digit", `create nanoflow X14n."1N" () begin end;`, "1N"},
		{"page starting with a digit", `create page X14n."1P" ( Title: 'P', Layout: Atlas_Core.Atlas_Default ) { dynamictext t (Content: 'x') };`, "1P"},
		{"snippet starting with a digit", `create snippet X14n."1S" { dynamictext t (Content: 'x') };`, "1S"},
		{"workflow starting with a digit", "create workflow X14n.\"1W\" parameter $Context: X14n.Item begin end workflow;", "1W"},
		{"java action starting with a digit", "create java action X14n.\"1J\" () returns Boolean as $$ return true; $$;", "1J"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			got := x14nViolations(t, x14nHead+c.src)
			if !strings.Contains(got, invalidElementNameRule+":") || !strings.Contains(got, "'"+c.bad+"'") {
				t.Errorf("check must report %s for '%s', reported:\n%s", invalidElementNameRule, c.bad, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"attribute starting with an underscore", `create persistent entity X14n.Y ( _abc1: String(10) );`},
		{"attribute with a digit inside", `create persistent entity X14n.Y ( a1b: String(10) );`},
		{"entity starting with an underscore", `create persistent entity X14n._E ( a: String(10) );`},
		{"entity and attribute with digits and underscores", `create persistent entity X14n.E1_x ( a2: String(10) );`},
		{"microflow starting with an underscore", `create microflow X14n._M () begin end;`},
		{"enumeration value starting with an underscore", `create enumeration X14n.E ( _a 'A' );`},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := x14nViolations(t, x14nHead+c.src); got != "" {
				t.Errorf("check must accept this, reported:\n%s", got)
			}
		})
	}
}
