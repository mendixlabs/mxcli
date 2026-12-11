// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// A guard directly before the flow's end — `if c then … return a; end if;
// return b;` — builds a split whose false flow goes straight to an end event.
// The builder draws that end on the split's centre line, straight on to the
// right, and the guard's own return below it. Describe read every split whose
// false flow ends at once as an if/else, which the builder draws the other way
// round, so it pinned both ends and an anchor, and `layout flows` reported both
// ends and their flows as moved (RoosterV2: 17 of 125 flows in one module,
// every one written as a guard).
//
// Describe now reads such a split as a guard when its false flow leaves it the
// way a guard's continuation does (flowLooksLikeGuardContinuation), as it
// already did when the false flow led to an activity. The control is the
// if/else the builder draws for `if … else`: its false end sits below the
// split, and it is still described as an if/else.

var guardReturnCases = []struct {
	name, flow string
	// hasElse is whether the canonical description spells an else.
	hasElse bool
}{
	{
		name: "a guard returning a value before the final return",
		flow: `create or modify microflow MyFirstModule.GuardRetValue ($Q: String) returns String
begin
  if $Q = '' then
    return 'empty';
  end if;
  return 'full';
end;`,
	},
	{
		name: "a guard with work before its return, then the final return",
		flow: `create or modify microflow MyFirstModule.GuardRetWork ($Q: String) returns String
begin
  if $Q = '' then
    log info node 'Gr' 'empty';
    return 'empty';
  end if;
  return 'full';
end;`,
	},
	{
		name: "a void guard directly before the end the body falls through to",
		flow: `create or modify microflow MyFirstModule.GuardRetVoid ($Q: String)
begin
  log info node 'Gr' 'start';
  if $Q = '' then
    log info node 'Gr' 'empty';
    return;
  end if;
end;`,
	},
	{
		name:    "control: an if/else whose branches both return",
		flow:    "create or modify microflow MyFirstModule.GuardRetElse ($Q: String) returns String\nbegin\n  if $Q = '' then\n    return 'empty';\n  else\n    return 'full';\n  end if;\nend;",
		hasElse: true,
	},
}

func TestDescribe_GuardBeforeTheEndIsAGuard(t *testing.T) {
	exec, out := describeExecutor(t)
	for _, c := range guardReturnCases {
		t.Run(c.name, func(t *testing.T) {
			name := flowNameOf(c.flow)
			run(t, exec, "mdl 1;\n"+c.flow)
			before := fullGeometry(t, exec, "microflow", name)

			mdl := describeText(t, exec, out, "describe microflow "+name+";")
			if got := layoutLines(mdl); len(got) > 0 {
				t.Errorf("describe pins a flow mxcli laid out itself:\n  %s\n--- describe ---\n%s", strings.Join(got, "\n  "), mdl)
			}
			if hasElse := strings.Contains(mdl, "\n  else\n"); hasElse != c.hasElse {
				t.Errorf("else = %v, want %v:\n%s", hasElse, c.hasElse, mdl)
			}

			res, err := exec.LayoutFlow("microflow", flowQN(name), true)
			if err != nil || res.Refused != "" {
				t.Fatalf("layout: %v %s", err, res.Refused)
			}
			if res.Moved != 0 || res.Flows != 0 {
				t.Errorf("layout flows would move %d object(s) and %d flow(s) of a flow mxcli laid out", res.Moved, res.Flows)
			}

			run(t, exec, withoutGrant(mdl))
			sameGeometry(t, "re-executing the description", before, fullGeometry(t, exec, "microflow", name))
			if again := describeText(t, exec, out, "describe microflow "+name+";"); again != mdl {
				t.Errorf("describe is not stable across its own re-execution:\nfirst:\n%s\nagain:\n%s", mdl, again)
			}
		})
	}
}
