// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#2958 (mendixlabs/mxcli#2070): a guard decision added in front of a
// flow, written as describe prints the result — the old flow inside the true
// branch — was refused with "a node inside the Return at (320, 200) is moved".
// canonicalFlow pulls a returning else out after the if, which hid the stored
// activities inside the new branch, and the diff then took the declared
// `return 'off'` for the stored `return $Result`. The flat spelling (empty true
// branch, old flow after `end if`) spliced, but could not be re-run on its own
// result. Both spellings are one graph.

const guardStep1 = `mdl 1;
create microflow MyFirstModule.Sale_Helper ($Input: String) returns String as $Out
begin
  @start(0, 200)
  @position(150, 200)
  return $Input;
end;

create microflow MyFirstModule.Sale_Process (
  @position(0, 80)
  $Input: String
) returns String as $Out
begin
  @start(0, 200)
  @position(150, 200)
  $Result = call microflow MyFirstModule.Sale_Helper(Input = $Input)%s;
  @position(320, 200)
  return $Result;
end;`

const guardOnError = ` on error without rollback begin
    @position(150, 330)
    return 'error';
  end error`

const guardNested = `mdl 1;
create or modify microflow MyFirstModule.Sale_Process (
  @position(-160, 80)
  $Input: String
) returns String as $Out
begin
  @start(-160, 200)
  @position(0, 200)
  @anchor(true: (from: right), false: (from: bottom))
  @caption 'Enabled?'
  if false then
    @position(150, 200)
    $Result = call microflow MyFirstModule.Sale_Helper(Input = $Input)%s;
    @position(320, 200)
    return $Result;
  else
    @position(0, 330)
    @anchor(to: top)
    return 'off';
  end if;
end;`

const guardFlat = `mdl 1;
create or modify microflow MyFirstModule.Sale_Process (
  @position(-160, 80)
  $Input: String
) returns String as $Out
begin
  @start(-160, 200)
  @position(0, 200)
  @anchor(true: (from: right), false: (from: bottom))
  @caption 'Enabled?'
  if false then
  else
    @position(0, 330)
    @anchor(to: top)
    return 'off';
  end if;
  @position(150, 200)
  $Result = call microflow MyFirstModule.Sale_Helper(Input = $Input)%s;
  @position(320, 200)
  return $Result;
end;`

func guardScript(tmpl string, handler bool) string {
	h := ""
	if handler {
		h = guardOnError
	}
	return strings.Replace(tmpl, "%s", h, 1)
}

func TestGuardInFrontSplicesInEitherSpelling(t *testing.T) {
	for _, handler := range []bool{true, false} {
		name := "plain call"
		if handler {
			name = "call with an error handler"
		}
		t.Run(name, func(t *testing.T) {
			for _, order := range [][2]string{{"nested", "flat"}, {"flat", "nested"}} {
				t.Run(order[0]+" first", func(t *testing.T) {
					exec, out, _ := openPedAppCopy(t)
					if err := agreeExec(t, exec, guardScript(guardStep1, handler)); err != nil {
						t.Fatalf("setup: %v\n%s", err, out.String())
					}
					before := flowObjectIDs(loopEditFlowOf(t, exec, "Sale_Process").ObjectCollection)
					spelled := map[string]string{"nested": guardScript(guardNested, handler), "flat": guardScript(guardFlat, handler)}

					first := spelled[order[0]]
					if prog, errs := visitor.Build(first); len(errs) > 0 {
						t.Fatal(errs[0])
					} else {
						for _, v := range exec.CheckFlowVerdicts(prog) {
							t.Errorf("check -p predicts a refusal: %s", v.Message)
						}
					}
					out.Reset()
					if err := agreeExec(t, exec, first); err != nil {
						t.Fatalf("the %s spelling is refused: %v\n%s", order[0], err, out.String())
					}
					if !strings.Contains(out.String(), "Modified microflow: MyFirstModule.Sale_Process (spliced:") {
						t.Errorf("want a splice, got:\n%s", out.String())
					}
					// The stored activities are moved, not rebuilt: every one keeps its $ID.
					after := flowObjectIDs(loopEditFlowOf(t, exec, "Sale_Process").ObjectCollection)
					var gone []model.ID
					for id := range before {
						if _, ok := after[id]; !ok {
							gone = append(gone, id)
						}
					}
					if len(gone) != 0 {
						t.Errorf("%d stored object(s) rebuilt instead of moved", len(gone))
					}

					// Both spellings, and the first one again, are the flow as it now stands.
					for _, again := range []string{order[0], order[1], order[0]} {
						out.Reset()
						if err := agreeExec(t, exec, spelled[again]); err != nil {
							t.Fatalf("re-running the %s spelling is refused: %v\n%s", again, err, out.String())
						}
						if !strings.Contains(out.String(), "Unchanged") {
							t.Errorf("re-running the %s spelling wrote again:\n%s", again, out.String())
						}
					}
				})
			}
		})
	}
}

// The issue's other spelling: the handler's return drawn from its bottom to
// the top of the end event, which the stored flow does not have. The splice
// moves nodes and does not redraw connectors, so it is still refused — but by
// naming that return's redrawn connector, not "a node inside the Return at
// (320, 200)", which has no inner nodes and is not what changed.
func TestGuardInFrontRefusalNamesTheRedrawnHandlerReturn(t *testing.T) {
	anchored := strings.Replace(guardOnError, "    return 'error';", "    @anchor(from: bottom, to: top)\n    return 'error';", 1)
	for _, tmpl := range map[string]string{"nested": guardNested, "flat": guardFlat} {
		exec, out, _ := openPedAppCopy(t)
		if err := agreeExec(t, exec, guardScript(guardStep1, true)); err != nil {
			t.Fatalf("setup: %v\n%s", err, out.String())
		}
		script := strings.Replace(tmpl, "%s", anchored, 1)
		out.Reset()
		err := agreeExec(t, exec, script)
		if err == nil {
			t.Fatalf("want a refusal, got:\n%s", out.String())
		}
		msg := err.Error() + out.String()
		if !strings.Contains(msg, "the connectors of the Return at (150, 330) are redrawn") {
			t.Errorf("want the handler return's connectors named, got: %v\n%s", err, out.String())
		}
		if strings.Contains(msg, "a node inside the Return") {
			t.Errorf("the refusal still blames a node inside a return: %v", err)
		}
	}
}
