// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// A flow whose body falls through to its end — no `return` as its last
// statement — gets its end event where the builder draws a fall-through end,
// half a step from where it draws an explicit `return`. Describe printed that
// end as an explicit `return;`, which re-executed lands half a step off, so
// it pinned the end with an @position, and `layout flows`, which
// rebuilds from the description, reported the end as moved on every such flow
// mxcli itself had written (RoosterV2: 61 of 125 flows in one module).
//
// Describe now leaves such an end implicit: the description is the body as it
// was written, re-executing it reproduces the stored flow, and layout finds
// nothing to move. The controls are the two ends that are not a fall-through
// end: an explicit `return;` keeps being printed (unpinned, it is where an
// explicit return is drawn), and an end placed by hand keeps its `return;`
// and its @position.

var implicitEndCases = []struct {
	name, flow string
	// trailingReturn is whether the canonical description ends the body with
	// an explicit return statement.
	trailingReturn bool
	// pinned is the @position line the description must keep, if any.
	pinned string
}{
	{
		name: "a void flow that falls through",
		flow: `create or modify microflow MyFirstModule.ImplicitEndPlain ($Q: String)
begin
  log info node 'Ie' 'one';
  log info node 'Ie' 'two';
end;`,
	},
	{
		name: "a void flow whose last statement is an if",
		flow: `create or modify microflow MyFirstModule.ImplicitEndIf ($Q: String)
begin
  if $Q = '' then
    log info node 'Ie' 'empty';
  end if;
end;`,
	},
	{
		name: "a void flow with a guard return before the end",
		flow: `create or modify microflow MyFirstModule.ImplicitEndGuard ($Q: String)
begin
  if $Q = '' then
    log info node 'Ie' 'empty';
    return;
  end if;
  log info node 'Ie' 'done';
end;`,
	},
	{
		name: "a flow that returns its declared variable by falling through",
		flow: `create or modify microflow MyFirstModule.ImplicitEndAs ($Q: String) returns Integer as $N
begin
  declare $N Integer = 1;
  log info node 'Ie' 'one';
end;`,
	},
	{
		name:           "control: an explicit return",
		flow:           "create or modify microflow MyFirstModule.ImplicitEndExplicit ($Q: String)\nbegin\n  log info node 'Ie' 'one';\n  return;\nend;",
		trailingReturn: true,
	},
	{
		name:           "control: an end placed by hand",
		flow:           "create or modify microflow MyFirstModule.ImplicitEndHand ($Q: String)\nbegin\n  log info node 'Ie' 'one';\n  @position(900, 400)\n  return;\nend;",
		trailingReturn: true,
		pinned:         "@position(900, 400)",
	},
}

func flowNameOf(src string) string {
	rest := src[strings.Index(src, "microflow ")+len("microflow "):]
	return rest[:strings.IndexAny(rest, " (")]
}

// lastBodyStatement is the last statement line before the description's
// closing `end;`.
func lastBodyStatement(mdl string) string {
	lines := strings.Split(mdl, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "end;" {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if s := strings.TrimSpace(lines[j]); s != "" {
				return s
			}
		}
	}
	return ""
}

func TestDescribe_FallThroughEndIsLeftImplicit(t *testing.T) {
	exec, out := describeExecutor(t)
	for _, c := range implicitEndCases {
		t.Run(c.name, func(t *testing.T) {
			name := flowNameOf(c.flow)
			run(t, exec, "mdl 1;\n"+c.flow)
			before := fullGeometry(t, exec, "microflow", name)

			mdl := describeText(t, exec, out, "describe microflow "+name+";")
			got := layoutLines(mdl)
			if c.pinned == "" && len(got) > 0 {
				t.Errorf("describe pins a flow mxcli laid out itself:\n  %s\n--- describe ---\n%s", strings.Join(got, "\n  "), mdl)
			}
			if c.pinned != "" && !strings.Contains(mdl, c.pinned) {
				t.Errorf("describe lost the hand-placed end %s:\n%s", c.pinned, mdl)
			}
			last := lastBodyStatement(mdl)
			if hasReturn := strings.HasPrefix(last, "return"); hasReturn != c.trailingReturn {
				t.Errorf("trailing return = %v, want %v (last statement %q):\n%s", hasReturn, c.trailingReturn, last, mdl)
			}

			res, err := exec.LayoutFlow("microflow", flowQN(name), true)
			if err != nil || res.Refused != "" {
				t.Fatalf("layout: %v %s", err, res.Refused)
			}
			if c.pinned == "" && (res.Moved != 0 || res.Flows != 0) {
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
