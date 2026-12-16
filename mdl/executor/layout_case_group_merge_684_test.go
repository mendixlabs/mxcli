// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// An outcome of a CASE with several values (`when A, B then`) gets a merge of
// its own, which the values' flows enter before its body. The default lanes put
// that merge 40px left of the body's first activity, centre to centre, so it
// stood on top of it: one of the MPR008 overlaps `layout flows` left behind
// (ako/mxcli#684, "a CASE's multi-value merge on its first activity"). Only
// the CaseSplitColumns style shifted the body clear. These are the shapes, in
// every place the builder puts a run.
var caseGroupMergeShapes = []struct{ name, body string }{
	{"a multi-value first outcome", `
  case $E
    when A, B then
      log info node 'M' 'ab';
    when C then
      log info node 'M' 'c';
  end case;
  log info node 'M' 'after';`},
	{"a multi-value later outcome, the widest", `
  case $E
    when A then
      log info node 'M' 'a';
    when B, C then
      log info node 'M' 'bc';
      log info node 'M' 'bc2';
  end case;
  log info node 'M' 'after';`},
	{"a multi-value outcome beside an if", `
  case $E
    when A then
      if $Flag then
        log info node 'M' 'a1';
      else
        log info node 'M' 'a2';
      end if;
    when B, C then
      log info node 'M' 'bc';
  end case;
  log info node 'M' 'after';`},
	{"a CASE in a branch", `
  if $Flag then
    case $E
      when A, B then
        log info node 'M' 'ab';
      when C then
        log info node 'M' 'c';
    end case;
  else
    log info node 'M' 'x';
  end if;
  log info node 'M' 'after';`},
}

func caseShapeFlow(body string) string {
	return strings.Replace(handlerShapeFlow(body), "($Flag", "($E: M.Kind, $Flag", 1)
}

func TestCaseGroupMergeNeverOverlaps_684(t *testing.T) {
	for _, shape := range caseGroupMergeShapes {
		for _, ctx := range allShapeContexts {
			t.Run(shape.name+" / "+ctx.name, func(t *testing.T) {
				src := caseShapeFlow(ctx.wrap(shape.body))
				assertNoSharedPlace(t, src, true)
				if escapes := loopEscapes(buildLayout(t, src).Objects); len(escapes) > 0 {
					t.Errorf("objects outside their loop:\n  %s", strings.Join(escapes, "\n  "))
				}
			})
		}
	}
}
