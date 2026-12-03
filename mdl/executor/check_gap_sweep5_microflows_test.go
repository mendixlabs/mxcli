// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 5, batch A (f104 f105 f108 f110 f120): each passed check -p,
// and MxBuild 11.16.1 rejected the project (f120: exec refused it). Every case
// below was measured there, one project per case.

const s5Head = `mdl 1;
create module SA;
create persistent entity SA.Base ( N: String(10) );
create persistent entity SA.Item extends SA.Base ( Name: String(100), Qty: Integer );
create persistent entity SA.Sub extends SA.Item ( X: String(10) );
create persistent entity SA.Other ( L: String(10) );
create persistent entity SA.Doc extends System.FileDocument ( T: String(10) );
`

func s5Flow(params, body string) string {
	return s5Head + "create microflow SA.F (" + params + ") begin " + body + " end;\n"
}

func TestMicroflowOperandEntities(t *testing.T) {
	reported := []struct{ name, src, want string }{
		{"add a generalization", s5Flow("$L: List of SA.Item, $O: SA.Base", "add $O to $L;"), "CE0117"},
		{"add an unrelated object", s5Flow("$L: List of SA.Item, $O: SA.Other", "add $O to $L;"), "CE0117"},
		{"add an unrelated list", s5Flow("$L: List of SA.Item, $O: List of SA.Other", "add $O to $L;"), "CE0117"},
		{"remove an unrelated object", s5Flow("$L: List of SA.Item, $O: SA.Other", "remove $O from $L;"), "CE0117"},
		{"union with a generalization", s5Flow("$A: List of SA.Item, $B: List of SA.Base", "$U = union $A with $B;"), "CE0024"},
		{"union with an unrelated list", s5Flow("$A: List of SA.Item, $B: List of SA.Other", "$U = union $A with $B;"), "CE0024"},
		{"intersect with an unrelated list", s5Flow("$A: List of SA.Item, $B: List of SA.Other", "$U = intersect $A with $B;"), "CE0024"},
		{"subtract an unrelated list", s5Flow("$A: List of SA.Item, $B: List of SA.Other", "$U = subtract $B from $A;"), "CE0024"},
		{"download an ordinary object", s5Flow("$F: SA.Item", "download file $F;"), "CE0480"},
		{"change a list", s5Flow("$L: List of SA.Item", "change $L (Qty = 1);"), "is a list (List of SA.Item), not an object"},
		{"change a retrieved list", s5Flow("", "retrieve $L from SA.Item; change $L (Qty = 1);"), "is a list (List of SA.Item), not an object"},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			got := mbViolations(t, c.src, "MDL130")
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Errorf("want one MDL130 containing %q, got %q", c.want, got)
			}
		})
	}
	accepted := []string{
		s5Flow("$L: List of SA.Item, $O: SA.Item", "add $O to $L;"),
		s5Flow("$L: List of SA.Item, $O: SA.Sub", "add $O to $L;"),
		s5Flow("$A: List of SA.Item, $B: List of SA.Item", "$U = union $A with $B;"),
		s5Flow("$A: List of SA.Item, $B: List of SA.Sub", "$U = union $A with $B;"),
		s5Flow("$F: System.FileDocument", "download file $F;"),
		s5Flow("$F: System.Image", "download file $F;"),
		s5Flow("$F: SA.Doc", "download file $F;"),
		s5Flow("", "retrieve $I from SA.Item first; change $I (Qty = 1);"),
	}
	for _, src := range accepted {
		t.Run(src[len(s5Head):], func(t *testing.T) {
			if got := mbViolations(t, src, "MDL130"); len(got) != 0 {
				t.Errorf("control reported %q", got)
			}
		})
	}
}

// f110: a database retrieve sorted by an attribute the entity (or an entity it
// extends) does not have — CE1613.
func TestRetrieveSortMember(t *testing.T) {
	for name, src := range map[string]string{
		"missing":             s5Flow("", "retrieve $L from SA.Item sort by Nope asc;"),
		"specialization only": s5Flow("", "retrieve $L from SA.Item sort by X asc;"),
	} {
		t.Run(name, func(t *testing.T) {
			if got := wfgCheck(t, src); !strings.Contains(got, "CE1613") || !strings.Contains(got, "sort by") {
				t.Errorf("check -p must report the sort member, reported:\n%s", got)
			}
		})
	}
	for _, src := range []string{
		s5Flow("", "retrieve $L from SA.Item sort by Name asc;"),
		s5Flow("", "retrieve $L from SA.Sub sort by N asc;"),
	} {
		t.Run(src[len(s5Head):], func(t *testing.T) {
			if got := wfgCheck(t, src); got != "" {
				t.Errorf("control must pass check -p, reported:\n%s", got)
			}
		})
	}
}
