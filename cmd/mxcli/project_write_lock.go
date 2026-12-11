// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/mendixlabs/mxcli/internal/projectlock"
	"github.com/mendixlabs/mxcli/mdl/ast"
)

// exitProjectBusy is the exit code of a run that gave up waiting for another
// mxcli process to finish writing the project: EX_TEMPFAIL, "try again
// later", so a script or an agent can tell it from a failed statement
// (ako/mxcli#2326).
const exitProjectBusy = 75

// readOnlyStatementPrefixes are the statement types that never write the
// model: a program of only these runs without the project's write lock, so
// agents reading one project in parallel do not queue behind each other.
var readOnlyStatementPrefixes = []string{
	"Show", "Describe", "Select", "Search", "Help", "Exit", "Status", "Lint",
	"Connect", "Disconnect", "Set", "Refresh", "SQLConnect", "SQLDisconnect",
	"SQLConnections", "SQLQuery", "SQLShow", "SQLDescribe",
}

// programWritesModel reports whether prog has a statement that may write the
// project. Unknown statement types count as writes: an extra wait is a cost,
// a missing lock is the failure this guards against.
func programWritesModel(prog *ast.Program) bool {
	if prog == nil {
		return false
	}
	for _, s := range prog.Statements {
		if s == nil {
			continue
		}
		name := reflect.TypeOf(s).String()
		name = name[strings.LastIndexByte(name, '.')+1:]
		readOnly := false
		for _, p := range readOnlyStatementPrefixes {
			if strings.HasPrefix(name, p) {
				readOnly = true
				break
			}
		}
		if !readOnly {
			return true
		}
	}
	return false
}

// acquireProjectWriteLock takes the project's write lock for a run that
// writes it, waiting for another mxcli process that holds it. It returns the
// release, or the exit code to stop with (and has said why on errOut).
func acquireProjectWriteLock(projectPath, purpose string, errOut io.Writer) (release func(), exitCode int) {
	release, err := projectlock.Acquire(projectPath, projectlock.Options{Purpose: purpose, Wait: projectWriteLockWait})
	if err == nil {
		// A run that died with its write journal open left the project
		// half-written; put it back before anything reads or writes it
		// (ako/mxcli#2845). One that cannot be put back stops the run.
		//
		// Recovery replaces the project's files, so it is held to the rule
		// every write is: not while Studio Pro has the project open (unless
		// --force). Checked before recovery, not at the first write after it.
		projectDir := filepath.Dir(projectPath)
		if mmpr.JournalsPending(projectDir) {
			if serr := mmpr.CheckStudioProOpen(projectPath); serr != nil {
				release()
				fmt.Fprintf(errOut, "Error: %v\nAn earlier run was interrupted and must be rolled back before anything is written; "+
					"close the project in Studio Pro and run again. Nothing was changed.\n", serr)
				return nil, 1
			}
		}
		runs, rerr := mmpr.RecoverJournals(projectDir)
		for _, r := range runs {
			fmt.Fprintf(errOut, "Rolled back an interrupted run (process %d, started %s): the project is as it was before it.\n",
				r.PID, r.Started.Format("2006-01-02 15:04:05"))
		}
		if rerr != nil {
			release()
			fmt.Fprintf(errOut, "Error: %v\nAn earlier run was interrupted and could not be rolled back, so nothing was written. "+
				"Restore the project from version control; the journal is kept under .mxcli/journal.\n", rerr)
			return nil, 1
		}
		return release, 0
	}
	var busy *projectlock.BusyError
	if errors.As(err, &busy) {
		fmt.Fprintf(errOut, "Error: %v\nNothing was written.\n", err)
		return nil, exitProjectBusy
	}
	fmt.Fprintf(errOut, "Error: take the project's write lock: %v\n", err)
	return nil, 1
}

// projectWriteLockWait bounds the wait for another writer; 0 is
// projectlock.DefaultWait. A variable so a test need not wait a minute.
var projectWriteLockWait time.Duration

// withProjectWriteLock runs write holding the project's write lock, as exec
// does. Every command that writes the model takes it: `fix widgets` did not,
// and two runs at once deleted a third of an app (ako/mxcli#2999). A lock held
// by another writer for the whole wait is exit 75, "try again later".
func withProjectWriteLock(projectPath, purpose string, errOut io.Writer, write func() error) error {
	var msg strings.Builder
	release, code := acquireProjectWriteLock(projectPath, purpose, &msg)
	if code != 0 {
		// The refusal is the command's error, which runCLI prints.
		return &exitCodeError{code: code, err: errors.New(strings.TrimPrefix(strings.TrimSpace(msg.String()), "Error: "))}
	}
	_, _ = io.WriteString(errOut, msg.String()) // a rolled-back earlier run, if any
	defer release()
	return write()
}
