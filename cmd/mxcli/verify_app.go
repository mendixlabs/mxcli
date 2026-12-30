// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

// smokeChecker is the checker name the smoke baseline records.
const smokeChecker = "mxcli playwright check"

// exitCodeOf is a finished command's exit code, or -1 when it did not run.
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	if e, ok := err.(interface{ ExitCode() int }); ok {
		return e.ExitCode()
	}
	return -1
}

func (v *verifyRunner) state() *docker.RunState {
	read := v.runState
	if read == nil {
		read = docker.ReadRunState
	}
	alive := v.alive
	if alive == nil {
		alive = docker.PidAlive
	}
	st, err := read(v.project)
	if err != nil || st == nil || (st.Phase != docker.PhaseRunning && st.Phase != docker.PhaseStarting) || !alive(st.PID) {
		return nil
	}
	return st
}

// build makes sure a local app serves the model as it is now. An app already
// running for the project is the developer's: with --watch, `run wait` says
// whether it applied the current model, and verify never stops it. Without one,
// the stage boots an app on the runtime's built-in database (no PostgreSQL
// needed) and the run stops it at the end. There is no baseline: an app that
// does not build or boot is a failure, whatever it did before.
func (v *verifyRunner) build() (verify.Outcome, error) {
	if st := v.state(); st != nil {
		if !st.Watch {
			return verify.Outcome{}, fmt.Errorf("an app is running for this project without --watch, so it serves the model it booted with, not this change: stop it (`mxcli run stop -p %s`) or restart it with --watch", v.project)
		}
		stdout, stderr, err := v.sub("run", "wait", "-p", v.project)
		text := strings.TrimSpace(string(stdout))
		switch exitCodeOf(err) {
		case 0:
			return verify.Outcome{Note: "running app: " + firstLineOf(text)}, nil
		case 1:
			return verify.Outcome{New: []verify.Finding{v.buildFinding("the running app did not apply the model", text, stderr)}}, nil
		case 3:
			// It stopped between the state read and the wait: boot one below.
		default:
			return verify.Outcome{}, fmt.Errorf("mxcli run wait gave no result%s", verifyTail(stderr, err))
		}
	}
	args := append([]string{"run", "--local", "--detach"}, verifyDBArgs(v.db)...)
	args = append(args, "-p", v.project)
	if v.mxbuildPath != "" {
		args = append(args, "--mxbuild-path", v.mxbuildPath)
	}
	for _, c := range v.journeysConstants {
		args = append(args, "--constant", c)
	}
	stdout, stderr, err := v.sub(args...)
	text := strings.TrimSpace(string(stdout))
	switch exitCodeOf(err) {
	case 0:
		v.booted = true
		return verify.Outcome{Note: "booted for this run on " + verifyDBName(v.db) + ", stopped at the end: " + firstLineOf(text)}, nil
	case 1:
		return verify.Outcome{New: []verify.Finding{v.buildFinding("the app did not build or boot", text, stderr)}}, nil
	case 2:
		v.booted = true // still starting in the background: stop it with the run
		return verify.Outcome{}, fmt.Errorf("the app was still starting when the boot limit passed%s", verifyTail(stderr, err))
	default:
		return verify.Outcome{}, fmt.Errorf("could not run mxcli run: %v%s", err, verifyTail(stderr, nil))
	}
}

func (v *verifyRunner) buildFinding(what, stdout string, stderr []byte) verify.Finding {
	// The first line is the reason (`failed: initial build failed: ...`); the
	// rest is the end of the run log, which a long compiler message can fill.
	msg := what
	if first := firstLineOf(stdout); first != "" {
		msg += ": " + first
	}
	rest := strings.TrimSpace(strings.TrimPrefix(stdout, firstLineOf(stdout)) + "\n" + string(stderr))
	if rest != "" {
		msg += "\n" + verifyTailText(rest, 1200)
	}
	return verify.Finding{Stage: verify.StageBuild, Code: "BUILD", Severity: "error", Document: v.project,
		Message: msg, Key: "build\x00" + v.project, MxStage: -1}
}

// stopApp stops the app the build stage booted, and nothing else.
func (v *verifyRunner) stopApp() {
	if !v.booted {
		return
	}
	v.booted = false
	if _, stderr, err := v.sub("run", "stop", "-p", v.project); err != nil {
		fmt.Fprintf(os.Stderr, "verify: could not stop the app it booted (mxcli run stop -p %s)%s\n", v.project, verifyTail(stderr, err))
	}
}

// smoke loads the pages in a browser against the running app and compares the
// ones that fail with the smoke baseline. A page is keyed by its path and the
// role it was loaded as.
func (v *verifyRunner) smoke() (verify.Outcome, error) {
	st := v.state()
	if st == nil || (st.URL == "" && st.AppPort == 0) {
		return verify.Outcome{}, fmt.Errorf("no app is running for this project: run smoke with the build stage (--through smoke) or start one with `mxcli run --local --watch --detach -p %s`", v.project)
	}
	base := st.URL
	if base == "" {
		base = fmt.Sprintf("http://localhost:%d", st.AppPort)
	}
	check := v.pageCheck
	if check == nil {
		check = docker.RunPageCheck
	}
	res, err := check(docker.PageCheckOptions{BaseURL: base, Targets: v.smokePages, ProjectPath: v.project,
		Role: v.smokeRole, WaitMs: docker.DefaultPageWaitMs, Stdout: os.Stderr, Stderr: os.Stderr})
	if err != nil {
		return verify.Outcome{}, fmt.Errorf("the pages could not be checked: %v", err)
	}
	pages := v.smokePages
	if len(pages) == 0 {
		pages = []string{"/"}
	}
	checked := map[string]bool{}
	for _, p := range pages {
		checked["smoke\x00"+p+"\x00"+v.smokeRole] = true
	}
	inRun := func(f verify.Finding) bool { return checked[f.Key] }
	out, err := v.againstBaselineIn("smoke", filepath.Join(v.baselineDir, "smoke.json"), smokeChecker, "", verify.PageFindings(v.smokePages, res.Fails, v.smokeRole), false, inRun)
	if err != nil {
		return out, err
	}
	out.Note = joinVerifyNote(fmt.Sprintf("%d page(s) checked", len(pages)), out.Note)
	return out, nil
}

// verifyDBArgs are the run --local options for db: the built-in database when
// none is set.
func verifyDBArgs(db verify.Database) []string {
	if db.IsZero() {
		return []string{"--db-type", "hsqldb"}
	}
	var args []string
	for _, o := range []struct{ flag, value string }{{"--db-type", db.Type}, {"--db-host", db.Host}, {"--db-name", db.Name}, {"--db-user", db.User}, {"--db-password", db.Password}} {
		if o.value != "" {
			args = append(args, o.flag, o.value)
		}
	}
	return args
}

// verifyDBName says in words which database the app runs on.
func verifyDBName(db verify.Database) string {
	if db.IsZero() || db.Type == "hsqldb" {
		return "the built-in database"
	}
	name := "PostgreSQL"
	if db.Type != "" && db.Type != "postgresql" {
		name = db.Type
	}
	if db.Name != "" {
		name += " (" + db.Name + ")"
	}
	return name
}
