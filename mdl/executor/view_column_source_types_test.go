// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// A view entity column over a source entity the same script declares, or over
// an attribute the source inherits, went untyped: check passed and MxBuild
// 11.16.1 reported CE6770 "View Entity is out of sync with the OQL Query."
// (found measuring check-gap sweep 5). Every case below was measured there,
// one project per case.

const vcsHead = `mdl 1;
create module VC;
create persistent entity VC.Base ( N: String(10), Amount: Decimal );
create persistent entity VC.Item extends VC.Base ( Name: String(100), Qty: Integer );
`

func vcsView(col, sel string) string {
	return vcsHead + "create view entity VC.V ( X: " + col + " ) as ( select " + sel + " as X from VC.Item as i );\n"
}

func TestViewColumnSourceTypes(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"own string, shorter", vcsView("String(50)", "i.Name"), "inherits length 100"},
		{"own string, unlimited", vcsView("String", "i.Name"), "inherits length 100"},
		{"own integer as string", vcsView("String(100)", "i.Qty"), "returns Integer"},
		{"own integer as long", vcsView("Long", "i.Qty"), "returns Integer"},
		{"inherited string, longer", vcsView("String(100)", "i.N"), "inherits length 10"},
		{"inherited decimal as integer", vcsView("Integer", "i.Amount"), "returns Decimal"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := wfgCheck(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
	for _, src := range []string{
		vcsView("String(100)", "i.Name"),
		vcsView("String(10)", "i.N"),
		vcsView("Decimal", "i.Amount"),
		// A declaration a later `create or modify` restates is not judged
		// against the script's sources: it is gone before the build.
		vcsView("String(50)", "i.Name") + strings.Replace(
			strings.TrimPrefix(vcsView("String(100)", "i.Name"), vcsHead), "create view", "create or modify view", 1),
	} {
		t.Run(src[len(vcsHead):], func(t *testing.T) {
			if got := wfgCheck(t, src); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
