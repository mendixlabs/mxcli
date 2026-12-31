// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

const playwrightJUnit = `<testsuites><testsuite name="journeys/shift.spec.ts">
<testcase name="swap a shift" classname="journeys/shift.spec.ts"><failure message="two dialogs opened"/></testcase>
<testcase name="open the board" classname="journeys/shift.spec.ts"/>
</testsuite></testsuites>`

type fakeShell struct {
	env    map[string]string
	junit  string // written to $MXCLI_JUNIT when set
	code   int
	output string
	calls  int
}

func (f *fakeShell) run(command string, env []string) ([]byte, error) {
	f.calls++
	f.env = map[string]string{}
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		f.env[k] = v
	}
	if f.junit != "" {
		_ = os.WriteFile(f.env["MXCLI_JUNIT"], []byte(f.junit), 0o644)
	}
	var err error
	if f.code != 0 {
		err = exitErr(f.code)
	}
	return []byte(f.output), err
}

func journeysRunner(t *testing.T, sh *fakeShell, app *fakeApp) *verifyRunner {
	dir := t.TempDir()
	v := app.runner()
	v.project, v.baselineDir = filepath.Join(dir, "App.mpr"), dir
	v.journeysCmd, v.shell = "npx playwright test", sh.run
	return v
}

func runningApp() *fakeApp {
	return &fakeApp{state: &docker.RunState{Phase: docker.PhaseRunning, Watch: true, PID: 7, URL: "http://127.0.0.1:8080/"}}
}

// The command gets the app's URL and a JUnit path; its failing journeys are
// compared with the baseline by file and name, and the baseline keeps the
// command so the next run needs no flag.
func TestJourneysCompareWithTheBaseline(t *testing.T) {
	sh := &fakeShell{junit: playwrightJUnit, code: 1}
	app := runningApp()
	v := journeysRunner(t, sh, app)
	v.update, v.acceptErrors = true, true
	if _, err := v.journeys(); err != nil {
		t.Fatal(err)
	}
	if sh.env["MXCLI_APP_URL"] != "http://127.0.0.1:8080/" || sh.env["MXCLI_JUNIT"] == "" || sh.env["PLAYWRIGHT_JUNIT_OUTPUT_NAME"] != sh.env["MXCLI_JUNIT"] {
		t.Errorf("env %v", sh.env)
	}
	b, err := verify.LoadMxBaseline(filepath.Join(v.baselineDir, "journeys.json"))
	if err != nil || b == nil || b.Command != "npx playwright test" || len(b.Findings) != 1 {
		t.Fatalf("recorded %+v, %v", b, err)
	}
	// Next run: the known failure is pre-existing, a new one is new.
	v.update, v.acceptErrors = false, false
	sh.junit = strings.Replace(playwrightJUnit, `<testcase name="open the board" classname="journeys/shift.spec.ts"/>`,
		`<testcase name="open the board" classname="journeys/shift.spec.ts"><failure message="Escape lost"/></testcase>`, 1)
	out, err := v.journeys()
	if err != nil || len(out.New) != 1 || out.New[0].Element != "open the board" || out.PreExisting != 1 {
		t.Errorf("second run: %+v, %v", out, err)
	}
}

// Without a JUnit report the exit code is the verdict, as one finding for the
// whole command.
func TestJourneysWithoutJUnit(t *testing.T) {
	sh := &fakeShell{code: 1, output: "1 failed\n"}
	v := journeysRunner(t, sh, runningApp())
	if err := verify.WriteMxBaseline(filepath.Join(v.baselineDir, "journeys.json"), journeysChecker, "", nil); err != nil {
		t.Fatal(err)
	}
	out, err := v.journeys()
	if err != nil || len(out.New) != 1 || !strings.Contains(out.New[0].Message, "1 failed") {
		t.Errorf("exit 1, no JUnit: %+v, %v", out, err)
	}
	sh.code = 0
	if out, err := v.journeys(); err != nil || len(out.New) != 0 {
		t.Errorf("exit 0, no JUnit: %+v, %v", out, err)
	}
	// A command that cannot be started is not a pass.
	sh.code = -1
	v.shell = func(string, []string) ([]byte, error) { return nil, os.ErrNotExist }
	if _, err := v.journeys(); err == nil {
		t.Error("a command that did not run passed")
	}
}

// Sessions: an app verify did not boot has a developer's sessions, and the
// unlicensed runtime allows six, so the stage frees them first. An app verify
// booted is fresh. Constants only reach an app verify boots: with a running app
// the journeys would run on the wrong values, so the stage refuses.
func TestJourneysSessionsAndConstants(t *testing.T) {
	sh := &fakeShell{}
	app := runningApp()
	v := journeysRunner(t, sh, app)
	_ = verify.WriteMxBaseline(filepath.Join(v.baselineDir, "journeys.json"), journeysChecker, "", nil)
	if _, err := v.journeys(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(app.calls, "\n"), "run clear-sessions -p "+v.project) {
		t.Errorf("sessions were not cleared on the developer's app: %v", app.calls)
	}
	app.calls = nil
	v.booted = true
	if _, err := v.journeys(); err != nil || len(app.calls) != 0 {
		t.Errorf("on a fresh boot: %v, %v", app.calls, err)
	}

	v.booted = false
	v.journeysConstants = []string{"Sim.Clock=fast"}
	if _, err := v.journeys(); err == nil || !strings.Contains(err.Error(), "Sim.Clock=fast") {
		t.Errorf("constants on an app verify did not boot: %v", err)
	}
	// The boot carries them.
	boot := &fakeApp{codes: map[string]int{"run wait": 3}}
	bv := boot.runner()
	bv.journeysConstants = []string{"Sim.Clock=fast"}
	if _, err := bv.build(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(boot.calls, "\n"), "--constant Sim.Clock=fast") {
		t.Errorf("the boot did not set the constants: %v", boot.calls)
	}
}

// The command comes from the baseline; a flag that disagrees with it without
// --update-baseline would compare one command's results with another's.
func TestVerifyJourneysConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "journeys.json")
	if c, err := verifyJourneysConfig(journeysConfig{}, false, p); err != nil || c.Cmd != "" {
		t.Errorf("nothing recorded, no flag: %+v, %v", c, err)
	}
	_ = verify.WriteMxBaseline(p, journeysChecker, "", nil)
	_ = verify.SetBaselineJourneys(p, "npx playwright test", []string{"Sim.Clock=fast"}, nil)
	if c, err := verifyJourneysConfig(journeysConfig{}, false, p); err != nil || c.Cmd != "npx playwright test" || len(c.Constants) != 1 {
		t.Errorf("from the baseline: %+v, %v", c, err)
	}
	if _, err := verifyJourneysConfig(journeysConfig{Cmd: "npm run e2e"}, false, p); err == nil {
		t.Error("a different command was compared with the recorded one's results")
	}
	if c, err := verifyJourneysConfig(journeysConfig{Cmd: "npm run e2e"}, true, p); err != nil || c.Cmd != "npm run e2e" {
		t.Errorf("re-recording with a new command: %+v, %v", c, err)
	}
}

// journeys.json is a required baseline, like smoke.json: without it every
// failing journey would read as new.
func TestJourneysBaselineIsRequired(t *testing.T) {
	dir := t.TempDir()
	if got := verifyMissingBaselines([]string{verify.StageJourneys}, dir, false); got[verify.StageJourneys] != filepath.Join(dir, "journeys.json") {
		t.Errorf("missing: %v", got)
	}
	if got := verifyMissingBaselines([]string{verify.StageJourneys}, dir, true); len(got) != 0 {
		t.Errorf("recording needs none: %v", got)
	}
}
