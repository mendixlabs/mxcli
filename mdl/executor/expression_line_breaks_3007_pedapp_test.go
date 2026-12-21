// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// mendixlabs/mxcli#2107 (ako/mxcli#3007), the reporter's script: a stored
// one-line condition re-run with each `and` on its own line reported
// "Unchanged microflow" and kept the one-line text.

const lineBreakFlow = `mdl 1;
create or modify microflow MyFirstModule.SUB_IsComplete ($A: String, $B: String) returns Boolean
begin
  return %s;
end;`

func lineBreakReturn(t *testing.T, exec *Executor) string {
	t.Helper()
	for _, obj := range loopEditFlowOf(t, exec, "SUB_IsComplete").ObjectCollection.Objects {
		if e, ok := obj.(*microflows.EndEvent); ok {
			return e.ReturnValue
		}
	}
	t.Fatal("no end event")
	return ""
}

func TestCreateOrModify_AddedLineBreakIsWritten_Issue3007(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	run := func(expr string) string {
		t.Helper()
		out.Reset()
		if err := agreeExec(t, exec, strings.Replace(lineBreakFlow, "%s", expr, 1)); err != nil {
			t.Fatalf("exec: %v\n%s", err, out.String())
		}
		return out.String()
	}
	run("$A != empty and $B != empty")

	wrapped := "$A != empty\n    and $B != empty"
	if got := run(wrapped); strings.Contains(got, "Unchanged") {
		t.Errorf("the reformatted condition was reported unchanged:\n%s", got)
	}
	if got := lineBreakReturn(t, exec); got != wrapped {
		t.Errorf("stored return value = %q, want %q", got, wrapped)
	}

	// Controls: a re-run, and the same layout indented otherwise, write nothing.
	for _, expr := range []string{wrapped, "$A != empty\n  and $B  != empty"} {
		if got := run(expr); !strings.Contains(got, "Unchanged") {
			t.Errorf("%q: want Unchanged, got:\n%s", expr, got)
		}
	}
	if got := lineBreakReturn(t, exec); got != wrapped {
		t.Errorf("after the controls the stored value = %q, want %q kept", got, wrapped)
	}
}
