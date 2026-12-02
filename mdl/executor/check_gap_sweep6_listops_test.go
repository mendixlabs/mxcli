// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Check-gap sweep 6, f131 f141: `contains` of an object, and `equals` of a
// list, of another entity than the first list's passed check -p, and MxBuild
// 11.16.1 reported CE0024 — the union rule. Every case was measured there.
func TestContainsAndEqualsOperandEntities(t *testing.T) {
	flow := func(params, body string) string {
		return s5Head + "create microflow SA.F (" + params + ") returns Boolean as $R begin " + body + " return $b; end;\n"
	}
	reported := []struct{ name, src string }{
		{"contains a generalization", flow("$L: List of SA.Item, $O: SA.Base", "$b = contains $O in $L;")},
		{"contains an unrelated object", flow("$L: List of SA.Item, $O: SA.Other", "$b = contains $O in $L;")},
		{"equals a generalization list", flow("$A: List of SA.Item, $B: List of SA.Base", "$b = equals $A and $B;")},
		{"equals an unrelated list", flow("$A: List of SA.Item, $B: List of SA.Other", "$b = equals $A and $B;")},
	}
	for _, c := range reported {
		t.Run(c.name, func(t *testing.T) {
			got := mbViolations(t, c.src, "MDL130")
			if len(got) != 1 || !strings.Contains(got[0], "CE0024") {
				t.Errorf("want one MDL130 naming CE0024, got %q", got)
			}
		})
	}
	for _, src := range []string{
		flow("$L: List of SA.Item, $O: SA.Item", "$b = contains $O in $L;"),
		flow("$L: List of SA.Item, $O: SA.Sub", "$b = contains $O in $L;"),
		flow("$A: List of SA.Item, $B: List of SA.Item", "$b = equals $A and $B;"),
		flow("$A: List of SA.Item, $B: List of SA.Sub", "$b = equals $A and $B;"),
	} {
		t.Run(src[len(s5Head):], func(t *testing.T) {
			if got := mbViolations(t, src, "MDL130"); len(got) != 0 {
				t.Errorf("control reported %q", got)
			}
		})
	}
}
