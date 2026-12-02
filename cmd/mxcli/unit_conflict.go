// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"

	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
)

// exitUnitConflict is the exit code of a run that stopped because another writer
// changed a unit after this run read it (MXCLI_OPTIMISTIC_WRITES=1,
// mendixlabs/mxcli#2015). Same value and meaning as exitProjectBusy, EX_TEMPFAIL:
// the write that conflicted changed nothing, and running it again is the remedy.
const exitUnitConflict = exitProjectBusy

// isUnitConflict reports whether err is a write refused because the unit changed
// under it.
func isUnitConflict(err error) bool {
	var conflict *mmpr.UnitConflictError
	return errors.As(err, &conflict)
}

// exitCodeForRunError is the exit code of a run that failed with err.
func exitCodeForRunError(err error) int {
	if isUnitConflict(err) {
		return exitUnitConflict
	}
	return 1
}

// conflictKeptSummary says what a unit conflict leaves in a script that is not
// rolled back. stoppedAt is the 0-based index of the failing statement.
//
// Rolling back would restore the .mpr as this run found it, which erases what the
// other writer committed since: the loss the check exists to prevent, now done by
// the undo.
func conflictKeptSummary(stoppedAt int) string {
	kept := "the statements before the failing one stay applied"
	switch {
	case stoppedAt == 1:
		kept = "statement 1 stays applied"
	case stoppedAt > 1:
		kept = fmt.Sprintf("statements 1-%d stay applied", stoppedAt)
	}
	return "Not rolled back: restoring the project would overwrite the other writer's changes, so " + kept +
		". The conflicting write changed nothing."
}
