// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
)

// What `run --local --detach` printed for a boot whose first build had model
// errors (measured on 11.18.0), and what `run wait` printed for a watched app.
const bootFailure = `failed: initial build failed: The project cannot be deployed, because it contains errors.
  last lines of .mxcli/run.log:
    WARNING: This is a vibe-coded PoC, alpha quality, use with caution.
    Building (first build is cold: ~10-15s for a small app, minutes for a large one; limit 30m0s)...
    Error: initial build failed: The project cannot be deployed, because it contains errors.
      [CE0117] Error(s) in expression. — at MyFirstModule / Microflow 'MF_Qty2' / End event
      [CE0117] Error(s) in expression. — at MyFirstModule / Microflow 'MF_Qty' / End event
`

const waitFailure = `failed: build #8 (build): The project cannot be deployed, because it contains errors.
  [CE0117] Error(s) in expression. — at MyFirstModule / Microflow 'MF_Qty' / End event
  [CE1613] The selected attribute 'MyFirstModule.Item.Qty' no longer exists. — at MyFirstModule / Page 'Item_Edit'
`

// Each error is a finding with its code, document and element, in mxcheck's
// shape (Module.Document), so the two stages read the same.
func TestBuildErrorsAreFindings(t *testing.T) {
	fs, note := buildFindings("the running app did not apply the model", waitFailure, nil, "/p/App.mpr")
	if len(fs) != 2 {
		t.Fatalf("findings %+v", fs)
	}
	f := fs[0]
	if f.Code != "CE0117" || f.Document != "MyFirstModule.Microflow 'MF_Qty'" || f.Element != "End event" || f.Message != "Error(s) in expression." || f.Stage != "build" || f.Severity != "error" {
		t.Errorf("first %+v", f)
	}
	if fs[1].Code != "CE1613" || fs[1].Document != "MyFirstModule.Page 'Item_Edit'" || fs[1].Element != "" {
		t.Errorf("second %+v", fs[1])
	}
	if fs[0].Key == fs[1].Key {
		t.Error("two errors share a key")
	}
	if !strings.Contains(note, "did not apply the model") || !strings.Contains(note, "cannot be deployed") {
		t.Errorf("note %q", note)
	}

	// The boot path: the errors sit in the log tail, after mxcli's banner.
	fs, _ = buildFindings("the app did not build or boot", bootFailure, []byte("WARNING: This is a vibe-coded PoC, alpha quality, use with caution.\n"), "/p/App.mpr")
	if len(fs) != 2 || fs[0].Document != "MyFirstModule.Microflow 'MF_Qty2'" || fs[1].Document != "MyFirstModule.Microflow 'MF_Qty'" {
		t.Errorf("boot %+v", fs)
	}
	// The same error printed twice (reason and log tail) is one finding.
	fs, _ = buildFindings("x", waitFailure+waitFailure, nil, "/p/App.mpr")
	if len(fs) != 2 {
		t.Errorf("repeated lines: %d findings", len(fs))
	}
}

// A failure with no coded error (a Java action that does not compile) stays one
// BUILD finding with the reason and the log tail, without mxcli's banner.
func TestBuildFailureWithoutCodesIsOneFinding(t *testing.T) {
	out := "failed: initial build failed: compiling Java failed\n  last lines of .mxcli/run.log:\n    WARNING: This is a vibe-coded PoC, alpha quality, use with caution.\n    javasource/x/Y.java:3: error: ';' expected\n"
	fs, note := buildFindings("the app did not build or boot", out, []byte("WARNING: This is a vibe-coded PoC, alpha quality, use with caution.\n"), "/p/App.mpr")
	if len(fs) != 1 || fs[0].Code != "BUILD" || !strings.Contains(fs[0].Message, "';' expected") || !strings.Contains(fs[0].Message, "compiling Java failed") {
		t.Fatalf("%+v", fs)
	}
	if strings.Contains(fs[0].Message, "vibe-coded") {
		t.Errorf("the banner is in the finding: %q", fs[0].Message)
	}
	if note != "" {
		t.Errorf("note %q: the finding already carries the reason", note)
	}
}

// Both paths of the build stage report the errors one by one.
func TestBuildStageReportsEachError(t *testing.T) {
	watched := &fakeApp{state: &docker.RunState{Phase: docker.PhaseRunning, Watch: true, PID: 7}, codes: map[string]int{"run wait": 1}, out: map[string]string{"run wait": waitFailure}}
	out, err := watched.runner().build()
	if err != nil || len(out.New) != 2 || out.New[1].Code != "CE1613" || !strings.Contains(out.Note, "did not apply") {
		t.Errorf("running app: %+v, %v", out, err)
	}
	boot := &fakeApp{codes: map[string]int{"run": 1}, out: map[string]string{"run": bootFailure}}
	out, err = boot.runner().build()
	if err != nil || len(out.New) != 2 || !strings.Contains(out.Note, "did not build or boot") {
		t.Errorf("boot: %+v, %v", out, err)
	}
}
