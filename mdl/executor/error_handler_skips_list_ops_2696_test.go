// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2696: `$Rows = <action> on error without rollback begin … end
// error; $Row = head $Rows; if $Row != empty then …` — the handler rejoined
// right before the `head`, so on its path $Rows does not exist where the head
// reads it: CE0108 in mx check, nothing from check or exec. A handler that
// carries on is deferred past the statements reading the output its failure
// never produced, but the read check knew no list operation, aggregate or
// cast, and only a `declare` passed the deferral on to the variable it
// computes from the output.

func TestHandlerRejoinsAfterListOperationsOnItsOutput_Issue2696(t *testing.T) {
	for name, body := range map[string]string{
		"head, then an if on its result (the report)": `declare $N Integer = 0;
  $Rows = call microflow M.Sub() on error without rollback begin
    set $N = $N + 1;
  end error;
  $Row = head $Rows;
  if $Row != empty then
    set $N = $N + 10;
  end if;
  return $N;`,
		"count, then a set from it": `declare $N Integer = 0;
  $Rows = call microflow M.Sub() on error without rollback begin
    set $N = $N + 1;
  end error;
  $C = count $Rows;
  set $N = $N + $C;
  return $N;`,
	} {
		// The report's flow declares its result (`returns … as $Since`), and
		// the skip used to move on to a computed variable only in a flow
		// that does not: both are built.
		for _, returns := range []string{"", "returns Integer as $N"} {
			t.Run(name+" / "+map[bool]string{true: "no declared return", false: "declared return"}[returns == ""], func(t *testing.T) {
				fb := buildFlowWithHeader(t, returns, body)
				if got := rejoinTarget(t, fb, "$N + 1"); !isEndEvent(got) {
					t.Errorf("the handler rejoins at %T (%q), want the end: on its path the output it never produced is read", got, changeValue(got))
				}
			})
		}
	}
}

// CONTROL: an output nothing reads leaves the handler rejoining right after
// the action, at the next statement.
func TestHandlerRejoinsRightAfterWhenTheOutputIsUnread_Issue2696(t *testing.T) {
	fb := buildFlowFromMDL(t, `declare $N Integer = 0;
  $Rows = call microflow M.Sub() on error without rollback begin
    set $N = $N + 1;
  end error;
  set $N = $N + 10;
  return $N;`)
	if got := changeValue(rejoinTarget(t, fb, "$N + 1")); got != "$N + 10" {
		t.Errorf("the handler rejoins at %q, want `set $N = $N + 10`", got)
	}
}

func isEndEvent(o microflows.MicroflowObject) bool {
	_, ok := o.(*microflows.EndEvent)
	return ok
}

// buildFlowWithHeader is buildFlowFromMDL with a `returns …` clause.
func buildFlowWithHeader(t *testing.T, returns, body string) *flowBuilder {
	t.Helper()
	prog, errs := visitor.Build("create microflow M.ACT_T() " + returns + "\nbegin\n" + body + "\nend;")
	if len(errs) > 0 {
		t.Fatalf("parsing:\n%s\nerrors: %v", body, errs)
	}
	mf := prog.Statements[0].(*ast.CreateMicroflowStmt)
	fb := &flowBuilder{
		posX: 100, posY: 100, spacing: HorizontalSpacing,
		varTypes: map[string]string{}, declaredVars: map[string]string{},
	}
	fb.buildFlowGraph(mf.Body, mf.ReturnType)
	return fb
}
