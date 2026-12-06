// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2851: the side a branch's last flow enters its split's closing
// merge by had no MDL. The merge is not written and the branch's last
// statement owns only the side its flow LEAVES by, so a Studio Pro-drawn edge
// into the merge's left side came back on whatever side the builder derived
// from the geometry. An in-place `create or modify` carried the stored value;
// a copy from DESCRIBE lost it. The split's branch entry now takes it:
// `@anchor(true: (merge: left))`, `@anchor(B: (merge: bottom))` on a CASE.

// mergeEntrySides returns, per merge in the built flow, the
// DestinationConnectionIndex of every flow entering it from an activity.
func mergeEntrySides(fb *flowBuilder) []int {
	merges := map[model.ID]bool{}
	activities := map[model.ID]bool{}
	for _, o := range fb.objects {
		switch o.(type) {
		case *microflows.ExclusiveMerge:
			merges[o.GetID()] = true
		case *microflows.ActionActivity:
			activities[o.GetID()] = true
		}
	}
	var out []int
	for _, f := range fb.flows {
		if merges[f.DestinationID] && activities[f.OriginID] {
			out = append(out, f.DestinationConnectionIndex)
		}
	}
	return out
}

const ifMergeBody = `
  if true then
    log info node 'T' 'then';
  else
    log info node 'T' 'else';
  end if;
  log info node 'T' 'after';`

func TestBranchMergeAnchor_IfBranchesEnterTheMergeWhereStated(t *testing.T) {
	plain := mergeEntrySides(buildFlowFromMDL(t, ifMergeBody))
	if len(plain) != 2 {
		t.Fatalf("want two branch tails into the merge, got %v", plain)
	}
	// Control: the stated sides are not what the builder draws anyway.
	if plain[0] == AnchorBottom || plain[1] == AnchorRight {
		t.Fatalf("control: the builder already draws %v, so this cannot tell", plain)
	}
	fb := buildFlowFromMDL(t, "  @anchor(true: (merge: bottom), false: (merge: right))"+ifMergeBody)
	if len(fb.errors) > 0 {
		t.Fatalf("build errors: %v", fb.errors)
	}
	if got := mergeEntrySides(fb); len(got) != 2 || got[0] != AnchorBottom || got[1] != AnchorRight {
		t.Errorf("branch tails enter the merge at %v, want [bottom right] = [%d %d] as written", got, AnchorBottom, AnchorRight)
	}
}

func TestBranchMergeAnchor_CaseOutcomeEntersTheMergeWhereStated(t *testing.T) {
	const body = `
  case $E
    when A then
      log info node 'T' 'a';
    when B then
      log info node 'T' 'b';
  end case;
  log info node 'T' 'after';`
	plain := mergeEntrySides(buildFlowFromMDL(t, body))
	if len(plain) != 2 || plain[1] == AnchorRight {
		t.Fatalf("control: want two tails, B's not already right; got %v", plain)
	}
	got := mergeEntrySides(buildFlowFromMDL(t, "  @anchor(B: (merge: right))"+body))
	if len(got) != 2 || got[1] != AnchorRight {
		t.Errorf("B's tail enters the merge at %v, want right (%d) as written", got, AnchorRight)
	}
	if got[0] != plain[0] {
		t.Errorf("A's tail moved from %d to %d; only B was stated", plain[0], got[0])
	}
}

// Describe -> copy keeps the side, through the canonical description: the
// stored edge enters at a side the builder would not choose, so the copy must
// state it. The control is the in-place flow itself, created with the side
// stated; dropping `merge:` from its description moves the edge.
func TestBranchMergeAnchor_DescribeCopyKeepsTheMergeSide(t *testing.T) {
	exec, out := describeExecutor(t)
	run(t, exec, `create enumeration MyFirstModule.Kind2851 (A 'A', B 'B');`)
	for _, tc := range []struct{ name, src, want string }{
		{"MyFirstModule.If2851", `create microflow MyFirstModule.If2851 ($C: Boolean) returns Boolean
begin
  @anchor(true: (merge: bottom))
  if $C then
    log info node 'T' 'then';
  else
    log info node 'T' 'else';
  end if;
  return true;
end;`, "merge: bottom)"},
		{"MyFirstModule.Case2851", `create microflow MyFirstModule.Case2851 ($E: MyFirstModule.Kind2851) returns Boolean
begin
  @anchor(B: (merge: right))
  case $E
    when A then
      log info node 'T' 'a';
    when B then
      log info node 'T' 'b';
  end case;
  return true;
end;`, "merge: right)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run(t, exec, tc.src)
			want := fullGeometry(t, exec, "microflow", tc.name)

			mdl := describeText(t, exec, out, "describe microflow "+tc.name+";")
			if !strings.Contains(mdl, tc.want) {
				t.Fatalf("description lacks %q:\n%s", tc.want, mdl)
			}
			copyName := tc.name + "Copy"
			script := strings.Replace(withoutGrant(mdl), "microflow "+tc.name+" ", "microflow "+copyName+" ", 1)
			run(t, exec, script)
			sameGeometry(t, "a copy from the description", want, fullGeometry(t, exec, "microflow", copyName))

			// Control: without the merge side the copy lands elsewhere.
			var kept []string
			for _, line := range strings.Split(strings.Replace(script, copyName, copyName+"X", 1), "\n") {
				if !strings.Contains(line, tc.want) {
					kept = append(kept, line)
				}
			}
			stripped := strings.Join(kept, "\n")
			if strings.Contains(stripped, "merge:") {
				t.Fatalf("control script still states a merge side:\n%s", stripped)
			}
			run(t, exec, stripped)
			if strings.Join(fullGeometry(t, exec, "microflow", copyName+"X"), "\n") == strings.Join(want, "\n") {
				t.Fatal("control: the copy without `merge:` kept the side too, so this cannot tell")
			}

			// Re-describing the copy says the same thing.
			if again := describeText(t, exec, out, "describe microflow "+copyName+";"); !strings.Contains(again, tc.want) {
				t.Errorf("the copy's description lacks %q:\n%s", tc.want, again)
			}
		})
	}
}
