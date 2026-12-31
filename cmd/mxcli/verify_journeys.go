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
	builtIn := v.db.BuiltIn()
	var notes []string
	if !v.booted {
		// The developer's app: usable when it runs with what the journeys were
		// recorded with, since verify cannot change a running app's constants or
		// database.
		unchecked, err := v.sameRunningApp(st.Args)
		if err != nil {
			return verify.Outcome{}, err
		}
		if len(unchecked) > 0 {
			notes = append(notes, fmt.Sprintf("the running app's value of %s is not stored with the run (a literal value is redacted), so only the name was compared: start it with Module.Name=@env:VAR to have the value checked too", strings.Join(unchecked, ", ")))
		}
		builtIn = runArgValue(st.Args, "--db-type") == "hsqldb"
	}
	url := st.URL
	if url == "" {
		url = fmt.Sprintf("http://localhost:%d", st.AppPort)
	}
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

	if len(run.Findings) > 0 && builtIn {
		notes = append(notes, "the app runs on the built-in database, where some journeys that pass on PostgreSQL fail (row locks such as SELECT ... FOR UPDATE, SQL dialect): boot it with --db-type postgresql to rule that out")
	}

	path := filepath.Join(v.baselineDir, "journeys.json")
	out, err := v.againstBaselineIn("journeys", path, journeysChecker, "", run.Findings, false, nil)
	if err != nil {
		return out, err
	}
	if out.Recorded {
		var db *verify.Database
		if !v.db.IsZero() {
			d := v.db
			if d.Password != "" && !strings.HasPrefix(d.Password, "@env:") && !strings.HasPrefix(d.Password, "@file:") {
				d.Password = "" // a literal password is never written to a committed file
				notes = append(notes, "the database password was not recorded: give it as --db-password @env:VAR (or @file:path) to record it, or pass it on every run")
			}
			db = &d
		}
		if err := verify.SetBaselineJourneys(path, v.journeysCmd, v.journeysConstants, db); err != nil {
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

// journeysConfig is what the journeys run with: the command, the constants and
// database the app is booted with.
type journeysConfig struct {
	Cmd       string
	Constants []string
	DB        verify.Database
}

// verifyJourneysConfig settles the journeys configuration: the flags when given,
// else what journeys.json recorded (constants and database each on their own).
// A command that differs from the recorded one is refused unless the baseline
// is being re-recorded: the baseline holds that command's failures, not this
// one's.
func verifyJourneysConfig(flags journeysConfig, update bool, path string) (journeysConfig, error) {
	b, err := verify.LoadMxBaseline(path)
	if err != nil {
		return journeysConfig{}, err
	}
	if b == nil || b.Command == "" {
		return flags, nil
	}
	if flags.Cmd != "" && flags.Cmd != b.Command {
		if !update {
			return journeysConfig{}, fmt.Errorf("--journeys-cmd %q is not the command the journeys baseline was recorded with (%q): record it again with --update-baseline", flags.Cmd, b.Command)
		}
		return flags, nil
	}
	out := journeysConfig{Cmd: b.Command, Constants: slices.Clone(flags.Constants), DB: flags.DB}
	if len(out.Constants) == 0 {
		out.Constants = slices.Clone(b.Constants)
	}
	if out.DB.IsZero() && b.Database != nil {
		out.DB = *b.Database
	}
	return out, nil
}

// sameRunningApp refuses a running app whose constants or database type are not
// the ones the journeys run with, naming the difference. The run state stores a
// literal constant value redacted, so for those only the name can be compared:
// they are returned, to be said in the result.
func (v *verifyRunner) sameRunningApp(args []string) (unchecked []string, err error) {
	running := runArgValues(args, "--constant")
	want := slices.Clone(v.journeysConstants)
	slices.Sort(running)
	slices.Sort(want)
	same := len(running) == len(want)
	if same {
		have := map[string]string{}
		for _, c := range running {
			n, val, _ := strings.Cut(c, "=")
			have[n] = val
		}
		for _, c := range want {
			n, val, _ := strings.Cut(c, "=")
			got, ok := have[n]
			switch {
			case !ok:
				same = false
			case got == redactedValue:
				unchecked = append(unchecked, n)
			case got != val:
				same = false
			}
		}
	}
	if !same {
		return nil, fmt.Errorf("the app running for this project has constants [%s], the journeys need [%s]: stop it (`mxcli run stop -p %s`) so the build stage boots one with them, or start it with those",
			strings.Join(running, ", "), strings.Join(want, ", "), v.project)
	}
	if !v.db.IsZero() {
		have := runArgValue(args, "--db-type")
		if have == "" {
			have = "postgresql"
		}
		want := v.db.Type
		if want == "" {
			want = "postgresql"
		}
		if have != want {
			return nil, fmt.Errorf("the app running for this project uses the %s database, the journeys run on %s: stop it (`mxcli run stop -p %s`) so the build stage boots one on it", have, want, v.project)
		}
	}
	return unchecked, nil
}

// runArgValues are the values of every flag in a recorded run's arguments, as
// "--flag value" or "--flag=value".
func runArgValues(args []string, flag string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == flag && i+1 < len(args):
			out = append(out, args[i+1])
			i++
		case strings.HasPrefix(args[i], flag+"="):
			out = append(out, strings.TrimPrefix(args[i], flag+"="))
		}
	}
	return out
}

// runArgValue is the last value of flag in a recorded run's arguments, or "".
func runArgValue(args []string, flag string) string {
	vs := runArgValues(args, flag)
	if len(vs) == 0 {
		return ""
	}
	return vs[len(vs)-1]
}
