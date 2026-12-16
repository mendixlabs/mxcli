// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Automatic placement put activities on top of each other inside nested
// blocks: lint MPR008 "(unnamed) (1370,830) and (unnamed) (1360,880) overlap",
// twice per flow, on two generated flows (ako/mxcli#2796). An IF was measured
// as if centred on the line, but its ELSE (or, without one, its TRUE body)
// hangs wholly below it. An enclosing IF placed its own ELSE from that height,
// so it came up short by the nested ELSE: with two levels of nesting the rows
// stood 50px apart, less than an activity is high — the reporter's pair, 10px
// across and 50px down. A loop holding such an IF was sized from the same short
// height, so in a loop body it ended above its own content (MPR011). These are
// the shapes that do it, in every place the builder puts a run, loop bodies
// included.
var nestedElseShapes = []struct{ name, body string }{
	{"an if/else in an if/else in the TRUE body, an ELSE row under it", `
  if $Flag then
    if $Other then
      if $Flag then
        log info node 'M' 'a';
      else
        log info node 'M' 'b';
      end if;
    else
      log info node 'M' 'c';
    end if;
  else
    log info node 'M' 'd';
    log info node 'M' 'e';
    log info node 'M' 'f';
  end if;`},
	{"ifs without else in the TRUE body, an ELSE row under them", `
  if $Flag then
    if $Other then
      if $Flag then
        log info node 'M' 'a';
      end if;
    end if;
  else
    log info node 'M' 'd';
    log info node 'M' 'e';
    log info node 'M' 'f';
  end if;`},
	{"an ELSE nested in an ELSE", `
  if $Flag then
    log info node 'M' 'a';
  else
    if $Other then
      log info node 'M' 'b';
    else
      if $Flag then
        log info node 'M' 'c';
      else
        log info node 'M' 'd';
      end if;
    end if;
  end if;
  log info node 'M' 'z';`},
	// The inner loop was measured as short as its IF, so the outer loop's box
	// ended above it: lint MPR011, "lies outside the loop that contains it".
	{"a loop holding an ELSE nested in an ELSE, an if after it", `
  loop $Inner in $Items begin
    if $Flag then
      log info node 'M' 'a';
    else
      if $Other then
        log info node 'M' 'b';
      else
        log info node 'M' 'c';
      end if;
    end if;
  end loop;
  if $Flag then
    log info node 'M' 'd';
  end if;`},
}

func TestNestedElseRowsNeverOverlap_2796(t *testing.T) {
	for _, shape := range nestedElseShapes {
		for _, ctx := range allShapeContexts {
			t.Run(shape.name+" / "+ctx.name, func(t *testing.T) {
				src := handlerShapeFlow(ctx.wrap(shape.body))
				assertNoSharedPlace(t, src, true)
				if escapes := loopEscapes(buildLayout(t, src).Objects); len(escapes) > 0 {
					t.Errorf("objects outside their loop:\n  %s", strings.Join(escapes, "\n  "))
				}
			})
		}
	}
}
