// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// Follow-up to ako/mxcli#3080 (mendixlabs/mxcli#2142): the sweep walked a list
// operation's expressions (predicate, SUM … OF, REDUCE, RANGE bounds) but not the
// list it operates on, which is a variable name rather than an expression. So
// `$c = count $missing;` passed check while `declare $x … = $missing` was MDL098;
// the build fails both with CE0109.
func TestListOperandUndefinedVariable_Issue3080FollowUp(t *testing.T) {
	stmts := []struct{ stmt, name string }{
		{"$A = count $NoListA;", "$NoListA"},
		{"$A = count($NoListB);", "$NoListB"},
		{"$A = sum $NoListC of $currentObject/FailedLogins;", "$NoListC"},
		{"$A = average $NoListD of $currentObject/FailedLogins;", "$NoListD"},
		{"$A = minimum $NoListE of $currentObject/FailedLogins;", "$NoListE"},
		{"$A = maximum $NoListF of $currentObject/FailedLogins;", "$NoListF"},
		{"$A = any $NoListG where $currentObject/Active;", "$NoListG"},
		{"$A = all $NoListH where $currentObject/Active;", "$NoListH"},
		{"$A = reduce $NoListI from 0 as Integer using $currentResult + 1;", "$NoListI"},
		{"$A = head $NoListJ;", "$NoListJ"},
		{"$A = tail $NoListK;", "$NoListK"},
		{"$A = filter $NoListL where $currentObject/Active;", "$NoListL"},
		{"$A = find $NoListM where $currentObject/Active;", "$NoListM"},
		{"$A = sort $NoListN by Name asc;", "$NoListN"},
		{"$A = union $All with $NoListO;", "$NoListO"},
		{"$A = intersect $NoListP with $All;", "$NoListP"},
		{"$A = subtract $NoListQ from $All;", "$NoListQ"},
		{"$A = equals $All and $NoListR;", "$NoListR"},
		{"$A = range $NoListS offset 0 limit 2;", "$NoListS"},
		{"$A = contains $One in $NoListT;", "$NoListT"},
	}
	for _, c := range stmts {
		t.Run(c.stmt, func(t *testing.T) {
			vs := violationsForMicroflowSource(t, `create microflow Ck.L ($All: List of System.User, $One: System.User)
begin
  `+c.stmt+`
end;`)
			got := ruleMessages(vs, "MDL098")
			if !strings.Contains(got, c.name+",") {
				t.Errorf("MDL098 does not name %s; got:\n%s", c.name, got)
			}
			if n := strings.Count(got, "MDL098:"); n != 1 {
				t.Errorf("want one MDL098, got %d:\n%s", n, got)
			}
		})
	}
}

// CONTROL: every way a list variable comes into being is a defined operand — a
// parameter, a retrieve, another list operation's output, a create list, the
// enclosing loop's iterator.
func TestListOperandDefinedVariablesPass_Issue3080FollowUp(t *testing.T) {
	vs := violationsForMicroflowSource(t, `create microflow Ck.L ($All: List of System.User, $Other: List of System.User)
begin
  retrieve $Users from System.User;
  $F = filter $Users where $currentObject/Active;
  $n = count $F;
  declare $New List of System.User = empty;
  $U = union $All with $Other;
  $S = sum $U of $currentObject/FailedLogins;
  $R = reduce $All from 0 as Integer using $currentResult + 1;
  loop $Item in $All begin
    $c = contains $Item in $Other;
  end loop;
  $h = head $New;
end;`)
	if got := ruleMessages(vs, "MDL098"); got != "" {
		t.Errorf("MDL098 on a defined list operand:\n%s", got)
	}
}

// A nested operand is MDL-LISTOP02's report; the undefined name inside it is not
// reported a second time as MDL098.
func TestListOperandNestedNotDoubleReported_Issue3080FollowUp(t *testing.T) {
	vs := violationsForMicroflowSource(t, `create microflow Ck.L ($All: List of System.User)
begin
  $n = count(filter($NoList, $currentObject/Active));
end;`)
	if got := ruleMessages(vs, "MDL-LISTOP02"); got == "" {
		t.Fatalf("MDL-LISTOP02 must report the nested operand")
	}
	if got := ruleMessages(vs, "MDL098"); got != "" {
		t.Errorf("MDL098 repeats MDL-LISTOP02's report:\n%s", got)
	}
}
