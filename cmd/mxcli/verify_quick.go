// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

// verifyQuickPlan settles the stages with --quick in the picture. --quick is
// check, exec (with --apply) and build: the running `run --local --watch` app
// applies the change through the mxbuild --serve it keeps warm, a few seconds
// where mx check pays its ~8 s start-up every time. It reports no warnings and
// misses some errors mx check finds, so it is the check after each change and
// the default stages the one before calling a change done.
//
// With no watched app it runs the default stages and says so: booting one for
// the run (~40 s) is slower than what it replaces. The default stages with a
// watched app up get a note naming --quick.
func verifyQuickPlan(quick, watched bool, stages []string, stagesSet bool, through string, apply, scripts bool, project string) ([]string, string, error) {
	if quick && (stagesSet || through != "") {
		return nil, "", fmt.Errorf("--quick is a stage set of its own (check, exec, build); give it or --stages/--through, not both")
	}
	if quick && watched {
		if apply && !scripts {
			return nil, "", fmt.Errorf("--apply needs the script files to apply, e.g. `mxcli verify -p app.mpr --quick --apply change.mdl`")
		}
		sel := []string{verify.StageCheck}
		if apply {
			sel = append(sel, verify.StageExec)
		}
		return append(sel, verify.StageBuild), "", nil
	}
	sel, err := verifyStageSelection(stages, stagesSet, through, apply, scripts)
	if err != nil {
		return nil, "", err
	}
	switch {
	case quick:
		return sel, fmt.Sprintf("no run --local --watch app is running for this project, so --quick ran the default stages; start one (`mxcli run --local --watch --detach -p %s`) for the quick check", project), nil
	case watched && !stagesSet && through == "":
		return sel, "a run --local --watch app is running: `verify --quick` checks a change against it in seconds (check, exec, build); this full run is the one before calling a change done", nil
	}
	return sel, "", nil
}

// verifyWatchedApp reports whether a `run --local --watch` app is running for
// the project; a seam for tests.
var verifyWatchedApp = func(project string) bool {
	st, err := docker.ReadRunState(project)
	if err != nil || st == nil || !st.Watch || (st.Phase != docker.PhaseRunning && st.Phase != docker.PhaseStarting) {
		return false
	}
	return docker.PidAlive(st.PID)
}
