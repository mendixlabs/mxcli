// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2810 (upstream mendixlabs/mxcli#2051): `replace return $X with
// begin <activities>; return …; end` was refused with MDL090 — "every path
// through the fragment ends the flow with a return" — although the replaced
// return is the end of its path, so there is no rest of the flow to lead on
// to. The same change written as `insert before return` + `replace return`
// was accepted. The replacement is now that pair: the activities go in before
// the end event, and the end event takes the new value.
func TestAlterMicroflow_ReplaceReturnWithActivitiesAndReturn_Issue2810(t *testing.T) {
	exec, out := openPedAppFixture(t)
	setup := `mdl 1;
create microflow PedApp.IsAmountSmall2810 ($Amount: Decimal) returns Boolean
begin
  return $Amount < 1000;
end;
create microflow PedApp.IsAmountValid2810 ($Amount: Decimal) returns Boolean
begin
  declare $Valid Boolean = $Amount >= 0;
  return $Valid;
end;`
	if err := afRun(t, exec, setup); err != nil {
		t.Fatalf("setup: %v", err)
	}
	alter := `mdl 1;
alter microflow PedApp.IsAmountValid2810 {
  replace return $Valid with begin
    $Small = call microflow PedApp.IsAmountSmall2810(Amount = $Amount);
    return $Valid and $Small;
  end;
};`
	if err := afRun(t, exec, alter); err != nil {
		t.Fatalf("alter refused: %v", err)
	}
	out.Reset()
	if err := afRun(t, exec, "describe microflow PedApp.IsAmountValid2810;"); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"$Small = call microflow PedApp.IsAmountSmall2810(Amount = $Amount);",
		"return $Valid and $Small;",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("describe lacks %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "return "); n != 1 {
		t.Errorf("%d returns, want the one end event:\n%s", n, got)
	}
	if strings.Index(got, "call microflow") > strings.Index(got, "return $Valid and $Small") {
		t.Errorf("the call is not before the return:\n%s", got)
	}
}

// A fragment that ends in a return but does not replace a return is still
// refused: before an activity, a return would cut off the rest of the flow.
// This is the control — the guard the fix narrows still holds elsewhere.
func TestAlterMicroflow_InsertedTrailingReturnStillRefused_Issue2810(t *testing.T) {
	exec, _ := openPedAppFixture(t)
	setup := `mdl 1;
create microflow PedApp.Flow2810b ($Amount: Decimal) returns Boolean
begin
  declare $Valid Boolean = $Amount >= 0;
  return $Valid;
end;`
	if err := afRun(t, exec, setup); err != nil {
		t.Fatalf("setup: %v", err)
	}
	err := afRun(t, exec, `mdl 1;
alter microflow PedApp.Flow2810b {
  replace $Valid with begin
    declare $Other Boolean = true;
    return $Other;
  end;
};`)
	if err == nil || !strings.Contains(err.Error(), "ends the flow with a return") {
		t.Errorf("err = %v, want the guard-clause refusal", err)
	}
}
