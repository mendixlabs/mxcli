// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2708 (mendixlabs/mxcli#1994): two calls with a result, each with a
// custom error handler, and a later statement reading the SECOND call's
// result. The first call's handler rejoined after the second call, so on its
// error path the second call was skipped and the read hit a variable that
// does not exist there: CE0108 in mx check, nothing from check or exec.
//
// The look-ahead that defers a rejoin past statements reading the failed
// activity's output was computed once, for the ACTIVE handler's variable ($B),
// and applied to every pending handler, the queued one for $A included.

const twoCallsReadingSecond = `declare $N Integer = 0;
  declare $Flag Boolean = false;
  $A = call microflow M.Sub() on error without rollback begin
    set $N = $N + 1;
  end error;
  $B = call microflow M.Sub() on error without rollback begin
    set $N = $N + 2;
  end error;
  set $Flag = $B;
  return $N;`

func isCallActivity(o microflows.MicroflowObject) bool {
	a, ok := o.(*microflows.ActionActivity)
	if !ok {
		return false
	}
	_, isCall := a.Action.(*microflows.MicroflowCallAction)
	return isCall
}

func TestFirstHandlerRejoinsBeforeTheSecondCall_Issue2708(t *testing.T) {
	fb := buildFlowFromMDL(t, twoCallsReadingSecond)
	if got := rejoinTarget(t, fb, "$N + 1"); !isCallActivity(got) {
		t.Errorf("the first call's handler rejoins at %T (%q), want the second call: on its error path the second call is skipped and `$B` is read where it does not exist (CE0108)", got, changeValue(got))
	}
}

// CONTROL: the second call's handler still skips the statement that reads $B,
// which its failure never produced.
func TestSecondHandlerStillSkipsTheReadOfItsResult_Issue2708(t *testing.T) {
	fb := buildFlowFromMDL(t, twoCallsReadingSecond)
	if got := changeValue(rejoinTarget(t, fb, "$N + 2")); got == "$B" {
		t.Errorf("the second call's handler rejoins at `set $Flag = $B`, which reads the output its failure never produced")
	}
}
