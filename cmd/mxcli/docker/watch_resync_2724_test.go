// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"strings"
	"testing"
)

// ako/mxcli#2724 (mendixlabs/mxcli#2000): after a `test --local` next to
// `run --local --watch`, the model comes back as it was but the test run's
// build replaced the deployment both share. The watch loop builds the app's own
// back (holdResync) — and mxbuild answers that build with restartRequired,
// because the deployment it builds over is not the one it last wrote. Applying
// that as asked restarted the runtime (21-26 s, every browser session dropped)
// after every test run, although the runtime already runs exactly this model.

func TestResyncBuild_IsAppliedAsAReload(t *testing.T) {
	m, opts := newMockAdmin(t, nil)
	restarted := false
	restart := func() error { restarted = true; return nil }
	build := &BuildResult{Status: "Success", RestartRequired: true}

	// Control: a build that asks for a restart, applied as is, restarts.
	if _, err := NewRuntimeController(opts).ApplyBuild(build, restart); err != nil {
		t.Fatal(err)
	}
	if !restarted {
		t.Fatal("control: a restartRequired build did not restart, so this cannot tell")
	}

	restarted = false
	m.calls = nil
	action, err := NewRuntimeController(opts).ApplyBuild(applyAfterResync(build), restart)
	if err != nil {
		t.Fatal(err)
	}
	if restarted || action != ActionReload {
		t.Errorf("a resync build was applied as %v (restarted %v), want a reload", action, restarted)
	}
	if got := strings.Join(m.calls, " "); got != "reload_model" {
		t.Errorf("admin calls = %q, want reload_model only", got)
	}
	if !build.RestartRequired {
		t.Error("applyAfterResync changed the build it was given")
	}
}
