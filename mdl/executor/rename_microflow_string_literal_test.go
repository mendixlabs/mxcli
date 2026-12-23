// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// The remainder of ako/mxcli#3259. A microflow named by a string literal — the
// shape used to invoke one dynamically from a Java action — now has a by_name
// edge (PR 3268), but `rename microflow` still left the literal on the old
// name: "Renamed microflow" and no update, and the call fails at runtime. The
// same name in a constant was already rewritten, since the constant's value is
// the whole string the reference sweep matches.
const renameLiteral = `mdl 1;
create module RLit;
create java action RLit.JA_Invoke (FlowName: String) returns Boolean as $$ return true; $$;
create microflow RLit.SUB_Target () returns Boolean as $R
begin
  declare $R Boolean = true;
  return $R;
end;
create microflow RLit.SUB_TargetExtra () returns Boolean as $R
begin
  declare $R Boolean = true;
  return $R;
end;
/** Dispatches to RLit.SUB_Target. */
create microflow RLit.SUB_Dispatch () returns Boolean as $R
begin
  $R = call java action RLit.JA_Invoke(FlowName = 'RLit.SUB_Target');
  declare $Other String = 'RLit.SUB_TargetExtra';
  declare $Assembled String = 'RLit.SUB_' + 'Target';
  declare $Prose String = 'see RLit.SUB_Target';
  return $R;
end;
`

func TestRenameMicroflowRewritesStringLiteralNamingIt(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	if err := afRun(t, exec, renameLiteral); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := afRun(t, exec, "rename microflow RLit.SUB_Target to SUB_TargetRenamed;"); err != nil {
		t.Fatalf("rename: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "string literal") {
		t.Errorf("the rename does not report the literal it updated:\n%s", out.String())
	}

	got := describeOut(t, exec, "describe microflow RLit.SUB_Dispatch")
	if !strings.Contains(got, "FlowName = 'RLit.SUB_TargetRenamed'") {
		t.Errorf("the literal naming the renamed microflow kept the old name:\n%s", got)
	}
	// CONTROLS: a longer name, an assembled name, prose in a literal and the
	// documentation keep what they say.
	for _, keep := range []string{"'RLit.SUB_TargetExtra'", "'RLit.SUB_' + 'Target'", "'see RLit.SUB_Target'", "Dispatches to RLit.SUB_Target."} {
		if !strings.Contains(got, keep) {
			t.Errorf("%q changed by the rename:\n%s", keep, got)
		}
	}
}
