// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

// journeysChecker names what wrote journeys.json.
const journeysChecker = "verify journeys"

// journeys runs the project's own end-to-end command against the app the build
// stage started or found, and compares the journeys that fail with the
// baseline's. The command gets the app's URL in MXCLI_APP_URL and a path for a
// JUnit report in MXCLI_JUNIT (also PLAYWRIGHT_JUNIT_OUTPUT_NAME, so
// `npx playwright test --reporter=junit` needs no configuration). With a report,
// a journey is keyed by its file and name; without one the exit code is the
// verdict, as one finding for the whole command.
func (v *verifyRunner) journeys() (verify.Outcome, error) {
	st := v.state()
	if st == nil || (st.URL == "" && st.AppPort == 0) {
		return verify.Outcome{}, fmt.Errorf("no app is running for this project: run journeys with the build stage (--through journeys) or start one with `mxcli run --local --watch --detach -p %s`", v.project)
	}
	if !v.booted && len(v.journeysConstants) > 0 {
		return verify.Outcome{}, fmt.Errorf("the journeys need constants (%s) that only reach an app verify boots, and an app is already running for this project: stop it (`mxcli run stop -p %s`) so the build stage boots one with them",
			strings.Join(v.journeysConstants, ", "), v.project)
	}
	url := st.URL
	if url == "" {
		url = fmt.Sprintf("http://localhost:%d", st.AppPort)
	}
	var notes []string
	if !v.booted {
		// The developer's app holds their sign-ins, and the unlicensed runtime
		// allows six: free them so a journey's sign-in is not the seventh.
		if _, stderr, err := v.sub("run", "clear-sessions", "-p", v.project); err != nil {
			notes = append(notes, "the running app's sessions could not be cleared, so a journey's sign-in may hit the 6-session limit"+strings.ReplaceAll(verifyTail(stderr, err), "\n", " "))
		} else {
			notes = append(notes, "the running app's sessions were cleared")
		}
	}

	junit, err := os.CreateTemp("", "mxcli-verify-journeys-*.xml")
	if err != nil {
		return verify.Outcome{}, err
	}
	junitPath := junit.Name()
	junit.Close()
	os.Remove(junitPath) // the command creates it; an empty file is not a report
	defer os.Remove(junitPath)

	shell := v.shell
	if shell == nil {
		shell = v.runShell
	}
	output, runErr := shell(v.journeysCmd, []string{"MXCLI_APP_URL=" + url, "MXCLI_JUNIT=" + junitPath, "PLAYWRIGHT_JUNIT_OUTPUT_NAME=" + junitPath})
	code := exitCodeOf(runErr)
	if code < 0 || code == 126 || code == 127 {
		return verify.Outcome{}, fmt.Errorf("the journeys command (%s) did not run%s", v.journeysCmd, verifyTail(output, runErr))
	}

	var run verify.JUnitRun
	if data, err := os.ReadFile(junitPath); err == nil && len(bytes.TrimSpace(data)) > 0 {
		if run, err = verify.JourneyFindings(data); err != nil {
			return verify.Outcome{}, fmt.Errorf("the journeys' JUnit report could not be read: %v", err)
		}
		if code != 0 && len(run.Findings) == 0 {
			// Exit non-zero with every journey passed: the command failed outside
			// any journey (setup, a global hook).
			run.Findings = append(run.Findings, v.journeysCommandFinding(code, output))
		}
		notes = append([]string{fmt.Sprintf("%d journey(s) ran", run.Ran)}, notes...)
	} else {
		if code != 0 {
			run.Findings = []verify.Finding{v.journeysCommandFinding(code, output)}
		}
		notes = append([]string{"no JUnit report at $MXCLI_JUNIT, so the exit code is the verdict"}, notes...)
	}

	path := filepath.Join(v.baselineDir, "journeys.json")
	out, err := v.againstBaselineIn("journeys", path, journeysChecker, "", run.Findings, false, nil)
	if err != nil {
		return out, err
	}
	if out.Recorded {
		if err := verify.SetBaselineCommand(path, v.journeysCmd, v.journeysConstants); err != nil {
			return out, err
		}
	}
	out.Note = joinVerifyNote(strings.Join(notes, "; "), out.Note)
	return out, nil
}

func (v *verifyRunner) journeysCommandFinding(code int, output []byte) verify.Finding {
	msg := fmt.Sprintf("exited %d", code)
	if tail := strings.TrimSpace(string(output)); tail != "" {
		msg += ": " + verifyTailText(tail, 600)
	}
	return verify.Finding{Stage: verify.StageJourneys, Code: "FAIL", Severity: "error", Document: v.journeysCmd,
		Message: msg, Key: "journeys\x00command\x00" + v.journeysCmd, MxStage: -1}
}

// runShell runs command with sh -c in the project's directory, its output
// echoed to our stderr (stdout carries verify's report) and kept for the
// finding.
func (v *verifyRunner) runShell(command string, env []string) ([]byte, error) {
	c := exec.Command("sh", "-c", command)
	c.Dir = filepath.Dir(v.project)
	c.Env = append(os.Environ(), env...)
	var buf bytes.Buffer
	c.Stdout = io.MultiWriter(os.Stderr, &buf)
	c.Stderr = io.MultiWriter(os.Stderr, &buf)
	err := c.Run()
	return buf.Bytes(), err
}

// verifyJourneysConfig settles the journeys command and constants: the flags
// when given, else what journeys.json recorded. A flag that differs from the
// recorded command is refused unless the baseline is being re-recorded: the
// baseline holds that command's failures, not this one's.
func verifyJourneysConfig(cmd string, constants []string, update bool, path string) (string, []string, error) {
	b, err := verify.LoadMxBaseline(path)
	if err != nil {
		return "", nil, err
	}
	if b == nil || b.Command == "" {
		return cmd, constants, nil
	}
	if cmd == "" {
		if len(constants) == 0 {
			constants = b.Constants
		}
		return b.Command, constants, nil
	}
	if cmd != b.Command && !update {
		return "", nil, fmt.Errorf("--journeys-cmd %q is not the command the journeys baseline was recorded with (%q): record it again with --update-baseline", cmd, b.Command)
	}
	if len(constants) == 0 && cmd == b.Command {
		constants = b.Constants
	}
	return cmd, slices.Clone(constants), nil
}
