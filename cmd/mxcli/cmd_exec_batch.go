// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/executor"
	"github.com/mendixlabs/mxcli/mdl/plan"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
	"github.com/spf13/cobra"
)

// runExecBatch is `mxcli exec a.mdl b.mdl ...`: several scripts applied in the
// order given by ONE process: one project lock, one connection and one hash
// verification, one journal, instead of paying each of those per script. The
// batch is all or nothing, like one script: if a script is refused by its
// pre-flight or a statement fails, every script already applied in this run is
// rolled back.
//
// Before anything is written the scripts are put through the conflict planner
// (mxcli plan); a predicted conflict refuses the batch (--no-plan skips it).
//
// Each script's pre-flight runs right before that script is applied, so a
// script may use what an earlier one in the batch created (the order is the
// dependency order). With --continue-on-error each script and statement stands
// on its own and nothing is rolled back.
func runExecBatch(cmd *cobra.Command, files []string) {
	projectPath, _ := cmd.Flags().GetString("project")
	continueOnError, _ := cmd.Flags().GetBool("continue-on-error")
	skipCheck, _ := cmd.Flags().GetBool("no-check")
	verbose, _ := cmd.Flags().GetBool("verbose")
	if force, _ := cmd.Flags().GetBool("force"); force {
		mmpr.AllowWritesWhileStudioProOpen = true
		if lock, _ := mmpr.StudioProLockFile(projectPath); lock != "" {
			fmt.Fprintf(os.Stderr, "Warning: Studio Pro appears to have this project open (%s); writing anyway (--force). "+
				"Studio Pro's next save will discard these changes unless the project is closed or reloaded first.\n", lock)
		}
	}
	depPolicy := deprecationPolicy(cmd)

	if projectPath == "" {
		fmt.Fprintln(os.Stderr, "Error: running several scripts needs --project (-p)")
		os.Exit(1)
	}

	progs := make([]*ast.Program, len(files))
	writes := false
	for i, f := range files {
		if f == "-" {
			fmt.Fprintln(os.Stderr, "Error: '-' (standard input) cannot be combined with other scripts")
			os.Exit(1)
		}
		content, err := readMDLSource(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading %s: %v\n", f, err)
			os.Exit(1)
		}
		prog, errs := visitor.Build(string(content))
		if len(errs) > 0 {
			for _, e := range errs {
				fmt.Fprintf(os.Stderr, "Parse error in %s: %v\n", f, e)
			}
			os.Exit(1)
		}
		if line, bad := unparsableInput(string(content), len(prog.Statements)); bad {
			fmt.Fprintln(os.Stderr, unparsableInputError(f, line))
			os.Exit(1)
		}
		progs[i] = prog
		if programWritesModel(prog) {
			writes = true
		}
	}

	// Predict, from the scripts alone, where they collide, before anything is
	// written: a conflict (the same property set twice, a script that uses what
	// an earlier one drops, a dependency applied after its user) is refused here
	// rather than discovered half-way. --no-plan skips it.
	if noPlan, _ := cmd.Flags().GetBool("no-plan"); !noPlan && writes {
		res, err := plan.AnalyzeFiles(files)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not plan the scripts (%v); continuing without the conflict prediction\n", err)
		} else {
			if len(res.Findings) > 0 || len(res.Unmodelled) > 0 {
				res.WriteFindings(os.Stderr)
			}
			if res.Conflicts() > 0 {
				fmt.Fprintf(os.Stderr, "\nRefusing to execute: %d conflict(s) between the scripts above. Nothing was written.\n"+
					"  Resolve them (one script, or another order), or re-run with --no-plan to apply the scripts anyway.\n", res.Conflicts())
				os.Exit(1)
			}
		}
	}
	// One lock for the whole batch, held until the last deferred write landed.
	if writes {
		release, code := acquireProjectWriteLock(projectPath, fmt.Sprintf("exec batch of %d scripts", len(files)), os.Stderr)
		if code != 0 {
			os.Exit(code)
		}
		defer release()
	}
	defer docker.BeginModelWrite(projectPath)()

	exec, logger := newLoggedExecutor("exec")
	defer logger.Close()
	defer exec.Close()
	if noReport, _ := cmd.Flags().GetBool("no-source-file-report"); noReport {
		exec.SetSourceFileReport(false)
	}

	connect := func() error {
		connectProg, _ := visitor.Build(fmt.Sprintf("CONNECT LOCAL '%s';", visitor.QuoteString(projectPath)))
		for _, stmt := range connectProg.Statements {
			if err := exec.Execute(stmt); err != nil {
				return err
			}
		}
		return nil
	}
	if err := connect(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprint(os.Stderr, contentsHashDriftWarning(projectPath))

	// prepare points the executor at script i and runs its pre-flight against
	// the project as the earlier scripts of the batch left it.
	prepare := func(i int) string {
		if abs, err := filepath.Abs(files[i]); err == nil {
			exec.SetScriptDir(filepath.Dir(abs))
		}
		exec.SetForwardFlowCalls(!continueOnError)
		return execPreflight(exec, progs[i], projectPath, files[i], skipCheck, verbose, continueOnError, depPolicy, os.Stderr, true)
	}

	if continueOnError {
		failed := 0
		for i, prog := range progs {
			if refusal := prepare(i); refusal != "" {
				fmt.Fprint(os.Stderr, refusal)
				failed++
				continue
			}
			res, err := exec.ExecuteProgramContinueOnError(prog, os.Stderr)
			if err != nil && !errors.Is(err, executor.ErrExit) {
				fmt.Fprintf(os.Stderr, "Error in %s: %v\n", files[i], err)
				failed++
				continue
			}
			fmt.Fprintf(os.Stderr, "%s: %d statements: %d succeeded, %d failed\n", files[i], res.Total, res.Succeeded, res.Failed)
			if res.Failed > 0 {
				failed++
			}
		}
		if failed > 0 {
			os.Exit(1)
		}
		return
	}

	if err := runBatchAtomically(exec, files, progs, prepare); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// runBatchAtomically applies progs in order under one journal and lands them
// whole or not at all.
func runBatchAtomically(exec *executor.Executor, files []string, progs []*ast.Program, prepare func(i int) string) error {
	journal, jerr := mmpr.BeginJournal()
	if jerr != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v; a failing script will leave the earlier ones written\n", jerr)
	}
	var (
		runErr   error
		failedAt = -1
		refusal  string
	)
	// One read-cache scope for the whole batch: every script of it lists the same
	// documents (all pages, all microflows), and each used to read them again from
	// the unit store. An entry is served only while its unit's hash is the one it
	// was read under, so a script's own writes retire what they rewrote.
	releaseReads := exec.CacheUnitReads()
	for i, prog := range progs {
		if r := prepare(i); r != "" {
			refusal, failedAt = r, i
			break
		}
		_, err := exec.ExecuteProgramReportingStop(prog)
		if errors.Is(err, executor.ErrExit) {
			err = nil
		}
		if err != nil {
			runErr, failedAt = err, i
			break
		}
		fmt.Fprintf(os.Stderr, "-- %s applied (%d/%d)\n", files[i], i+1, len(progs))
	}
	releaseReads()
	closeErr := exec.Close()
	if runErr == nil && refusal == "" {
		runErr = closeErr
	}
	if runErr == nil && refusal == "" {
		if journal != nil {
			journal.Commit()
		}
		return nil
	}
	if refusal != "" {
		fmt.Fprint(os.Stderr, refusal)
		runErr = fmt.Errorf("%s was refused by its pre-flight", files[failedAt])
	} else {
		runErr = fmt.Errorf("%s failed: %w", files[failedAt], runErr)
	}
	if journal == nil {
		return runErr
	}
	if !journal.Touched() {
		journal.Commit()
		return fmt.Errorf("%w\nNothing was written", runErr)
	}
	if rerr := journal.Rollback(); rerr != nil {
		return errors.Join(runErr, fmt.Errorf("could not roll back the scripts applied before it, "+
			"so the project may be partly updated: %w", rerr))
	}
	return fmt.Errorf("%w\nNothing was written: all %d scripts of the batch were rolled back, and the project is as it was before exec",
		runErr, len(progs))
}
