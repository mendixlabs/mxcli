// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3116: a validation microflow that sets a flag and returns it once
// at the end was reported as returning after the first failed check when its
// checks were an if/elsif chain: the failed branch shows its feedback, sets the
// flag and reaches the shared end through the final merge, which the rule read
// as an early return. A failed branch whose end the decision's other branch also
// reaches without any feedback returns nothing early.
func TestValidationStopsAtFirstFailure_ElsifChainReturnsOnce_3116(t *testing.T) {
	// if $Obj/Date = empty then feedback; $Valid = false
	// elsif $Obj/Date < [%BeginOfCurrentDay%] then feedback; $Valid = false
	// end if; return $Valid
	elsifObjs := []microflows.MicroflowObject{
		decision("d1", "$Obj/Date = empty"), feedback("fb1", "S.Order.Date"), setInvalid("s1"),
		decision("d2", "$Obj/Date < [%BeginOfCurrentDay%]"), feedback("fb2", "S.Order.Date"), setInvalid("s2"),
		mergeNode("m2"), mergeNode("m1"), endEvent("end", "$IsValid"),
	}
	elsifFlows := []*microflows.SequenceFlow{
		flow("d1", "fb1"), flow("fb1", "s1"), flow("s1", "m1"),
		flow("d1", "d2"), flow("d2", "fb2"), flow("fb2", "s2"), flow("s2", "m2"), flow("d2", "m2"),
		flow("m2", "m1"), flow("m1", "end"),
	}
	// The else branch runs a duplicate check only once the date exists.
	elseObjs := []microflows.MicroflowObject{
		decision("d1", "$Obj/Date = empty"), feedback("fb1", "S.Order.Date"), setInvalid("s1"),
		decision("d2", "$Duplicate != empty"), feedback("fb2", "S.Order.Name"), setInvalid("s2"),
		mergeNode("m2"), mergeNode("m1"), endEvent("end", "$IsValid"),
	}
	// Control: every failure merges into one `return false` end, the success
	// path ends on its own. The first failure still skips the later check.
	sharedFailObjs := []microflows.MicroflowObject{
		decision("d1", "trim($Order/Name) = ''"), feedback("fb1", "S.Order.Name"),
		decision("d2", "$Order/Total <= 0"), feedback("fb2", "S.Order.Total"),
		mergeNode("mf"), endEvent("efail", "false"), endEvent("ok", "true"),
	}
	sharedFailFlows := []*microflows.SequenceFlow{
		flow("d1", "fb1"), flow("fb1", "mf"), flow("d1", "d2"),
		flow("d2", "fb2"), flow("fb2", "mf"), flow("d2", "ok"), flow("mf", "efail"),
	}
	for _, tc := range []struct {
		name  string
		objs  []microflows.MicroflowObject
		flows []*microflows.SequenceFlow
		want  int
	}{
		{"elsif chain on one field, flag returned at the end", elsifObjs, elsifFlows, 0},
		{"else branch with a dependent check, flag returned at the end", elseObjs, elsifFlows, 0},
		{"failures share one return-false end (control)", sharedFailObjs, sharedFailFlows, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scanFirstFailure(tc.objs, tc.flows); len(got) != tc.want {
				t.Fatalf("got %d findings, want %d", len(got), tc.want)
			}
		})
	}
}
