// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/executor"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#2845: a run killed mid-script left the project half-written: the
// write journal's before-images were in a temporary folder and nothing put
// them back. The journal of `exec -p` is kept in the project now, and the next
// run that takes the write lock rolls a dead run back first.
//
// The crash is real: a child process — this test binary, re-executed — runs the
// script through runScriptAtomically and exits in the middle of it, so no
// Commit, Rollback or deferred clean-up runs.

const crashHelperEnv = "MXCLI_CRASH_HELPER_MPR"

// crashExitCode is what the child exits with at the crash point.
const crashExitCode = 7

// crashScript2845 writes a module and an entity, and the child dies before
// its third statement.
const crashScript2845 = "create module Crash2845;\n" +
	"create persistent entity Crash2845.Thing (Name: String(100));\n" +
	"create persistent entity Crash2845.Other (Name: String(100));\n"

// TestHelperCrashMidScript is not a test: it is the child process of the test
// below. Without the environment variable it does nothing.
func TestHelperCrashMidScript(t *testing.T) {
	mpr := os.Getenv(crashHelperEnv)
	if mpr == "" {
		t.Skip("helper process only")
	}
	exec := executor.New(io.Discard)
	exec.SetBackendFactory(newBackendFactory())
	conn, _ := visitor.Build("connect local '" + visitor.QuoteString(mpr) + "';")
	if err := exec.ExecuteProgram(conn); err != nil {
		t.Fatalf("connect: %v", err)
	}
	prog, errs := visitor.Build(crashScript2845)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	n := 0
	exec.SetStatementGuard(func(s ast.Statement) (ast.Statement, error) {
		n++
		if n == 3 {
			os.Exit(crashExitCode) // the process dies: no Close, no Rollback
		}
		return s, nil
	})
	_ = runScriptAtomically(exec, prog, mpr)
	t.Fatal("the script ran past the crash point")
}

func TestExecKilledMidScriptIsRolledBackByTheNextRun(t *testing.T) {
	for _, fx := range atomicFixtures {
		t.Run(fx.name, func(t *testing.T) {
			dir := copyFixtureTree(t, fx.src)
			mpr := filepath.Join(dir, fx.mpr)
			before := hashTree(t, dir)

			child := osexec.Command(os.Args[0], "-test.run=^TestHelperCrashMidScript$", "-test.count=1")
			child.Env = append(os.Environ(), crashHelperEnv+"="+mpr)
			out, err := child.CombinedOutput()
			var exit *osexec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != crashExitCode {
				t.Fatalf("child: err %v, want exit %d\n%s", err, crashExitCode, out)
			}

			// The control: the crash left the project half-written, so the test
			// is not passing because nothing ever reached disk.
			if diffTrees(before, hashTree(t, dir)) == "" {
				t.Fatal("the child wrote nothing before it died; the test proves nothing")
			}

			var msg bytes.Buffer
			release, code := acquireProjectWriteLock(mpr, "the next run", &msg)
			if code != 0 {
				t.Fatalf("taking the write lock after the crash: exit %d\n%s", code, msg.String())
			}
			release()
			if diff := diffTrees(before, hashTree(t, dir)); diff != "" {
				t.Errorf("after the next run took the lock, the project is not as before the crash:\n%s", diff)
			}
			if !strings.Contains(msg.String(), "Rolled back an interrupted run") {
				t.Errorf("the recovery was not reported: %q", msg.String())
			}
		})
	}
}

// Recovery replaces the project's files, so it waits for Studio Pro to close
// the project like any write. It used to run first and refuse only the write
// after it, by when the files under Studio Pro had already been replaced.
func TestRecoveryWaitsForStudioProToCloseTheProject(t *testing.T) {
	fx := atomicFixtures[0]
	dir := copyFixtureTree(t, fx.src)
	mpr := filepath.Join(dir, fx.mpr)
	before := hashTree(t, dir)

	child := osexec.Command(os.Args[0], "-test.run=^TestHelperCrashMidScript$", "-test.count=1")
	child.Env = append(os.Environ(), crashHelperEnv+"="+mpr)
	out, err := child.CombinedOutput()
	var exit *osexec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != crashExitCode {
		t.Fatalf("child: err %v, want exit %d\n%s", err, crashExitCode, out)
	}

	lock := mpr + ".lock" // Studio Pro opens the project
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	crashed := hashTree(t, dir)
	if diffTrees(before, crashed) == "" {
		t.Fatal("the child wrote nothing before it died; the test proves nothing")
	}

	var msg bytes.Buffer
	if release, code := acquireProjectWriteLock(mpr, "the next run", &msg); code == 0 {
		release()
		t.Fatalf("recovered with Studio Pro open:\n%s", msg.String())
	}
	if !strings.Contains(msg.String(), "close the project in Studio Pro") {
		t.Errorf("the refusal does not say why: %q", msg.String())
	}
	if diff := diffTrees(crashed, hashTree(t, dir)); diff != "" {
		t.Errorf("the project changed while Studio Pro had it open:\n%s", diff)
	}

	// The control: once Studio Pro closes it, the same run recovers.
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	msg.Reset()
	release, code := acquireProjectWriteLock(mpr, "the next run", &msg)
	if code != 0 {
		t.Fatalf("after Studio Pro closed: exit %d\n%s", code, msg.String())
	}
	release()
	if diff := diffTrees(before, hashTree(t, dir)); diff != "" {
		t.Errorf("not recovered after Studio Pro closed:\n%s", diff)
	}
}
