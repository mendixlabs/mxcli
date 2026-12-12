// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3051 (mendixlabs/mxcli#2122): `alter microflow … replace` and
// `insert` of a reduce were refused with MDL090 "the fragment uses
// $currentResult, which is not declared on the path". $currentResult is the
// Reduce expression's running total — like $currentObject, it exists inside
// the expression and is never declared on the flow. create microflow already
// accepted it.
const reduce3051 = `mdl 1;
create persistent entity MyFirstModule.Item3051 (Name: String(100), Count: Integer);
create microflow MyFirstModule.ACT_E3051 ($Items: list of MyFirstModule.Item3051)
returns integer
begin
  $Total = reduce $Items from 0 as Integer using $currentResult + $currentObject/Count;
  log info node 'E2' 'total computed';
  return $Total;
end;
`

func TestAlterReduceAcceptsCurrentResult(t *testing.T) {
	exec, out, dir := openPedAppCopy(t)
	if err := afRun(t, exec, reduce3051); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	assertAgree(t, exec, dir, `mdl 1;
alter microflow MyFirstModule.ACT_E3051 {
  replace $Total with begin
    $Total = reduce $Items from 100 as Integer using $currentResult + $currentObject/Count * 2;
  end;
};`, "")
	assertAgree(t, exec, dir, `mdl 1;
alter microflow MyFirstModule.ACT_E3051 {
  insert after $Total begin
    $Max = reduce $Items from 0 as Integer using if $currentObject/Count > $currentResult then $currentObject/Count else $currentResult;
  end;
};`, "")
	desc := describeOut(t, exec, "describe microflow MyFirstModule.ACT_E3051")
	for _, want := range []string{"from 100 as Integer using $currentResult + $currentObject/Count * 2", "$Max = reduce $Items"} {
		if !strings.Contains(desc, want) {
			t.Errorf("describe lacks %q:\n%s", want, desc)
		}
	}
	// Control: a variable that really is undeclared is still refused.
	err := agreeExec(t, exec, `mdl 1;
alter microflow MyFirstModule.ACT_E3051 {
  insert after $Total begin
    $Bad = reduce $Items from 0 as Integer using $currentResult + $Undeclared;
  end;
};`)
	if err == nil || !strings.Contains(err.Error(), "$Undeclared, which is not declared on the path") {
		t.Errorf("an undeclared variable must still be refused, got: %v", err)
	}
}
