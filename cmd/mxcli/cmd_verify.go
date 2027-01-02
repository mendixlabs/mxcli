// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/testrunner"
	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

var verifyCmd = &cobra.Command{
	Use:   "verify [script.mdl...]",
	Short: "One gate: check, lint and mx check, reporting only what a change made worse",
	Long: `Run the checks that answer "did my change break anything?" in one command, in
pipeline order, and report only the findings that are new against a baseline.

  check     mxcli check on the scripts given as arguments (skipped without any)
  exec      apply the scripts; only with --apply, and only if check passed
  lint      mxcli lint on the project, against its baseline
  mxcheck   mx check on a copy of the project, against its baseline
  test      mxcli test --local on tests/ (or --tests) and, without --tests, the
            project's native testflows (Mendix 11.18+, mxcli test --testflows),
            against one baseline: boots the app (~30s cold per kind), so it runs
            only when asked for
  build     a local app serving the model as it is now: the running
            run --local --watch app applies it (run wait), or one is booted on
            the built-in database for this run and stopped at the end (~40s).
            No baseline: an app that does not build or boot fails
  smoke     playwright check on --smoke-page pages (default the root) of that
            app, signed in as --smoke-role's demo user, against its baseline;
            skipped when build did not pass
  journeys  the project's own end-to-end command (--journeys-cmd, recorded in
            journeys.json) against that app, its failing journeys read from
            the JUnit it writes to $MXCLI_JUNIT, against its baseline; skipped
            when build did not pass, or when there is no command. The app
            verify boots uses the built-in database unless --db-type and the
            other --db-* options say otherwise; they are recorded with the
            command (a password only as @env:VAR or @file:path)
  report    the quality report's scores as one line (mxcli report, ~3s), with
            how each moved since report.json when there is one; a summary,
            not a gate: it never changes the exit code, not even when a score fell

You say how far it runs. --through <stage> runs every stage up to and including
that one (--through exec is check and exec in one call); --stages names an explicit
set. Without either it runs lint and mxcheck (check too, if scripts are given), and
with --apply it runs through mxcheck. The test, build, smoke, journeys and report stages
are never defaults: ask for them with --through or --stages (--through report runs them all). --through without --apply leaves exec out.

--quick is the check after each change, and the default the one before calling
it done. With a run --local --watch app running, --quick runs check, exec (with
--apply) and build: the app applies the change through the mxbuild it keeps
warm, in a few seconds where mx check pays ~8 s of start-up on every call. A
build reports no warnings and misses some errors mx check finds, so it does not
replace mxcheck. Without a watched app --quick says so and runs the default
stages; the default stages, run while one is up, print a note naming --quick.

Scripts are applied only with --apply. Without it they are checked and not
applied, so lint and mxcheck describe the project WITHOUT them, and the result
says so. With --apply a failed check writes nothing and skips everything after it,
and a script exec refuses skips lint and mxcheck (they would judge a project
without the change). A stage that fails AFTER exec leaves the applied change in the
project: the result then says the scripts were applied, and the undo is yours (git).
Several scripts are checked as one ordered set, as
"mxcli check" does, and applied in order; exec is not transactional across files,
so a failure part-way leaves the earlier ones applied, and the finding says how far
it got.

From lint on, every selected stage runs, so one result carries every stage's
findings; use --fail-fast to stop at the first stage that fails. mx check is the authority:
mxcli check cannot yet predict everything it rejects, so a project that passes
check and lint can still fail mxcheck.

--update-baseline refuses (exit 2) when the run has errors the baseline does not
already hold; --accept-errors records them on purpose.

Baselines live in --baseline-dir (default verify-baseline/ next to the project):
lint.json is a ` + "`mxcli lint --baseline`" + ` file, mxcheck.json records mx check's
findings by their element IDs, test.json the tests that fail, by file and
@test name (a renamed test is another test), smoke.json the pages that fail,
by path and --smoke-role, journeys.json the journeys that fail, by file and name,
with the command and its constants, and report.json the scores (optional: without it the
report line cannot say a score fell). Without one a stage cannot tell what a change
added from what the project already had, so verify refuses (exit 2) before any
stage runs, and with --apply nothing is written. Record the current state with
--update-baseline on the project before your change (commit the files); the run
then reports what it recorded and exits 0.

--base <ref> takes the baselines from a git ref instead: it checks the commit
out into a temporary worktree, records lint, mxcheck and test baselines there
(the base's errors included) and compares the project with them. Recordings are
cached per commit, so only the first run against a ref pays for it. It cannot be
combined with --update-baseline or --baseline-dir.

mx check reports errors in stages: an earlier-stage error hides later ones. A
finding that appears only because the baseline's earlier error was fixed is
"unmasked" and does not fail the gate (--strict makes it); a baseline finding
that disappears only because a new earlier-stage error hides it is "hidden", not
resolved.

Exit codes:
  0       nothing new
  1       usage error
  2       a stage could not run (no mx, ...), and nothing failed
  16+bits a stage failed; the bits say which: 1 check, 2 lint, 4 mxcheck, 8 exec,
          32 test, 64 smoke or journeys, 128 build (18 = lint failed, 22 = lint and mxcheck
          failed, 24 = exec refused, 48 = a test newly fails, 80 = a page newly
          fails or a journey newly fails, 144 = the app does not build or boot)

--format json prints one document: a list of stages with status, duration and
every new finding of each, and the exit code. The text output lists only the new
findings that fail the gate at --fail-on and counts the rest by severity, with the
command that accepts them.

Examples:
  mxcli verify -p app.mpr --update-baseline     # record the current state
  mxcli verify -p app.mpr                       # lint + mx check against it
  mxcli verify -p app.mpr script.mdl            # also check the script (not applied)
  mxcli verify -p app.mpr --apply script.mdl    # check, exec, lint, mx check in one call
  mxcli verify -p app.mpr --quick --apply script.mdl   # after each change, with run --local --watch up
  mxcli verify -p app.mpr --apply script.mdl --through exec   # check and exec only
  mxcli verify -p app.mpr --stages lint --format json
  mxcli verify -p app.mpr --base main           # what this branch made worse than main
  mxcli verify -p app.mpr --through test        # lint, mx check and the tests
  mxcli verify -p app.mpr --stages test --update-baseline   # record which tests fail
  mxcli verify -p app.mpr --through smoke --smoke-page /p/orders   # up to the browser check
  mxcli verify -p app.mpr --stages smoke --update-baseline  # record which pages fail
  mxcli verify -p app.mpr --through journeys --journeys-cmd "npx playwright test --reporter=junit" --update-baseline
  mxcli verify -p app.mpr --through journeys                # the recorded command, against its baseline
  mxcli verify -p app.mpr --stages report --update-baseline # record the scores
  mxcli verify -p app.mpr --apply script.mdl --through report  # everything, plus the score
`,
	Run: func(cmd *cobra.Command, args []string) {
		os.Exit(runVerify(cmd, args))
	},
}

func init() {
	verifyCmd.Flags().StringSlice("stages", nil, "Stages to run, as an explicit set: check, exec, lint, mxcheck, test, build, smoke, journeys, report (default: lint and mxcheck, and with --apply check and exec first)")
	verifyCmd.Flags().Bool("quick", false, "The check after each change: check, exec (with --apply) and build against the running run --local --watch app, in seconds; without one, the default stages. It reports no warnings and misses some errors mx check finds, so run the default before calling a change done")
	verifyCmd.Flags().String("through", "", "Run every stage up to and including this one, in pipeline order: check, exec, lint, mxcheck, test, build, smoke, journeys, report (without --apply, exec is left out)")
	verifyCmd.Flags().Bool("apply", false, "Apply the scripts: check them, and only if they pass, exec them, then run lint and mxcheck on the result. Writes the project")
	verifyCmd.Flags().Bool("fail-fast", false, "Stop at the first stage that fails instead of running every stage")
	verifyCmd.Flags().String("fail-on", "error", "Lowest severity of a new finding that fails the gate: error or warning")
	verifyCmd.Flags().Bool("strict", false, "Also fail on unmasked mx check findings (errors an earlier baseline error was hiding)")
	verifyCmd.Flags().String("baseline-dir", "", "Where the baselines live (default verify-baseline/ next to the project)")
	verifyCmd.Flags().StringArray("smoke-page", nil, "A page the smoke stage loads, as a path relative to the app root (/p/customers) or a URL; repeatable (default the app's root)")
	verifyCmd.Flags().String("journeys-cmd", "", "The journeys stage's command, run with sh -c in the project's directory against the app (MXCLI_APP_URL), writing JUnit to $MXCLI_JUNIT; recorded in journeys.json, so later runs need no flag")
	verifyCmd.Flags().StringArray("journeys-constant", nil, "Module.Name=value the app is booted with for the journeys (as run --constant); repeatable, recorded with the command")
	verifyCmd.Flags().String("db-type", "", "Database the build stage boots the app on: hsqldb (the built-in one, the default) or postgresql; recorded with the journeys")
	verifyCmd.Flags().String("db-host", "", "With --db-type postgresql: host:port (as run --local)")
	verifyCmd.Flags().String("db-name", "", "With --db-type postgresql: database name (as run --local)")
	verifyCmd.Flags().String("db-user", "", "With --db-type postgresql: database user (as run --local)")
	verifyCmd.Flags().String("db-password", "", "With --db-type postgresql: password, best as @env:VAR or @file:path, which journeys.json records; a literal one is never recorded")
	verifyCmd.Flags().String("smoke-role", "", "User role the smoke stage signs in as, as the project's demo user with it (default: a demo user, an administrator first)")
	verifyCmd.Flags().String("base", "", "Compare with the project as it is at this git ref (branch, tag, commit) instead of verify-baseline/: its baselines are recorded in a temporary worktree and cached per commit")
	verifyCmd.Flags().Bool("update-baseline", false, "Record the current lint and mx check findings as the baseline instead of comparing")
	verifyCmd.Flags().Bool("accept-errors", false, "With --update-baseline, record errors the baseline does not already hold (without it, recording them is refused)")
	verifyCmd.Flags().StringSlice("tests", nil, "With the test stage, the test files or folders to run (default: tests/ next to the project)")
	verifyCmd.Flags().String("mxbuild-path", "", "Path to MxBuild/Mendix installation (used to find mx)")
	verifyCmd.Flags().StringP("format", "f", "text", "Output format: text, json")
	rootCmd.AddCommand(verifyCmd)
}

func runVerify(cmd *cobra.Command, scripts []string) int {
	projectPath, _ := cmd.Flags().GetString("project")
	format := resolveFormat(cmd, "text")
	stagesFlag, _ := cmd.Flags().GetStringSlice("stages")
	through, _ := cmd.Flags().GetString("through")
	quick, _ := cmd.Flags().GetBool("quick")
	apply, _ := cmd.Flags().GetBool("apply")
	failFast, _ := cmd.Flags().GetBool("fail-fast")
	failOn, _ := cmd.Flags().GetString("fail-on")
	strict, _ := cmd.Flags().GetBool("strict")
	baselineDir, _ := cmd.Flags().GetString("baseline-dir")
	update, _ := cmd.Flags().GetBool("update-baseline")
	acceptErrors, _ := cmd.Flags().GetBool("accept-errors")
	mxbuildPath, _ := cmd.Flags().GetString("mxbuild-path")
	testsFlag, _ := cmd.Flags().GetStringSlice("tests")
	base, _ := cmd.Flags().GetString("base")
	smokePages, _ := cmd.Flags().GetStringArray("smoke-page")
	smokeRole, _ := cmd.Flags().GetString("smoke-role")
	journeysCmd, _ := cmd.Flags().GetString("journeys-cmd")
	journeysConstants, _ := cmd.Flags().GetStringArray("journeys-constant")
	dbType, _ := cmd.Flags().GetString("db-type")
	dbHost, _ := cmd.Flags().GetString("db-host")
	dbName, _ := cmd.Flags().GetString("db-name")
	dbUser, _ := cmd.Flags().GetString("db-user")
	dbPassword, _ := cmd.Flags().GetString("db-password")

	usage := func(format string, a ...any) int {
		fmt.Fprintf(os.Stderr, "Error: "+format+"\n", a...)
		return verify.ExitUsage
	}
	if projectPath == "" {
		return usage("--project (-p) is required")
	}
	if format != "text" && format != "json" {
		return usage("--format %q is not supported by verify (text, json)", format)
	}
	if failOn != "error" && failOn != "warning" {
		return usage("--fail-on takes error or warning, not %q", failOn)
	}
	watched := verifyWatchedApp(projectPath)
	stages, quickNote, err := verifyQuickPlan(quick, watched, stagesFlag, cmd.Flags().Changed("stages"), through, apply, len(scripts) > 0, projectPath)
	if err != nil {
		return usage("%v", err)
	}
	if quick && base != "" {
		return usage("--quick compares with no baseline, so --base has nothing to give it; drop one")
	}
	if apply && update {
		return usage("--apply and --update-baseline cannot be combined: apply the change, review it, then record the baseline")
	}
	if base != "" && update {
		return usage("--base and --update-baseline cannot be combined: --base records the baselines itself, from the ref")
	}
	if base != "" && verifyHas(stages, verify.StageSmoke) {
		return usage("--base cannot record a smoke baseline: it would boot a second app from the ref. Record smoke.json in verify-baseline/ with --stages smoke --update-baseline")
	}
	if base != "" && verifyHas(stages, verify.StageJourneys) {
		return usage("--base cannot record a journeys baseline: it would boot a second app from the ref. Record journeys.json in verify-baseline/ with --stages build,journeys --update-baseline")
	}
	if base != "" && baselineDir != "" {
		return usage("--base and --baseline-dir both say where the baselines come from; give one")
	}
	if baselineDir == "" {
		baselineDir = defaultVerifyBaselineDir(projectPath)
	}

	skip := map[string]string{}
	if len(scripts) == 0 {
		skip[verify.StageCheck] = "no scripts given"
	}
	if !apply {
		skip[verify.StageExec] = "scripts are only applied with --apply"
	}
	var testPaths []string
	testflows := 0
	if verifyHas(stages, verify.StageTest) {
		var noTests string
		testPaths, testflows, noTests = verifyTestPlan(testsFlag, projectPath, verifyDiscoverTestflows)
		if noTests != "" {
			skip[verify.StageTest] = noTests
		}
	}
	db := verify.Database{Type: dbType, Host: dbHost, Name: dbName, User: dbUser, Password: dbPassword}
	if db.Type != "" && db.Type != "postgresql" && db.Type != "hsqldb" {
		return usage("--db-type takes postgresql or hsqldb, not %q", db.Type)
	}
	if verifyHas(stages, verify.StageJourneys) || verifyHas(stages, verify.StageBuild) {
		// The journeys' recorded constants and database are what the build
		// stage boots with, so they load for either stage.
		jc, err := verifyJourneysConfig(journeysConfig{Cmd: journeysCmd, Constants: journeysConstants, DB: db}, update, filepath.Join(baselineDir, "journeys.json"))
		if err != nil {
			return usage("%v", err)
		}
		journeysCmd, journeysConstants, db = jc.Cmd, jc.Constants, jc.DB
	}
	if verifyHas(stages, verify.StageJourneys) {
		if journeysCmd == "" {
			skip[verify.StageJourneys] = "no journeys command: record one with --journeys-cmd \"<command>\" --update-baseline"
		}
	}
	self, err := os.Executable()
	if err != nil {
		return usage("cannot locate this executable: %v", err)
	}
	if acceptErrors && !update {
		return usage("--accept-errors only applies with --update-baseline")
	}
	var stagesToBaseline []string
	for _, s := range stages {
		if skip[s] == "" {
			stagesToBaseline = append(stagesToBaseline, s)
		}
	}
	if base != "" {
		var extra []string
		if mxbuildPath != "" {
			extra = []string{"--mxbuild-path", mxbuildPath}
		}
		var tests []string
		if len(testsFlag) > 0 {
			tests = testPaths
		}
		fmt.Fprintf(os.Stderr, "verify: baselines from %s\n", base)
		dir, err := verifyRecordBase(verifyBaseOptions{project: projectPath, ref: base, stages: stagesToBaseline, tests: tests, extra: extra,
			record: func(args []string) ([]byte, []byte, error) {
				c := exec.Command(self, args...)
				var o, e bytes.Buffer
				c.Stdout, c.Stderr = &o, &e
				err := runForwardingSignals(c)
				os.Stderr.Write(e.Bytes())
				return o.Bytes(), e.Bytes(), err
			}})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return verify.ExitCouldNotRun
		}
		baselineDir = dir
	}
	noBaseline := verifyMissingBaselines(stagesToBaseline, baselineDir, update)
	vr := &verifyRunner{self: self, project: projectPath, baselineDir: baselineDir, update: update, acceptErrors: acceptErrors, mxbuildPath: mxbuildPath, scripts: scripts, tests: testPaths,
		smokePages: smokePages, smokeRole: smokeRole, testflows: testflows, journeysCmd: journeysCmd, journeysConstants: journeysConstants, db: db}
	res := verify.Run(verify.Options{
		Project: projectPath, Stages: stages, FailFast: failFast, FailOn: failOn, Strict: strict, Skip: skip,
		Apply: apply, ScriptsGiven: len(scripts) > 0, NoBaseline: noBaseline,
	}, map[string]verify.Stage{
		verify.StageCheck:    vr.check,
		verify.StageExec:     vr.exec,
		verify.StageLint:     vr.lint,
		verify.StageMxCheck:  vr.mxcheck,
		verify.StageTest:     vr.test,
		verify.StageBuild:    vr.build,
		verify.StageSmoke:    vr.smoke,
		verify.StageJourneys: vr.journeys,
		verify.StageReport:   vr.report,
	})
	vr.stopApp()
	if quickNote != "" {
		res.Notes = append(res.Notes, quickNote)
	}
	if base != "" {
		res.Base = base
		res.Notes = append(res.Notes, "compared with "+base+" (--base), not with "+defaultVerifyBaselineDir(projectPath))
	}
	if format == "json" {
		if err := verify.WriteJSON(os.Stdout, res); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return verify.ExitUsage
		}
	} else {
		verify.WriteText(os.Stdout, res, failOn)
	}
	return res.Exit
}

// defaultVerifyBaselineDir is where the baselines live unless --baseline-dir says
// otherwise. It is deliberately NOT under .mxcli/: `mxcli init` git-ignores that
// directory (it holds machine-local state such as constants), and a baseline that
// is not committed is gone with the next fresh clone or reaped session, after
// which every run refuses until it is recorded again.
func defaultVerifyBaselineDir(projectPath string) string {
	return filepath.Join(filepath.Dir(projectPath), "verify-baseline")
}

// verifyTestPaths resolves the test stage's files or folders: --tests when given,
// else tests/ next to the project. Each is made absolute, so the files the test
// report names can be made relative to the project and nothing else. note says
// why there is nothing to run, or is "".
func verifyTestPaths(given []string, projectPath string) (paths []string, note string) {
	if len(given) == 0 {
		given = []string{filepath.Join(filepath.Dir(projectPath), "tests")}
	}
	var missing []string
	for _, p := range resolveTestPaths(given, projectPath) {
		abs, err := filepath.Abs(p)
		if err != nil || !verifyPathExists(abs) {
			missing = append(missing, p)
			continue
		}
		paths = append(paths, abs)
	}
	if len(missing) > 0 {
		return nil, "no tests: " + strings.Join(missing, ", ") + " not found"
	}
	return paths, ""
}

// verifyPathExists says whether a file or folder exists.
func verifyPathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// verifyHas says whether stages holds name.
func verifyHas(stages []string, name string) bool {
	for _, s := range stages {
		if s == name {
			return true
		}
	}
	return false
}

// verifyWithout is stages without the one named.
func verifyWithout(stages []string, drop string) []string {
	var out []string
	for _, s := range stages {
		if s != drop {
			out = append(out, s)
		}
	}
	return out
}

// verifyMissingBaselines maps each selected stage that compares against a
// baseline (lint, mxcheck, test) to its file when that file does not exist. Recording
// needs none.
func verifyMissingBaselines(stages []string, baselineDir string, update bool) map[string]string {
	if update {
		return nil
	}
	out := map[string]string{}
	for _, s := range stages {
		var name string
		switch s {
		case verify.StageLint:
			name = "lint.json"
		case verify.StageMxCheck:
			name = "mxcheck.json"
		case verify.StageTest:
			name = "test.json"
		case verify.StageSmoke:
			name = "smoke.json"
		case verify.StageJourneys:
			name = "journeys.json"
		default:
			continue
		}
		if p := filepath.Join(baselineDir, name); !verifyFileExists(p) {
			out[s] = p
		}
	}
	return out
}

// verifyStageSelection turns --stages, --through and --apply into the stage list.
// --through says how far the pipeline runs and --stages names an explicit set; they
// are two ways to answer the same question, so giving both is an error. Defaults
// stay cheap: lint and mxcheck, and with --apply check and exec in front.
func verifyStageSelection(stages []string, stagesSet bool, through string, apply, scripts bool) ([]string, error) {
	if stagesSet && through != "" {
		return nil, fmt.Errorf("--stages and --through both say which stages run; give one")
	}
	if apply && !scripts {
		return nil, fmt.Errorf("--apply needs the script files to apply, e.g. `mxcli verify -p app.mpr --apply change.mdl`")
	}
	var sel []string
	var err error
	switch {
	case through != "":
		last := strings.ToLower(strings.TrimSpace(through))
		sel, err = verify.Through(last)
		if err == nil && !apply && last != verify.StageExec {
			// Read-only: every stage up to the one named, except the one that
			// writes. --through exec without --apply stays an error below.
			sel = verifyWithout(sel, verify.StageExec)
		}
	case stagesSet:
		sel, err = verify.ParseStages(stages)
	case apply:
		sel, err = verify.Through(verify.StageMxCheck)
	default:
		sel = []string{verify.StageCheck, verify.StageLint, verify.StageMxCheck}
	}
	if err != nil {
		return nil, err
	}
	for _, s := range sel {
		if s == verify.StageExec && !apply {
			return nil, fmt.Errorf("the exec stage writes the project and only runs with --apply")
		}
	}
	return sel, nil
}

type verifyRunner struct {
	self, project, baselineDir, mxbuildPath string
	update, acceptErrors                    bool
	scripts                                 []string
	tests                                   []string // absolute test files or folders (test stage)
	testflows                               int      // native testflows the test stage runs (11.18+), 0 for none
	smokePages                              []string // pages the smoke stage loads; none is the app's root
	smokeRole                               string   // user role the smoke stage signs in as ("" = the default demo user)

	// Seams for the build and smoke stages, defaulted by sub, state and checkPages.
	subFn     func(args ...string) (stdout, stderr []byte, err error)
	runState  func(project string) (*docker.RunState, error)
	alive     func(pid int) bool
	pageCheck func(docker.PageCheckOptions) (docker.PageCheckResult, error)
	booted    bool // the build stage started the app, so the run stops it

	journeysCmd       string          // the project's end-to-end command (journeys stage)
	journeysConstants []string        // Module.Name=value the boot sets for the journeys
	db                verify.Database // the database the build stage boots on; zero is the built-in one
	shell             func(command string, env []string) ([]byte, error)
}

// sub runs this executable with args and returns its stdout. Its stderr is
// returned too and echoed to ours, which is where progress belongs while stdout
// carries the result.
func (v *verifyRunner) sub(args ...string) (stdout, stderr []byte, err error) {
	if v.subFn != nil {
		return v.subFn(args...)
	}
	c := exec.Command(v.self, args...)
	var o, e bytes.Buffer
	c.Stdout, c.Stderr = &o, &e
	err = runForwardingSignals(c)
	os.Stderr.Write(e.Bytes())
	return o.Bytes(), e.Bytes(), err
}

func (v *verifyRunner) check() (verify.Outcome, error) {
	if len(v.scripts) > 1 {
		return v.checkSet()
	}
	args := append([]string{"check"}, v.scripts...)
	args = append(args, "-p", v.project, "--format", "json")
	stdout, stderr, err := v.sub(args...)
	findings, perr := parseViolations(verify.StageCheck, stdout)
	if perr != nil {
		return verify.Outcome{}, fmt.Errorf("mxcli check produced no readable report: %v%s", perr, verifyTail(stderr, err))
	}
	return verify.Outcome{New: findings}, nil
}

// exec applies the scripts, one `mxcli exec` per file in the order given (exec
// takes a single file). It stops at the first file that fails: exec is not
// transactional across files, so what the earlier ones wrote stays, and the
// finding says how far it got. Each exec runs the same checks as `mxcli check`
// before it writes, and writes nothing when they fail.
func (v *verifyRunner) exec() (verify.Outcome, error) {
	for i, script := range v.scripts {
		stdout, stderr, err := v.sub("exec", script, "-p", v.project)
		if err == nil {
			os.Stderr.Write(stdout) // what it created or changed: progress, not part of the result
			continue
		}
		if _, isExit := err.(*exec.ExitError); !isExit {
			return verify.Outcome{}, fmt.Errorf("could not run mxcli exec: %v", err)
		}
		msg := fmt.Sprintf("%s was not applied", script)
		if i > 0 {
			msg += fmt.Sprintf(" (%d of %d scripts were applied before it and stay applied)", i, len(v.scripts))
		}
		if d := strings.TrimSpace(string(stdout) + "\n" + string(stderr)); d != "" {
			msg += ":\n" + verifyTailText(d, 1200)
		}
		return verify.Outcome{New: []verify.Finding{{
			Stage: verify.StageExec, Code: "EXEC", Severity: "error", Document: script,
			Message: msg, Key: "exec\x00" + script, MxStage: -1,
		}}}, nil
	}
	return verify.Outcome{Applied: true, Note: fmt.Sprintf("applied %d script(s)", len(v.scripts))}, nil
}

// checkSet checks several scripts as the ordered set `mxcli check` makes of them
// (each file sees what the earlier ones create, and nothing is written), which
// is what exec will do. `check` writes JSON only for a single script, so a set
// that does not pass is one finding carrying check's own output rather than one
// finding per violation.
func (v *verifyRunner) checkSet() (verify.Outcome, error) {
	args := append([]string{"check"}, v.scripts...)
	args = append(args, "-p", v.project)
	stdout, stderr, err := v.sub(args...)
	if err == nil {
		return verify.Outcome{Note: fmt.Sprintf("%d scripts checked as one set", len(v.scripts))}, nil
	}
	if _, isExit := err.(*exec.ExitError); !isExit {
		return verify.Outcome{}, fmt.Errorf("could not run mxcli check: %v", err)
	}
	text := verifyCleanCheckText(string(stdout) + "\n" + string(stderr))
	return verify.Outcome{New: []verify.Finding{{
		Stage: verify.StageCheck, Code: "CHECK", Severity: "error", Document: strings.Join(v.scripts, ", "),
		Message: "the script set did not pass check:\n" + verifyTailText(text, 1500), Key: "check-set\x00" + strings.Join(v.scripts, "\x00"), MxStage: -1,
	}}, Note: "several scripts: reported as text (check writes JSON for one script only)"}, nil
}

func (v *verifyRunner) lint() (verify.Outcome, error) {
	lintBaseline := filepath.Join(v.baselineDir, "lint.json")
	args := []string{"lint", "-p", v.project, "--format", "json"}
	var note string
	switch {
	case v.update:
		if err := os.MkdirAll(v.baselineDir, 0o755); err != nil {
			return verify.Outcome{}, err
		}
		args = append(args, "--baseline", lintBaseline, "--update-baseline")
		if v.acceptErrors {
			args = append(args, "--accept-errors")
		}
	case verifyFileExists(lintBaseline):
		args = append(args, "--baseline", lintBaseline)
	default:
		note = "no lint baseline (" + lintBaseline + "): every finding is reported as new; record one with --update-baseline"
	}
	stdout, stderr, err := v.sub(args...)
	if v.update {
		// lint refuses (exit 2) to record a baseline while a rule cannot run: it
		// would hold none of that rule's findings. Say so, instead of reporting a
		// baseline that was not written as recorded.
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 2 {
			return verify.Outcome{}, fmt.Errorf("the lint baseline was not recorded: %s", verifyRefusal(stderr))
		}
	}
	findings, bl, perr := parseReport(verify.StageLint, stdout)
	if perr != nil {
		return verify.Outcome{}, fmt.Errorf("mxcli lint produced no readable report: %v%s", perr, verifyTail(stderr, err))
	}
	if v.update {
		return verify.Outcome{Recorded: true, PreExisting: len(findings), Note: "baseline recorded at " + lintBaseline}, nil
	}
	pre, _ := parseLintBaselineSummary(string(stderr))
	return lintOutcome(findings, bl, pre, note), nil
}

// lintOutcome is the lint stage's result from lint's report. pre is the
// pre-existing count read from lint's summary line, used when the JSON carries
// no baseline object. Fixed findings are the stage's resolved count, as the
// mx check stage reports its own (ako/mxcli#2506).
func lintOutcome(findings []verify.Finding, bl *lintBaselineJSON, pre int, note string) verify.Outcome {
	var preBy map[string]int
	var resolved int
	if bl != nil {
		pre = bl.Unchanged
		preBy = bl.UnchangedBySeverity
		resolved = bl.Fixed
	}
	return verify.Outcome{New: findings, PreExisting: pre, PreExistingBy: preBy, Resolved: resolved, Note: note, Incomplete: bl.incomplete()}
}

func (v *verifyRunner) mxcheck() (verify.Outcome, error) {
	report, runErr := docker.CheckFindings(docker.CheckOptions{ProjectPath: v.project, MxBuildPath: v.mxbuildPath}, docker.CheckKinds{})
	if report.MxPath == "" || report.Verify() != nil {
		if runErr == nil {
			runErr = report.Verify()
		}
		return verify.Outcome{}, fmt.Errorf("mx check could not be run or read: %v (`mxcli setup mxbuild -p %s` installs the project's version)", runErr, v.project)
	}
	current := mxFindings(report)
	version := verifyMxVersionOf(report.MxPath)
	return v.againstBaseline("mx check", filepath.Join(v.baselineDir, "mxcheck.json"), "mx check", version, current, true)
}

// againstBaseline records current as the stage's baseline (--update-baseline) or
// compares it with the one at path. label names the stage in messages, checker
// and version the tool that produced the findings: a baseline is only compared
// with a run of the same one. staging is mx check's: earlier errors hide later ones.
func (v *verifyRunner) againstBaseline(label, path, checker, version string, current []verify.Finding, staging bool) (verify.Outcome, error) {
	return v.againstBaselineIn(label, path, checker, version, current, staging, nil)
}

// againstBaselineIn is againstBaseline for a run that covered only part of what
// the baseline holds: inRun says which baseline findings the run could have
// reported (nil: all). The others are neither compared, so a test that did not run
// is never resolved, nor dropped when the baseline is re-recorded.
func (v *verifyRunner) againstBaselineIn(label, path, checker, version string, current []verify.Finding, staging bool, inRun func(verify.Finding) bool) (verify.Outcome, error) {
	split := func(fs []verify.Finding) (in, out []verify.Finding) {
		for _, f := range fs {
			if inRun == nil || inRun(f) {
				in = append(in, f)
			} else {
				out = append(out, f)
			}
		}
		return in, out
	}
	if v.update {
		// Recording must not turn a failing gate into a passing one without a say:
		// errors the existing baseline does not hold are accepted only on request.
		var held, keep []verify.Finding
		if old, err := verify.LoadMxBaseline(path); err == nil && old != nil && old.CheckCompatible(checker, version) == nil {
			held, keep = split(old.Findings)
			if held == nil {
				held = []verify.Finding{}
			}
		}
		toAccept := verify.ErrorsToAccept(held, current, staging)
		if len(toAccept) > 0 && !v.acceptErrors {
			return verify.Outcome{}, fmt.Errorf("the %s baseline was not recorded: it would accept %d error(s) it does not hold: %s. Fix them, or record them on purpose with --accept-errors",
				label, len(toAccept), verifyListFindings(toAccept, 5))
		}
		if err := verify.WriteMxBaseline(path, checker, version, append(append([]verify.Finding{}, current...), keep...)); err != nil {
			return verify.Outcome{}, err
		}
		note := "baseline recorded at " + path
		if len(toAccept) > 0 {
			note += fmt.Sprintf("; accepted %d error(s) (--accept-errors): they will not fail the gate again", len(toAccept))
		}
		return verify.Outcome{Recorded: true, PreExisting: len(current), Note: note}, nil
	}
	base, err := verify.LoadMxBaseline(path)
	if err != nil {
		return verify.Outcome{}, err
	}
	if base == nil {
		return verify.Outcome{New: current, Note: "no " + label + " baseline (" + path + "): every finding is reported as new; record one with --update-baseline"}, nil
	}
	if err := base.CheckCompatible(checker, version); err != nil {
		return verify.Outcome{}, err
	}
	in, notRun := split(base.Findings)
	out := verify.Classify(in, current, staging)
	if len(notRun) > 0 {
		out.Note = fmt.Sprintf("%d baseline finding(s) outside this run are not checked", len(notRun))
	}
	return out, nil
}

// test runs the microflow tests on mxcli's local runtime and compares the tests
// that fail with the baseline's: a test that newly fails or throws fails the gate,
// one that already failed does not. It boots the app (about 30s cold), which is
// why the stage is never a default.
func (v *verifyRunner) test() (verify.Outcome, error) {
	run := verify.JUnitRun{Files: map[string]bool{}}
	add := func(args ...string) error {
		r, err := v.junitRun(args...)
		if err != nil {
			return err
		}
		run.Findings = append(run.Findings, r.Findings...)
		run.Ran += r.Ran
		for f := range r.Files {
			run.Files[f] = true
		}
		return nil
	}
	var parts []string
	if len(v.tests) > 0 {
		if err := add(append([]string{"test"}, v.tests...)...); err != nil {
			return verify.Outcome{}, err
		}
		parts = append(parts, fmt.Sprintf("%d test(s)", run.Ran))
	}
	if v.testflows > 0 {
		before := run.Ran
		if err := add("test", "--testflows"); err != nil {
			return verify.Outcome{}, err
		}
		parts = append(parts, fmt.Sprintf("%d testflow(s)", run.Ran-before))
	}
	inRun := func(f verify.Finding) bool { return run.Files[f.Document] }
	out, err := v.againstBaselineIn("test", filepath.Join(v.baselineDir, "test.json"), "mxcli test", "", run.Findings, false, inRun)
	if err != nil {
		return out, err
	}
	out.Note = joinVerifyNote(strings.Join(parts, " and ")+" ran", out.Note)
	return out, nil
}

// junitRun runs `mxcli <args> -p <project> --local --junit <tmp>` and reads the
// report: the .test.mdl suites, or with --testflows the project's native
// testflows, which the report names by qualified name and no file.
func (v *verifyRunner) junitRun(args ...string) (verify.JUnitRun, error) {
	junit, err := os.CreateTemp("", "mxcli-verify-junit-*.xml")
	if err != nil {
		return verify.JUnitRun{}, err
	}
	junitPath := junit.Name()
	junit.Close()
	defer os.Remove(junitPath)
	args = append(args, "-p", v.project, "--local", "--junit", junitPath)
	// The run's progress and results table go to our stderr: stdout carries
	// verify's own report.
	_, stderr, runErr := v.sub(args...)
	data, _ := os.ReadFile(junitPath)
	if len(bytes.TrimSpace(data)) == 0 {
		// No report: the suite did not run (a build failure that is not a test's,
		// no runtime, a test file that does not parse).
		return verify.JUnitRun{}, fmt.Errorf("mxcli %s produced no results%s", strings.Join(args[:min(len(args), 2)], " "), verifyTail(stderr, runErr))
	}
	projectDir, err := filepath.Abs(filepath.Dir(v.project))
	if err != nil {
		return verify.JUnitRun{}, err
	}
	run, err := verify.JUnitFindings(data, projectDir)
	if err != nil {
		return verify.JUnitRun{}, fmt.Errorf("mxcli test results could not be read: %v%s", err, verifyTail(stderr, runErr))
	}
	return run, nil
}

// verifyDiscoverTestflows lists a project's native testflows; a seam for tests.
var verifyDiscoverTestflows = testrunner.DiscoverTestflows

// verifyTestPlan decides what the test stage runs: the .test.mdl files or
// folders (--tests, else tests/ next to the project) and, when --tests does not
// name an explicit set, the project's native testflows (Mendix 11.18+; an
// excluded one does not count, and an older project has none). skip says why
// there is nothing to run, or is "".
func verifyTestPlan(given []string, projectPath string, discover func(string) ([]testrunner.Testflow, error)) (paths []string, testflows int, skip string) {
	paths, note := verifyTestPaths(given, projectPath)
	if len(given) == 0 {
		if all, err := discover(projectPath); err == nil {
			for _, t := range all {
				if !t.Excluded {
					testflows++
				}
			}
		}
	}
	if note != "" && testflows > 0 {
		note = "" // the testflows are the tests
	}
	if note != "" && len(given) == 0 {
		note += " and the project has no testflows"
	}
	return paths, testflows, note
}

// report prints the quality report's scores as one line. It runs without mx
// check (--no-mx-check): the mxcheck stage is the gate's mx check, and the score
// does not depend on it. The stage never changes the exit code.
func (v *verifyRunner) report() (verify.Outcome, error) {
	stdout, stderr, err := v.sub("report", "-p", v.project, "--format", "json", "--no-mx-check")
	scores, perr := parseReportScores(stdout)
	if perr != nil {
		return verify.Outcome{}, fmt.Errorf("mxcli report produced no readable report: %v%s", perr, verifyTail(stderr, err))
	}
	path := filepath.Join(v.baselineDir, "report.json")
	if v.update {
		if err := writeReportBaseline(path, scores); err != nil {
			return verify.Outcome{}, err
		}
		return verify.Outcome{Note: scores.line(nil) + "; score baseline recorded at " + path, Recorded: true}, nil
	}
	base, err := loadReportBaseline(path)
	if err != nil {
		return verify.Outcome{}, err
	}
	line := scores.line(base)
	if base == nil {
		line += "; no score baseline (" + path + "), so a score that fell cannot be told: record one with --stages report --update-baseline"
	}
	return verify.Outcome{Note: line}, nil
}

// verifyReportSummary is the report line without a baseline.
func verifyReportSummary(data []byte) (string, error) {
	s, err := parseReportScores(data)
	if err != nil {
		return "", err
	}
	return s.line(nil), nil
}

// joinVerifyNote joins two notes with "; ", either of which may be empty.
func joinVerifyNote(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "; " + b
}

// mxFindings turns the errors of an mx check report into gate findings. Warnings
// and deprecations are not part of the gate: mx check exits non-zero for errors.
func mxFindings(r docker.CheckReport) []verify.Finding {
	var out []verify.Finding
	for _, f := range r.Findings {
		if f.Severity != "error" {
			continue
		}
		g := verify.Finding{Stage: verify.StageMxCheck, Code: f.Code, Severity: "error", Message: f.Message, Key: f.Key(), MxStage: f.Stage}
		if len(f.Locations) > 0 {
			g.Document, g.Element, g.Unit = f.Locations[0].DocumentName, f.Locations[0].ElementName, f.Locations[0].UnitID
			if f.Locations[0].ModuleName != "" {
				g.Document = f.Locations[0].ModuleName + "." + g.Document
			}
		}
		out = append(out, g)
	}
	return out
}

var verifyMxVersionRe = regexp.MustCompile(`(\d+\.\d+\.\d+(?:\.\d+)?)`)

// verifyMxVersionOf reads the version out of the path of a cached mx
// (~/.mxcli/mxbuild/11.16.1/modeler/mx); "" when the path has none.
func verifyMxVersionOf(mxPath string) string {
	for _, part := range strings.Split(filepath.ToSlash(mxPath), "/") {
		if m := verifyMxVersionRe.FindString(part); m != "" && m == part {
			return m
		}
	}
	return ""
}

// violationsJSON is the shape `check --format json` and `lint --format json` print.
type violationsJSON struct {
	Violations []struct {
		RuleID       string `json:"ruleId"`
		Severity     string `json:"severity"`
		Message      string `json:"message"`
		Document     string `json:"document"`
		DocumentType string `json:"documentType"`
		Suggestion   string `json:"suggestion"`
		RuleFailure  bool   `json:"ruleFailure"`
	} `json:"violations"`
	// Baseline is how `lint --baseline` says the run compares with its baseline.
	Baseline *lintBaselineJSON `json:"baseline"`
}

// lintBaselineJSON is the "baseline" object of `lint --format json --baseline`.
type lintBaselineJSON struct {
	New        int `json:"new"`
	Unchanged  int `json:"unchanged"`
	Fixed      int `json:"fixed"`
	NotChecked int `json:"notChecked"`
	// UnchangedBySeverity is Unchanged by severity name, when lint reports it.
	UnchangedBySeverity map[string]int `json:"unchangedBySeverity"`
	RulesNotRun         []string       `json:"rulesNotRun"`
	RuleFailures        []string       `json:"ruleFailures"`
	NewRules            []string       `json:"newRules"`
	ConfigChanged       bool           `json:"configChanged"`
	// failureMessages is each failed rule's own message, read from the violations
	// (not part of lint's output object).
	failureMessages map[string]string
}

// incomplete says why the comparison cannot be trusted, or "" when it can. A
// rule the baseline expects that did not run, a rule that failed, or a changed
// configuration each mean the findings are not the whole answer: lint reports
// nothing for a rule that was not there, which would otherwise read as fixed.
func (b *lintBaselineJSON) incomplete() string {
	if b == nil {
		return ""
	}
	failed := map[string]bool{}
	for _, id := range b.RuleFailures {
		failed[id] = true
	}
	var notRun []string
	for _, id := range b.RulesNotRun {
		if !failed[id] {
			notRun = append(notRun, id)
		}
	}
	var parts []string
	var advice []string
	if len(notRun) > 0 {
		parts = append(parts, fmt.Sprintf("%s did not run (not installed, disabled or filtered out)", verifyShortList(notRun, 6)))
		advice = append(advice, "run lint where the project's rules and config are installed")
	}
	if len(b.RuleFailures) > 0 {
		var fs []string
		for _, id := range b.RuleFailures {
			if m := b.failureMessages[id]; m != "" {
				fs = append(fs, m)
			} else {
				fs = append(fs, id+" could not run")
			}
		}
		parts = append(parts, strings.Join(fs, "; "))
		advice = append(advice, "a rule that ran into an error usually runs on a second attempt, so run verify again, and report the rule if it keeps failing")
	}
	if b.NotChecked > 0 {
		parts = append(parts, fmt.Sprintf("%d baseline finding(s) of those rules are not checked, not fixed", b.NotChecked))
	}
	if b.ConfigChanged {
		parts = append(parts, "the lint configuration differs from the one the baseline was recorded under")
		advice = append(advice, "re-record with --update-baseline if the change is intended")
	}
	if len(parts) == 0 {
		return ""
	}
	if len(advice) == 0 {
		return strings.Join(parts, "; ")
	}
	return strings.Join(parts, "; ") + ". " + strings.ToUpper(advice[0][:1]) + advice[0][1:] + verifyMoreAdvice(advice[1:])
}

// verifyMoreAdvice appends further advice sentences, if any.
func verifyMoreAdvice(more []string) string {
	var out string
	for _, a := range more {
		out += "; or " + a
	}
	return out
}

// verifyLast keeps the last n bytes of s, where a command says what went wrong.
func verifyLast(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "..." + s[len(s)-n:]
}

// verifyRefusal is the reason lint gave for refusing, from its stderr: the line
// that says the baseline was not recorded and the rule messages under it.
func verifyRefusal(stderr []byte) string {
	var keep []string
	for _, l := range strings.Split(string(stderr), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "Error: the baseline was not recorded") {
			t = strings.TrimPrefix(t, "Error: the baseline was not recorded: ")
			keep = append(keep, t)
		} else if len(keep) > 0 && t != "" {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		return verifyLast(strings.TrimSpace(string(stderr)), 400)
	}
	return strings.Join(keep, " ")
}

// verifyListFindings names the first n findings, one clause each.
func verifyListFindings(fs []verify.Finding, n int) string {
	var parts []string
	for i, f := range fs {
		if i == n {
			parts = append(parts, fmt.Sprintf("and %d more", len(fs)-n))
			break
		}
		loc := f.Document
		if f.Element != "" {
			loc += " / " + f.Element
		}
		parts = append(parts, fmt.Sprintf("%s %s", f.Code, strings.TrimSpace(loc)))
	}
	return strings.Join(parts, "; ")
}

func verifyShortList(ids []string, n int) string {
	if len(ids) <= n {
		return strings.Join(ids, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(ids[:n], ", "), len(ids)-n)
}

func parseViolations(stage string, data []byte) ([]verify.Finding, error) {
	fs, _, err := parseReport(stage, data)
	return fs, err
}

// parseReport reads a `check`/`lint` JSON report: the findings about the
// project, and the baseline comparison when there was one. A finding about a
// rule that could not run is not a finding about the project and is left out
// (the baseline object names the rule instead).
func parseReport(stage string, data []byte) ([]verify.Finding, *lintBaselineJSON, error) {
	var j violationsJSON
	if err := json.Unmarshal(bytes.TrimSpace(data), &j); err != nil {
		return nil, nil, err
	}
	out := []verify.Finding{}
	for _, v := range j.Violations {
		if v.RuleFailure {
			if j.Baseline != nil {
				if j.Baseline.failureMessages == nil {
					j.Baseline.failureMessages = map[string]string{}
				}
				j.Baseline.failureMessages[v.RuleID] = v.Message
			}
			continue
		}
		out = append(out, verify.Finding{
			Stage: stage, Code: v.RuleID, Severity: v.Severity, Document: v.Document,
			Message: v.Message, Suggestion: v.Suggestion, Key: v.RuleID + "\x00" + v.Document, MxStage: -1,
		})
	}
	return out, j.Baseline, nil
}

var lintBaselineRe = regexp.MustCompile(`Lint baseline .*: (\d+) new, (\d+) already known`)

// parseLintBaselineSummary reads lint's own "Lint baseline F: N new, M already
// known[, K fixed]" line, which is where the count of pre-existing findings is.
func parseLintBaselineSummary(stderr string) (preExisting int, ok bool) {
	m := lintBaselineRe.FindStringSubmatch(stderr)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[2])
	return n, err == nil
}

func verifyFileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

var verifyAnsiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// verifyCleanCheckText reduces the text output of `mxcli check` on a script set to
// what says what is wrong: it drops the colour codes, the progress lines and the
// per-file "passed" lines, and keeps the violations and the one-line verdicts.
func verifyCleanCheckText(s string) string {
	s = verifyAnsiRe.ReplaceAllString(s, "")
	var keep []string
	for _, l := range strings.Split(s, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case t == "", strings.HasPrefix(t, "✓"), strings.HasPrefix(t, "Checking syntax"),
			strings.HasPrefix(t, "Connected to"), strings.HasPrefix(t, "Validating references"),
			strings.HasPrefix(t, "(Note:"), strings.HasPrefix(t, "Building catalog"),
			strings.HasPrefix(t, "Keeping the existing"), strings.HasPrefix(t, "WARNING: This is a vibe-coded"),
			strings.HasPrefix(t, "Check passed"), strings.HasPrefix(t, "-----"):
			continue
		}
		keep = append(keep, t)
	}
	return strings.Join(keep, "\n")
}

// verifyTailText keeps the end of s, where a command says what went wrong.
func verifyTailText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "..." + s[len(s)-n:]
}

func verifyTail(stderr []byte, err error) string {
	s := strings.TrimSpace(string(stderr))
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	if s == "" && err != nil {
		return " (" + err.Error() + ")"
	}
	if s == "" {
		return ""
	}
	return "\n" + s
}
