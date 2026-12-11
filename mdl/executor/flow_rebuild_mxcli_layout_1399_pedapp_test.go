// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#1399, ako/mxcli#2311 (reported in the RoosterV2 project's
// FINDINGS.md, S4, S8, S11 and after the MVP): under `mdl 1` a `create or
// modify microflow` whose change the splice cannot place — a decision added
// inside a loop body, a branch's return restructured, a fragment with no free
// room beside an end event — was refused with MDL-V1-REBUILD on flows mxcli
// itself had written, and the advice was drop + create, which keeps less than
// the rebuild the refusal was protecting against. The refusal exists for what
// Studio Pro drew (ADR-0012, #721 class A); a flow still laid out exactly as
// mxcli draws it has none of that, so it is rebuilt and the reason reported.
//
// Each case writes the flow with a doc comment and a grant, then applies the
// change: it is rebuilt, the grant, the documentation and the unit's ID are
// kept, check predicts the rebuild rather than a refusal, and a second run is
// Unchanged. The control moves the stored nodes first, as a hand in Studio
// Pro would: the same change is refused, with advice a headless author can
// follow, and nothing is written.

const rebuild1399Setup = `mdl 1;
create or modify persistent entity MyFirstModule.Rb1399Item (Name: String(100), Score: Integer);
create module role MyFirstModule.Rb1399Role;
create or modify microflow MyFirstModule.Rb1399_Sub ($Q: String) returns String
begin
  return $Q;
end;`

var rebuild1399Cases = []struct {
	name, flow, before, after string
	// refusal is what the splice says it cannot place.
	refusal string
	// advice is what the control's refusal must name.
	advice string
}{
	{
		name: "a decision added inside a loop body",
		flow: "Rb1399_Loop",
		before: `mdl 1;
/** Sums the scores. */
create or modify microflow MyFirstModule.Rb1399_Loop ($Items: list of MyFirstModule.Rb1399Item) returns Integer as $Total
begin
  declare $Total Integer = 0;
  loop $It in $Items
  begin
    set $Total = $Total + $It/Score;
  end loop;
  return $Total;
end;
grant execute on microflow MyFirstModule.Rb1399_Loop to MyFirstModule.Rb1399Role;`,
		after: `mdl 1;
create or modify microflow MyFirstModule.Rb1399_Loop ($Items: list of MyFirstModule.Rb1399Item) returns Integer as $Total
begin
  declare $Total Integer = 0;
  loop $It in $Items
  begin
    if $It/Score > 0 then
      set $Total = $Total + $It/Score;
    end if;
  end loop;
  return $Total;
end;`,
		refusal: "changes inside its body",
		advice:  "replace body of loop $It in $Items",
	},
	{
		name: "a branch's return restructured",
		flow: "Rb1399_Ret",
		before: `mdl 1;
/** Picks one or two. */
create or modify microflow MyFirstModule.Rb1399_Ret ($It: MyFirstModule.Rb1399Item) returns Integer
begin
  declare $R Integer = 0;
  if $It/Score > 1 then
    set $R = 1;
  else
    set $R = 2;
  end if;
  return $R;
end;
grant execute on microflow MyFirstModule.Rb1399_Ret to MyFirstModule.Rb1399Role;`,
		after: `mdl 1;
create or modify microflow MyFirstModule.Rb1399_Ret ($It: MyFirstModule.Rb1399Item) returns Integer
begin
  if $It/Score > 1 then
    return 1;
  end if;
  return 2;
end;`,
		refusal: "changes where its paths end or meet",
		advice:  "mdl 0",
	},
	{
		name: "no free room for an error handler beside an end event",
		flow: "Rb1399_Room",
		before: `mdl 1;
/** Calls twice. */
create or modify microflow MyFirstModule.Rb1399_Room ($Q: String) returns String
begin
  $X = call microflow MyFirstModule.Rb1399_Sub (Q = $Q) on error without rollback begin
    log warning node 'Rb' 'first failed';
    return 'first failed';
  end error;
  $Y = call microflow MyFirstModule.Rb1399_Sub (Q = $X);
  return $Y;
end;
grant execute on microflow MyFirstModule.Rb1399_Room to MyFirstModule.Rb1399Role;`,
		after: `mdl 1;
create or modify microflow MyFirstModule.Rb1399_Room ($Q: String) returns String
begin
  $X = call microflow MyFirstModule.Rb1399_Sub (Q = $Q) on error without rollback begin
    log warning node 'Rb' 'first failed';
    return 'first failed';
  end error;
  $Y = call microflow MyFirstModule.Rb1399_Sub (Q = $X) on error without rollback begin
    log warning node 'Rb' 'second failed';
    return 'second failed';
  end error;
  return $Y;
end;`,
		refusal: "no free room for the fragment",
		advice:  "mdl 0",
	},
	{
		// No return at the end: the builder draws a fall-through end half a
		// step from where it draws an explicit return, so the layout test
		// takes the spelling that keeps the end where it is (layoutFlow).
		name: "a guard's return taken out of a flow with an implicit end",
		flow: "Rb1399_Void",
		before: `mdl 1;
/** Logs twice. */
create or modify microflow MyFirstModule.Rb1399_Void ($Q: String)
begin
  if $Q = '' then
    log info node 'Rb' 'empty';
    return;
  end if;
  log info node 'Rb' 'done';
end;
grant execute on microflow MyFirstModule.Rb1399_Void to MyFirstModule.Rb1399Role;`,
		after: `mdl 1;
create or modify microflow MyFirstModule.Rb1399_Void ($Q: String)
begin
  if $Q = '' then
    log info node 'Rb' 'empty';
  end if;
  log info node 'Rb' 'done';
end;`,
		refusal: "is taken out",
		advice:  "mdl 0",
	},
}

// flowVerdictsOf runs check's flow-verdict pass over src.
func flowVerdictsOf(t *testing.T, exec *Executor, src string) []linter.Violation {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs[0])
	}
	return exec.CheckFlowVerdictsReport(prog).Violations
}

func TestCreateOrModify_RebuildsMxcliLaidOutFlow(t *testing.T) {
	for _, c := range rebuild1399Cases {
		t.Run(c.name, func(t *testing.T) {
			exec, out, _ := openPedAppCopy(t)
			if err := agreeExec(t, exec, rebuild1399Setup+"\n"+c.before); err != nil {
				t.Fatalf("setup: %v\n%s", err, out.String())
			}
			stored := loopEditFlowOf(t, exec, c.flow)

			// check predicts what exec does: a rebuild, not a refusal.
			for _, v := range flowVerdictsOf(t, exec, c.after) {
				if v.Severity == linter.SeverityError || v.Severity == linter.SeverityWarning {
					t.Errorf("check must not refuse or warn about a rebuild that loses nothing drawn: %s", v.Message)
				}
			}

			out.Reset()
			if err := agreeExec(t, exec, c.after); err != nil {
				t.Fatalf("the change to an mxcli-laid-out flow is refused: %v", err)
			}
			want := "Replaced microflow: MyFirstModule." + c.flow + " (rebuilt: "
			if !strings.Contains(out.String(), want) || !strings.Contains(out.String(), c.refusal) {
				t.Errorf("want %q naming %q, got:\n%s", want, c.refusal, out.String())
			}

			got := loopEditFlowOf(t, exec, c.flow)
			if got.ID != stored.ID {
				t.Errorf("unit ID %s -> %s", stored.ID, got.ID)
			}
			if got.Documentation != stored.Documentation || got.Documentation == "" {
				t.Errorf("documentation %q -> %q", stored.Documentation, got.Documentation)
			}
			if len(got.AllowedModuleRoles) != 1 || len(stored.AllowedModuleRoles) != 1 ||
				got.AllowedModuleRoles[0] != stored.AllowedModuleRoles[0] {
				t.Errorf("module roles %v -> %v", stored.AllowedModuleRoles, got.AllowedModuleRoles)
			}

			out.Reset()
			if err := agreeExec(t, exec, c.after); err != nil {
				t.Fatalf("re-run: %v", err)
			}
			if !strings.Contains(out.String(), "Unchanged microflow: MyFirstModule."+c.flow) {
				t.Errorf("the re-run must be Unchanged, got:\n%s", out.String())
			}
		})
	}
}

// Control: the same change on a flow whose nodes were moved by hand is still
// refused, by exec and by check, with nothing written — and the advice names
// only what a headless author can do: no Studio Pro, no drop + create, no
// `alter` for a change alter refuses too.
func TestCreateOrModify_RefusesRebuildOfDrawnFlow(t *testing.T) {
	for _, c := range rebuild1399Cases {
		t.Run(c.name, func(t *testing.T) {
			exec, out, dir := openPedAppCopy(t)
			if err := agreeExec(t, exec, rebuild1399Setup+"\n"+c.before); err != nil {
				t.Fatalf("setup: %v\n%s", err, out.String())
			}
			driftStoredLayout(t, exec, c.flow)

			refusedByCheck := false
			for _, v := range flowVerdictsOf(t, exec, c.after) {
				if v.Severity == linter.SeverityError && strings.Contains(v.Message, c.refusal) {
					refusedByCheck = true
				}
			}
			if !refusedByCheck {
				t.Errorf("check must predict the refusal")
			}

			before := projectFiles(t, dir)
			err := agreeExec(t, exec, c.after)
			if err == nil || !strings.Contains(err.Error(), c.refusal) {
				t.Fatalf("a drawn flow must still be refused (%q), got %v\n%s", c.refusal, err, out.String())
			}
			if changed := diffProjectFiles(before, projectFiles(t, dir)); len(changed) != 0 {
				t.Errorf("the refused change wrote %v", changed)
			}
			msg := err.Error()
			if !strings.Contains(msg, c.advice) {
				t.Errorf("the refusal must name %q:\n%s", c.advice, msg)
			}
			for _, bad := range []string{"in Studio Pro first", "drop the microflow", "Change activities with `alter"} {
				if strings.Contains(msg, bad) {
					t.Errorf("the refusal must not advise %q:\n%s", bad, msg)
				}
			}
		})
	}
}
