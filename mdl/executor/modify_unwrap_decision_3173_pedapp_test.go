// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3173: `create or modify microflow` of a flow whose decision is no
// longer needed — the script states one of its branches alone — was refused
// under `mdl 1`, because both branches end in a return: "the splice takes out
// a decision only of the shape `alter … insert` puts in". With nothing after
// the decision, keeping one path and dropping the other changes no other
// path, so the decision is taken out and the kept path stays as stored: same
// element IDs, same positions.

const unwrapFlow = `mdl 1;
create or modify microflow MyFirstModule.Unwrap3173 ($UseA: Boolean)
begin
  @start(100, 458)
  @position(225, 458)
  @anchor(true: (from: right), false: (from: bottom))
  @caption 'Use A?'
  if $UseA then
    @position(400, 458)
    log info node 'X' 'a';
    @position(540, 458)
    return;
  else
    @position(225, 588)
    @anchor(from: bottom, to: top)
    log info node 'X' 'b';
    @position(225, 698)
    @anchor(to: top)
    return;
  end if;
end;`

func TestCreateOrModify_UnwrapDecision(t *testing.T) {
	for _, tc := range []struct {
		name       string
		keep       string
		kept, gone model.Point
	}{
		{"then", "log info node 'X' 'a';", model.Point{X: 400, Y: 458}, model.Point{X: 225, Y: 588}},
		{"else", "log info node 'X' 'b';", model.Point{X: 225, Y: 588}, model.Point{X: 400, Y: 458}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, out, _ := openPedAppCopy(t)
			if err := afRun(t, exec, unwrapFlow); err != nil {
				t.Fatalf("setup: %v\n%s", err, out.String())
			}
			at := map[model.Point]model.ID{}
			for id, p := range flowObjectIDs(loopEditFlowOf(t, exec, "Unwrap3173").ObjectCollection) {
				at[p] = id
			}
			out.Reset()
			src := "mdl 1;\ncreate or modify microflow MyFirstModule.Unwrap3173 ($UseA: Boolean)\nbegin\n  " + tc.keep + "\nend;"
			if err := afRun(t, exec, src); err != nil {
				t.Fatalf("unwrap refused: %v\n%s", err, out.String())
			}
			if !strings.Contains(out.String(), "spliced") {
				t.Errorf("want the decision spliced out, got:\n%s", out.String())
			}
			mf := loopEditFlowOf(t, exec, "Unwrap3173")
			after := flowObjectIDs(mf.ObjectCollection)
			if p, ok := after[at[tc.kept]]; !ok || p != tc.kept {
				t.Errorf("the kept activity lost its ID or moved: %v (ok=%v)", p, ok)
			}
			if _, ok := after[at[tc.gone]]; ok {
				t.Errorf("the other path's activity is still there")
			}
			for _, obj := range mf.ObjectCollection.Objects {
				if _, ok := obj.(*microflows.ExclusiveSplit); ok {
					t.Errorf("the decision is still there")
				}
			}
			if d := describeFlow(t, exec, "Unwrap3173"); strings.Contains(d, "if $UseA") {
				t.Errorf("describe still prints the decision:\n%s", d)
			}
		})
	}
}
