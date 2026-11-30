// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2685: an `if` with no @caption and a compound or long condition is
// reported, because mxcli would caption the decision with the whole condition.
func TestDecisionCaption_VerboseConditionWithoutCaption(t *testing.T) {
	for _, body := range []string{
		"declare $S String = '';\nif $S != empty and length($S) >= 2 then\n  return;\nend if;",
		// an elsif arm is a decision of its own
		"declare $S String = '';\n@caption 'Empty?'\nif $S = empty then\n  return;\nelsif length($S) > 10 or length($S) < 3 then\n  return;\nend if;",
		// inside a loop body too
		"declare $L List of System.User = empty;\nloop $U in $L begin\n  if $U/Name = empty or $U/Active = false then\n    continue;\n  end if;\nend loop;",
	} {
		if out := checkMicroflowBodyForTest(t, body); !strings.Contains(out, decisionCaptionRule) {
			t.Errorf("want %s for\n%s\ngot:\n%s", decisionCaptionRule, body, out)
		}
	}
	// CONTROLS: a phrase, a deliberately empty caption, and a short condition.
	for _, body := range []string{
		"declare $S String = '';\n@caption 'Has text?'\nif $S != empty and length($S) >= 2 then\n  return;\nend if;",
		"declare $S String = '';\n@caption ''\nif $S != empty and length($S) >= 2 then\n  return;\nend if;",
		"declare $N Integer = 0;\nif $N > 0 then\n  return;\nend if;",
		"declare $S String = '';\n@caption 'Empty?'\nif $S = empty then\n  return;\n@caption 'Odd length?'\nelsif length($S) > 10 or length($S) < 3 then\n  return;\nend if;",
	} {
		if out := checkMicroflowBodyForTest(t, body); strings.Contains(out, decisionCaptionRule) {
			t.Errorf("did not want %s for\n%s\ngot:\n%s", decisionCaptionRule, body, out)
		}
	}
}

// Nanoflows run the same per-statement hook.
func TestDecisionCaption_Nanoflow(t *testing.T) {
	vs := nanoflowViolations(t, "declare $S String = '';\nif $S != empty and length($S) >= 2 then\n  return;\nend if;")
	for _, v := range vs {
		if v.RuleID == decisionCaptionRule {
			return
		}
	}
	t.Errorf("nanoflow: want %s, got %+v", decisionCaptionRule, vs)
}
