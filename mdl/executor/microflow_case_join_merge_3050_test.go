// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3050 (upstream mendixlabs/mxcli#2121): case branches that `join`
// a named merge describe as one multi-value `when` with an empty body, the
// merge printed as the case's `@merge(x, y)`. Rebuilt, that `when` put a merge
// of its own (at 370;250) between the split and the case's merge, so the
// graph and its layout differed from what was described. A multi-value
// outcome whose destination is already a merge needs no merge of its own: its
// value flows go to it directly, as the stored flow had them.
func TestCaseMultiValueEmptyBranchGoesStraightToTheMerge_3050(t *testing.T) {
	for _, src := range []string{
		// the described form
		`create microflow M.F ($Color: enum M.Color) returns Integer
begin
  @merge(400, 320)
  case $Color
    when Red then
      return 1;
    when Green, Blue, (empty) then
  end case;
  return 2;
end;`,
		// a multi-value branch joining a named merge
		`create microflow M.F ($Color: enum M.Color) returns Integer
begin
  case $Color
    when Red then
      return 1;
    when Green, Blue, (empty) then
      join other;
  end case;
  merge other;
  return 2;
end;`,
	} {
		oc := buildMicroflowFromMDL(t, src)
		merges := 0
		for _, obj := range oc.Objects {
			if _, ok := obj.(*microflows.ExclusiveMerge); ok {
				merges++
			}
		}
		if merges != 1 {
			t.Errorf("%d merges, want the case's one:\n%s", merges, src)
		}
	}
}
