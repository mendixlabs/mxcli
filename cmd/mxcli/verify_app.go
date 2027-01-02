// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
			fs, note := buildFindings("the running app did not apply the model", text, stderr, v.project)
			return verify.Outcome{New: fs, Note: note}, nil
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
		fs, note := buildFindings("the app did not build or boot", text, stderr, v.project)
		return verify.Outcome{New: fs, Note: note}, nil
	case 2:
		v.booted = true // still starting in the background: stop it with the run
		return verify.Outcome{}, fmt.Errorf("the app was still starting when the boot limit passed%s", verifyTail(stderr, err))
	default:
		return verify.Outcome{}, fmt.Errorf("could not run mxcli run: %v%s", err, verifyTail(stderr, nil))
	}
}

// buildProblemLine is one error line of a failed build, as `run wait` and a
// failed boot print it: "[CE0117] Error(s) in expression. — at Module /
// Document / Element" (docker.BuildResult.ErrorSummary).
var buildProblemLine = regexp.MustCompile(`^\s*\[([A-Z]{2}\d{4})\]\s+(.*?)(?:\s+— at\s+(.+?))?\s*$`)

// mxcliBanner is the warning every mxcli command prints on stderr; it is not
// part of any build's output.
const mxcliBanner = "WARNING: This is a vibe-coded PoC"

// buildFindings turns a failed build's output into findings: one per coded
// error, with its code, document (Module.Document, as the mxcheck stage writes
// it) and element, the reason in the note. A failure with no coded error (a
// Java action that does not compile, a runtime that did not start) is one BUILD
// finding carrying the reason and the end of the log.
func buildFindings(what, stdout string, stderr []byte, project string) ([]verify.Finding, string) {
	var fs []verify.Finding
	seen := map[string]bool{}
	for _, line := range strings.Split(stdout, "\n") {
		m := buildProblemLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		code, msg, doc, element := m[1], m[2], "", ""
		if parts := strings.Split(m[3], " / "); m[3] != "" {
			doc = parts[0]
			if len(parts) > 1 {
				doc += "." + parts[1]
			}
			if len(parts) > 2 {
				element = strings.Join(parts[2:], " / ")
			}
		}
		key := "build\x00" + code + "\x00" + doc + "\x00" + element + "\x00" + msg
		if seen[key] {
			continue // the reason and the log tail can print the same error
		}
		seen[key] = true
		fs = append(fs, verify.Finding{Stage: verify.StageBuild, Code: code, Severity: "error", Document: doc,
			Element: element, Message: msg, Key: key, MxStage: -1})
	}
	if len(fs) > 0 {
		note := what
		if first := firstLineOf(stdout); first != "" {
			note += ": " + first
		}
		return fs, note
	}

	msg := what
	if first := firstLineOf(stdout); first != "" {
		msg += ": " + first
	}
	var rest []string
	for _, line := range strings.Split(strings.TrimPrefix(stdout, firstLineOf(stdout))+"\n"+string(stderr), "\n") {
		if strings.TrimSpace(line) != "" && !strings.Contains(line, mxcliBanner) {
			rest = append(rest, line)
		}
	}
	if len(rest) > 0 {
		msg += "\n" + verifyTailText(strings.TrimSpace(strings.Join(rest, "\n")), 1200)
	}
	return []verify.Finding{{Stage: verify.StageBuild, Code: "BUILD", Severity: "error", Document: project,
		Message: msg, Key: "build\x00" + project, MxStage: -1}}, ""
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
