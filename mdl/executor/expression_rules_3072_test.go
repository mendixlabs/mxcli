// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3072 (mendixlabs/mxcli#2136), case A: `<>` is OQL's inequality.
// A Mendix expression spells it `!=`; `if $Q <> 1` passed check and exec and
// mx check (11.12.8) reported CE0117 at the decision. MDL091 is the rule for
// an OQL comparison in an expression.
func TestValidateMicroflow_NotEqualsSpelledAsOQL_3072(t *testing.T) {
	const src = `create microflow M.NotEqual ($Q: Decimal) returns Boolean
begin
  if $Q %s 1 then return true; end if;
  return false;
end;`
	for op, want := range map[string]int{"<>": 1, "!=": 0} {
		prog := parseMDL(t, strings.Replace(src, "%s", op, 1))
		if got := alterFlowRuleCounts(t, prog)["MDL091"]; got != want {
			t.Errorf("`%s`: MDL091 = %d, want %d", op, got, want)
		}
	}
}

// ako/mxcli#3072, case B: the expression rules that need nothing from the
// flow did not run on an alter fragment, so an unparenthesised if-expression
// operand (MDL-IFOPERAND01), `<>` (MDL091) or an unknown function (MDL044) in
// `alter microflow … replace` passed check and exec and failed the build with
// CE0117 (measured 11.12.8). The same declare in create was refused.
func TestValidateAlterFlow_ExpressionRules_3072(t *testing.T) {
	alter := func(expr string) string {
		return `alter microflow M.Step { replace $N with begin declare $N Decimal = ` + expr + `; end; };`
	}
	cases := []struct{ name, expr, rule string }{
		{"if operand", "$Q + if $Q > 0 then $Q else 1", ifOperandRule},
		{"not equals", "if $Q <> 0 then $Q else 1", "MDL091"},
		{"unknown function", "randomInt(5)", "MDL044"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, _ := parseAlterFlow(t, alter(tc.expr))
			if got := alterFlowRuleCounts(t, prog)[tc.rule]; got != 1 {
				t.Errorf("%s = %d, want 1 for %q", tc.rule, got, tc.expr)
			}
		})
	}
	// Controls: the fixed spellings, and a fragment that reads $Q, which the
	// stored flow declares and the fragment cannot see — no rule that reads
	// the whole flow may run on it.
	for _, expr := range []string{"$Q + (if $Q > 0 then $Q else 1)", "if $Q != 0 then $Q else 1", "round($Q)"} {
		prog, _ := parseAlterFlow(t, alter(expr))
		if got := alterFlowRuleCounts(t, prog); len(got) != 0 {
			t.Errorf("%q: want no violations, got %v", expr, got)
		}
	}
}
