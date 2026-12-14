// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3080 (mendixlabs/mxcli#2142): check resolved no name inside a list
// operation's expression — FILTER/FIND/ANY/ALL WHERE, SUM OF, REDUCE USING.
// An undefined variable, an unknown function, a misspelt attribute after
// $currentObject/ and a misspelt bare attribute all passed, while the BY form
// of the same operation (CE1613) and the same slips in a declare were refused.

// (a) Variables and functions, no project needed.
func TestListOperationExpressionNames_Issue3080(t *testing.T) {
	vs := violationsForMicroflowSource(t, `create microflow Ck.L ($All: List of System.User) returns Boolean as $Result
begin
  $F = filter $All where $NoSuchVarA;
  $G = find $All where $currentObject/Name = $NoSuchVarB;
  $H = any $All where noSuchFnC($currentObject/Name);
  $S = sum $All of noSuchFnD($currentObject/FailedLogins);
  $R = reduce $All from noSuchFnE('') as String using $currentResult + $NoSuchVarF;
  $P = range $All offset $NoSuchVarG limit 2;
  declare $Result Boolean = true;
  return $Result;
end;`)
	all := ruleMessages(vs, "MDL098", "MDL044")
	for _, want := range []string{"$NoSuchVarA", "$NoSuchVarB", "noSuchFnC", "noSuchFnD", "noSuchFnE", "$NoSuchVarF", "$NoSuchVarG"} {
		if !strings.Contains(all, want) {
			t.Errorf("no MDL098/MDL044 names %s; got:\n%s", want, all)
		}
	}
}

// CONTROL: $currentObject, $currentResult, the enclosing loop's iterator, a
// parameter and real functions are all in scope in a list operation.
func TestListOperationExpressionValidNamesPass_Issue3080(t *testing.T) {
	vs := violationsForMicroflowSource(t, `create microflow Ck.L ($All: List of System.User, $Other: List of System.User, $Prefix: String) returns Boolean as $Result
begin
  loop $U in $Other begin
    $M = find $All where $currentObject/Name = $U/Name;
  end loop;
  $F = filter $All where startsWith($currentObject/Name, $Prefix);
  $B = all $All where $currentObject/Active;
  $S = sum $All of $currentObject/FailedLogins * 2;
  $R = reduce $All from '' as String using $currentResult + $currentObject/Name;
  declare $Result Boolean = true;
  return $Result;
end;`)
	if all := ruleMessages(vs, "MDL098", "MDL044", "MDL-LISTOP01"); all != "" {
		t.Errorf("unexpected report on a valid list operation:\n%s", all)
	}
}

// An undefined path base is MDL-LISTOP01's report; MDL098 does not repeat it.
func TestListOperationUndefinedPathBaseReportedOnce_Issue3080(t *testing.T) {
	vs := violationsForMicroflowSource(t, `create microflow Ck.L ($All: List of System.User) returns Boolean as $Result
begin
  $F = filter $All where $item/Name = 'x';
  declare $Result Boolean = true;
  return $Result;
end;`)
	if got := ruleMessages(vs, "MDL-LISTOP01"); !strings.Contains(got, "$item") {
		t.Errorf("MDL-LISTOP01 must name $item; got:\n%s", got)
	}
	if got := ruleMessages(vs, "MDL098"); got != "" {
		t.Errorf("MDL098 repeats MDL-LISTOP01's report:\n%s", got)
	}
}

// (b) Members, against the project: System.User from PedApp, and an entity
// the script creates.
const listExprHead = `mdl 1;
create module L3080;
create persistent entity L3080.Item (Name: String(50), Qty: Integer);
`

func listExprScript(stmt string) string {
	return listExprHead + `create or modify microflow L3080.F ($All: List of System.User, $Items: List of L3080.Item) returns Boolean as $Result
begin
  ` + stmt + `
  declare $Result Boolean = true;
  return $Result;
end;
`
}

func TestListOperationExpressionMissingMember_Issue3080(t *testing.T) {
	cases := []struct{ stmt, want string }{
		{"$F = filter $All where $currentObject/Namezz = 'x';", `$currentObject/Namezz: System.User has no attribute "Namezz"`},
		{"$F = find $All where $currentObject/Namezz = 'x';", `$currentObject/Namezz: System.User has no attribute "Namezz"`},
		{"$B = any $All where $currentObject/Namezz = 'x';", `$currentObject/Namezz: System.User has no attribute "Namezz"`},
		{"$B = all $All where $currentObject/Activezz;", `$currentObject/Activezz: System.User has no attribute "Activezz"`},
		{"$S = sum $All of $currentObject/FailedLoginszz;", `$currentObject/FailedLoginszz: System.User has no attribute "FailedLoginszz"`},
		{"$R = reduce $All from '' as String using $currentResult + $currentObject/Namezz;", `$currentObject/Namezz: System.User has no attribute "Namezz"`},
		{"$F = filter $Items where $currentObject/Nam = 'x';", `$currentObject/Nam: L3080.Item has no attribute "Nam"`},
	}
	for _, c := range cases {
		t.Run(c.stmt, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			got := strings.Join(agreeCheck(t, exec, dir, listExprScript(c.stmt)), "\n")
			if !strings.Contains(got, c.want) {
				t.Errorf("check -p must report %q, reported:\n%s", c.want, got)
			}
		})
	}
}

// A bare name in a WHERE predicate is qualified by exec against the list's
// entity, and refused when it is no member; check now says the same.
func TestListOperationBareMemberAgrees_Issue3080(t *testing.T) {
	cases := []struct{ stmt, want string }{
		{"$F = filter $All where Namezz = 'x';", `"Namezz" is not an attribute or association of System.User`},
		{"$F = find $All where Namezz = 'x';", `"Namezz" is not an attribute or association of System.User`},
		{"$F = filter $Items where Qty > 0 and Nam != 'x';", `"Nam" is not an attribute or association of L3080.Item`},
	}
	for _, c := range cases {
		t.Run(c.stmt, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			assertAgree(t, exec, dir, listExprScript(c.stmt), c.want)
		})
	}
}

// CONTROL: the correct spellings pass check and exec.
func TestListOperationExpressionMembers_ControlsAccepted_Issue3080(t *testing.T) {
	for _, stmt := range []string{
		"$F = filter $All where $currentObject/Name = 'x';",
		"$F = find $All where Name = 'x';",
		"$F = filter $Items where Qty > 0 and Name != 'x';",
		"$B = any $All where $currentObject/Name = 'x';",
		"$B = all $All where $currentObject/Active;",
		"$S = sum $All of $currentObject/FailedLogins;",
		"$R = reduce $All from '' as String using $currentResult + $currentObject/Name;",
		"$F = filter $All where true;",
	} {
		t.Run(stmt, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			assertAgree(t, exec, dir, listExprScript(stmt), "")
		})
	}
}
