// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

// exitErr is a command that ran and exited with a code, as *exec.ExitError is.
type exitErr int

func (e exitErr) Error() string { return "exit status" }
func (e exitErr) ExitCode() int { return int(e) }

// fakeApp records the mxcli commands the build stage runs and answers them.
type fakeApp struct {
	state *docker.RunState
	codes map[string]int // first argument(s) -> exit code
	out   map[string]string
	calls []string
}

func (f *fakeApp) sub(args ...string) ([]byte, []byte, error) {
	key := args[0]
	if args[0] == "run" && len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		key = "run " + args[1]
	}
	f.calls = append(f.calls, strings.Join(args, " "))
	var err error
	if c := f.codes[key]; c != 0 {
		err = exitErr(c)
	}
	return []byte(f.out[key]), nil, err
}

func (f *fakeApp) runner() *verifyRunner {
	return &verifyRunner{project: "/p/App.mpr", subFn: f.sub,
		runState: func(string) (*docker.RunState, error) { return f.state, nil }, alive: func(int) bool { return true }}
}

func TestBuildBootsAnAppAndStopsItAfterwards(t *testing.T) {
	f := &fakeApp{codes: map[string]int{"run wait": 3}}
	v := f.runner()
	out, err := v.build()
	if err != nil || len(out.New) != 0 {
		t.Fatalf("build: %+v, %v", out, err)
	}
	if !strings.Contains(strings.Join(f.calls, "\n"), "run --local --detach --db-type hsqldb -p /p/App.mpr") {
		t.Errorf("no boot on the built-in database:\n%s", strings.Join(f.calls, "\n"))
	}
	v.stopApp()
	if f.calls[len(f.calls)-1] != "run stop -p /p/App.mpr" {
		t.Errorf("the app the run booted was left running: %v", f.calls)
	}
}

// An app that is already up is the developer's: build waits for it to apply the
// change and never stops it.
func TestBuildUsesTheRunningApp(t *testing.T) {
	f := &fakeApp{state: &docker.RunState{Phase: docker.PhaseRunning, Watch: true, PID: 7}, out: map[string]string{"run wait": "applied: build #3 via reload in 1.4s\n"}}
	v := f.runner()
	out, err := v.build()
	if err != nil || len(out.New) != 0 || !strings.Contains(out.Note, "applied: build #3") {
		t.Fatalf("build: %+v, %v", out, err)
	}
	v.stopApp()
	for _, c := range f.calls {
		if strings.HasPrefix(c, "run --local") || strings.HasPrefix(c, "run stop") {
			t.Errorf("touched the developer's app: %q", c)
		}
	}
}

func TestBuildFailures(t *testing.T) {
	// The running app could not apply the change: a finding, with its reason.
	f := &fakeApp{state: &docker.RunState{Phase: docker.PhaseRunning, Watch: true, PID: 7}, codes: map[string]int{"run wait": 1},
		out: map[string]string{"run wait": "failed: build #4 (build): Build failed\n  [CE0109] x\n"}}
	out, err := f.runner().build()
	if err != nil || len(out.New) != 1 || out.New[0].Severity != "error" || out.New[0].Code != "CE0109" || !strings.Contains(out.Note, "Build failed") {
		t.Errorf("a failed apply: %+v, %v", out, err)
	}
	// A booted app that did not come up: a finding, and nothing to stop.
	// The reason line leads even when the log tail after it is long.
	f = &fakeApp{codes: map[string]int{"run wait": 3, "run": 1}, out: map[string]string{"run": "failed: An error occurred while compiling Java actions\n" + strings.Repeat("log line\n", 400)}}
	v := f.runner()
	out, err = v.build()
	if err != nil || len(out.New) != 1 || !strings.HasPrefix(out.New[0].Message, "the app did not build or boot: failed: An error occurred while compiling Java actions") {
		t.Errorf("a failed boot: %+v, %v", out, err)
	}
	// An app running without --watch serves the model it booted with: it cannot
	// show the change, and restarting someone's app is not verify's call.
	f = &fakeApp{state: &docker.RunState{Phase: docker.PhaseRunning, Watch: false, PID: 7}}
	if _, err := f.runner().build(); err == nil || !strings.Contains(err.Error(), "--watch") {
		t.Errorf("an app without --watch: %v", err)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "run") {
			t.Errorf("ran %q against an app without --watch", c)
		}
	}
	// A wait that timed out could not decide.
	f = &fakeApp{state: &docker.RunState{Phase: docker.PhaseRunning, Watch: true, PID: 7}, codes: map[string]int{"run wait": 2}}
	if _, err := f.runner().build(); err == nil {
		t.Error("a timed-out wait was not an error")
	}
	_ = errors.New
}

func TestSmokeComparesFailingPagesWithTheBaseline(t *testing.T) {
	dir := t.TempDir()
	known := verify.PageFindings([]string{"/p/old"}, [][]string{{"console error"}}, "")
	if err := verify.WriteMxBaseline(filepath.Join(dir, "smoke.json"), "mxcli playwright check", "", known); err != nil {
		t.Fatal(err)
	}
	var got docker.PageCheckOptions
	v := &verifyRunner{project: "/p/App.mpr", baselineDir: dir, smokePages: []string{"/p/old", "/p/new"},
		runState: func(string) (*docker.RunState, error) {
			return &docker.RunState{Phase: docker.PhaseRunning, URL: "http://localhost:8123", PID: 7}, nil
		},
		alive: func(int) bool { return true },
		pageCheck: func(o docker.PageCheckOptions) (docker.PageCheckResult, error) {
			got = o
			return docker.PageCheckResult{Pages: 2, Failed: 2, Fails: [][]string{{"console error"}, {"error banner: x"}}}, nil
		}}
	out, err := v.smoke()
	if err != nil {
		t.Fatal(err)
	}
	if got.BaseURL != "http://localhost:8123" || len(got.Targets) != 2 {
		t.Errorf("checked %q %v", got.BaseURL, got.Targets)
	}
	if len(out.New) != 1 || out.New[0].Document != "/p/new" || out.PreExisting != 1 {
		t.Errorf("only /p/new is new: %+v", out)
	}
	// No app: nothing to load, which is not a pass.
	v.runState = func(string) (*docker.RunState, error) { return nil, nil }
	if _, err := v.smoke(); err == nil {
		t.Error("smoke with no app running was not an error")
	}
}
