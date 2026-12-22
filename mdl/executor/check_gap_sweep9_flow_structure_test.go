// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// Check-gap sweep 9, f201 f202 f203 f204: each passed check -p, and MxBuild
// 11.16.1 rejected the project. Every case below, reported and control, was
// measured there, one project per case.

const s9Head = `mdl 1;
create module S9;
create persistent entity S9.Item ( Qty: Integer );
create persistent entity S9.O ( N: String(10) );
create association S9.Item_O from S9.Item to S9.O;
create nanoflow S9.NF () begin end;
`

// s9Errors is what `check` reports as errors for a script; the rules need no
// project.
func s9Errors(t *testing.T, src string) string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	var out []string
	for _, v := range ValidateProgram(prog, "") {
		if v.Severity == linter.SeverityError {
			out = append(out, v.RuleID+": "+v.Message)
		}
	}
	return strings.Join(out, "\n")
}

func TestSweep9FlowStructureGaps(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"break in a microflow", s9Head + "create microflow S9.M () begin break; end;", "MDL134"},
		{"break in an if, outside a loop", s9Head + "create microflow S9.M ($N: Integer) begin if $N > 1 then break; end if; end;", "CE0025"},
		{"continue in a microflow", s9Head + "create microflow S9.M () begin continue; end;", "CE0048"},
		{"break in a nanoflow", s9Head + "create nanoflow S9.N () begin break; end;", "MDL134"},
		{"continue in a nanoflow if", s9Head + "create nanoflow S9.N ($N: Integer) begin if $N > 1 then continue; end if; end;", "CE0048"},
		{"call nanoflow in a microflow", s9Head + "create microflow S9.M () begin call nanoflow S9.NF (); end;", "MDL135"},
		{"call nanoflow in a microflow loop", s9Head + "create microflow S9.M ($L: List of S9.Item) begin loop $x in $L begin call nanoflow S9.NF (); end loop; end;", "MDL135"},
		{"retrieve from a list parameter", s9Head + "create microflow S9.M ($L: List of S9.Item) begin retrieve $Os from $L/S9.Item_O; end;", "MDL136"},
		{"retrieve from a database list", s9Head + "create microflow S9.M () begin retrieve $L from S9.Item; retrieve $Os from $L/S9.Item_O; end;", "MDL136"},
		{"retrieve from a created list", s9Head + "create microflow S9.M () begin $L = create list of S9.Item; retrieve $Os from $L/S9.Item_O; end;", "MDL136"},
		{"retrieve from a list in a nanoflow", s9Head + "create nanoflow S9.N ($L: List of S9.Item) begin retrieve $Os from $L/S9.Item_O; end;", "MDL136"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			if got := s9Errors(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("check must report %s, reported:\n%s", c.want, got)
			}
		})
	}
	controls := []struct{ name, src string }{
		{"break in an if in a loop", s9Head + "create microflow S9.M ($L: List of S9.Item) begin loop $x in $L begin if $x/Qty > 1 then break; end if; end loop; end;"},
		{"continue in a while", s9Head + "create microflow S9.M ($N: Integer) begin declare $I Integer = 0; while $I < $N begin set $I = $I + 1; continue; end while; end;"},
		{"call nanoflow in a nanoflow", s9Head + "create nanoflow S9.N () begin call nanoflow S9.NF (); end;"},
		{"retrieve from an object parameter", s9Head + "create microflow S9.M ($I: S9.Item) begin retrieve $Os from $I/S9.Item_O; end;"},
		{"retrieve from a first object", s9Head + "create microflow S9.M () begin retrieve $I from S9.Item first; retrieve $Os from $I/S9.Item_O; end;"},
	}
	for _, c := range controls {
		t.Run("control "+c.name, func(t *testing.T) {
			if got := s9Errors(t, c.src); strings.Contains(got, "MDL134") || strings.Contains(got, "MDL135") || strings.Contains(got, "MDL136") {
				t.Errorf("check must accept this, reported:\n%s", got)
			}
		})
	}
}
