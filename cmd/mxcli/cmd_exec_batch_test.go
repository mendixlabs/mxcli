// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/scriptdiff"
)

// `mxcli exec a.mdl b.mdl ...` (runExecBatch) ends in os.Exit on every error, so
// it cannot be called in-process: the tests below run the real command in a
// child process, the test binary itself re-entered through
// TestExecBatchHelperProcess (the os/exec "TestHelperProcess" pattern), and read
// its exit code and stderr as a user would.

const execBatchHelperEnv = "MXCLI_EXEC_BATCH_HELPER"

// TestExecBatchHelperProcess is not a test: it is the child process the tests
// below start. It runs the arguments after "--" through the root command.
func TestExecBatchHelperProcess(t *testing.T) {
	if os.Getenv(execBatchHelperEnv) != "1" {
		t.Skip("helper process for the exec batch tests")
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	rootCmd.SetArgs(args)
	os.Exit(runCLI())
}

// batchProject copies the committed PedApp fixture into a temporary folder and
// returns its .mpr.
func batchProject(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "pedapp")
	if _, err := os.Stat(filepath.Join(src, "PedApp.mpr")); err != nil {
		t.Skipf("PedApp fixture not found: %v", err)
	}
	dst := filepath.Join(t.TempDir(), "PedApp")
	if err := copyBatchDir(src, dst); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dst, "PedApp.mpr")
}

func copyBatchDir(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(filepath.Join(dst, rel), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

// batchScript writes an MDL script (with its mdl 1; header) and returns its path.
func batchScript(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("mdl 1;\n"+body+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// runBatchCLI runs `mxcli <args>` in a child process and returns its combined
// output and exit code.
func runBatchCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestExecBatchHelperProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), execBatchHelperEnv+"=1", "MXCLI_LOG_DIR="+t.TempDir())
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("cannot run the child process: %v", err)
		}
		code = ee.ExitCode()
	}
	return out.String(), code
}

// execFiles is `mxcli exec -p mpr [flags] files...`.
func execFiles(t *testing.T, mpr string, flags []string, files ...string) (string, int) {
	t.Helper()
	args := append([]string{"exec", "-p", mpr}, flags...)
	return runBatchCLI(t, append(args, files...)...)
}

// changesSince is the set of units the project holds differently from before
// ("kind type name"), a unit being identified by what it is and not by its ID.
func changesSince(t *testing.T, before *scriptdiff.Snapshot, mpr string) []string {
	t.Helper()
	after, err := scriptdiff.TakeSnapshot(mpr)
	if err != nil {
		t.Fatalf("snapshot after: %v", err)
	}
	units, files := before.Compare(after)
	var got []string
	for _, u := range units {
		got = append(got, fmt.Sprintf("%s %s %s", u.Kind, u.Type, u.Name))
	}
	for _, f := range files {
		got = append(got, fmt.Sprintf("file %v", f))
	}
	sort.Strings(got)
	return got
}

func takeBatchSnapshot(t *testing.T, mpr string) *scriptdiff.Snapshot {
	t.Helper()
	s, err := scriptdiff.TakeSnapshot(mpr)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	return s
}

// entityListing is `show entities` of MyFirstModule. An entity is not a unit of
// its own (the domain model is), so unit changes alone cannot say which entities
// a run wrote.
func entityListing(t *testing.T, mpr string) string {
	t.Helper()
	out, code := runBatchCLI(t, "-q", "-p", mpr, "-c", "show entities in MyFirstModule")
	if code != 0 {
		t.Fatalf("show entities: exit %d\n%s", code, out)
	}
	return out
}

func hasEntity(listing, name string) bool { return strings.Contains(listing, "MyFirstModule."+name) }

const (
	batchEntityA = "create or modify persistent entity MyFirstModule.Repro_BatchA (Name: String(50));"
	batchEntityB = "create or modify persistent entity MyFirstModule.Repro_BatchB (Code: Integer);"
)

// One `exec a b` leaves the project with the same units as `exec a` then
// `exec b` on another copy.
func TestExecBatchMatchesSerialExec(t *testing.T) {
	a := batchScript(t, "a.mdl", batchEntityA)
	b := batchScript(t, "b.mdl", batchEntityB)

	serial := batchProject(t)
	base := takeBatchSnapshot(t, serial)
	for _, f := range []string{a, b} {
		if out, code := execFiles(t, serial, nil, f); code != 0 {
			t.Fatalf("serial exec of %s: exit %d\n%s", f, code, out)
		}
	}
	want := changesSince(t, base, serial)

	batch := batchProject(t)
	base2 := takeBatchSnapshot(t, batch)
	out, code := execFiles(t, batch, nil, a, b)
	if code != 0 {
		t.Fatalf("batch exec: exit %d\n%s", code, out)
	}
	got := changesSince(t, base2, batch)

	wantEnt, gotEnt := entityListing(t, serial), entityListing(t, batch)
	if !hasEntity(wantEnt, "Repro_BatchA") || !hasEntity(wantEnt, "Repro_BatchB") || len(want) == 0 {
		t.Fatalf("serial exec did not create both entities, so this proves nothing: %v\n%s", want, wantEnt)
	}
	if gotEnt != wantEnt {
		t.Errorf("entities differ.\nbatch:\n%s\nserial:\n%s", gotEnt, wantEnt)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("batch changes differ from serial.\nbatch:\n  %s\nserial:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// A failing second script undoes the first: nothing of the batch is written.
func TestExecBatchIsAllOrNothing(t *testing.T) {
	good := batchScript(t, "good.mdl", batchEntityA)
	bad := batchScript(t, "bad.mdl", "alter entity MyFirstModule.Repro_DoesNotExist add attribute X: String(10);")
	mpr := batchProject(t)
	base := takeBatchSnapshot(t, mpr)

	out, code := execFiles(t, mpr, []string{"--no-check"}, good, bad)
	if code == 0 {
		t.Fatalf("batch with a failing script exited 0\n%s", out)
	}
	if got := changesSince(t, base, mpr); len(got) != 0 {
		t.Errorf("the batch left changes behind:\n  %s\noutput:\n%s", strings.Join(got, "\n  "), out)
	}
	if !strings.Contains(out, "bad.mdl") {
		t.Errorf("output does not name the failing script:\n%s", out)
	}
}

// Two scripts that each recreate the same entity set the same properties twice:
// the plan refuses them before anything is written.
const (
	batchConflict1 = "create or modify persistent entity MyFirstModule.Repro_BatchC (Name: String(50));"
	batchConflict2 = "create or modify persistent entity MyFirstModule.Repro_BatchC (Code: Integer);"
)

func TestExecBatchRefusesConflictingScripts(t *testing.T) {
	c1 := batchScript(t, "c1.mdl", batchConflict1)
	c2 := batchScript(t, "c2.mdl", batchConflict2)
	mpr := batchProject(t)
	base := takeBatchSnapshot(t, mpr)

	out, code := execFiles(t, mpr, nil, c1, c2)
	if code == 0 {
		t.Fatalf("conflicting scripts were accepted\n%s", out)
	}
	if !strings.Contains(out, "Refusing to execute") || !strings.Contains(out, "Nothing was written") {
		t.Errorf("output does not say the batch was refused:\n%s", out)
	}
	if !strings.Contains(out, "Repro_BatchC") {
		t.Errorf("output does not cite the conflicting element:\n%s", out)
	}
	if got := changesSince(t, base, mpr); len(got) != 0 {
		t.Errorf("a refused batch wrote:\n  %s", strings.Join(got, "\n  "))
	}
}

// --no-plan turns the refusal off: both scripts run and the last one wins.
func TestExecBatchNoPlanAppliesConflictingScripts(t *testing.T) {
	c1 := batchScript(t, "c1.mdl", batchConflict1)
	c2 := batchScript(t, "c2.mdl", batchConflict2)
	mpr := batchProject(t)
	base := takeBatchSnapshot(t, mpr)

	out, code := execFiles(t, mpr, []string{"--no-plan"}, c1, c2)
	if code != 0 {
		t.Fatalf("--no-plan exec: exit %d\n%s", code, out)
	}
	if strings.Contains(out, "Refusing to execute") {
		t.Errorf("--no-plan still refused:\n%s", out)
	}
	if !hasEntity(entityListing(t, mpr), "Repro_BatchC") {
		t.Errorf("the entity was not written")
	}
	if got := changesSince(t, base, mpr); len(got) == 0 {
		t.Errorf("no unit changed")
	}
	desc, code := runBatchCLI(t, "-p", mpr, "-c", "describe entity MyFirstModule.Repro_BatchC;")
	if code != 0 {
		t.Fatalf("describe: exit %d\n%s", code, desc)
	}
	if !strings.Contains(desc, "Code") || strings.Contains(desc, "Name:") {
		t.Errorf("the last script should win (Code, not Name):\n%s", desc)
	}
}

// --continue-on-error: a bad statement in the middle of a script is reported and
// the statements around it, and the other scripts, still apply.
func TestExecBatchContinueOnError(t *testing.T) {
	first := batchScript(t, "first.mdl", batchEntityA+"\n"+
		"alter entity MyFirstModule.Repro_DoesNotExist add attribute X: String(10);\n"+
		"create or modify persistent entity MyFirstModule.Repro_BatchD (Note: String(20));")
	second := batchScript(t, "second.mdl", batchEntityB)
	mpr := batchProject(t)
	base := takeBatchSnapshot(t, mpr)

	out, code := execFiles(t, mpr, []string{"--continue-on-error", "--no-check"}, first, second)
	if code == 0 {
		t.Errorf("a failed statement should give a non-zero exit\n%s", out)
	}
	if !strings.Contains(out, "Repro_DoesNotExist") || !strings.Contains(out, "1 failed") {
		t.Errorf("the failure is not reported:\n%s", out)
	}
	listing := entityListing(t, mpr)
	for _, name := range []string{"Repro_BatchA", "Repro_BatchD", "Repro_BatchB"} {
		if !hasEntity(listing, name) {
			t.Errorf("%s was not applied:\n%s\noutput:\n%s", name, listing, out)
		}
	}
	if got := changesSince(t, base, mpr); len(got) == 0 {
		t.Errorf("no unit changed")
	}
}

// --skip-failed: the failing script is undone alone, the independent ones stay,
// and a script that needs what the failing one would have created is skipped.
func TestExecBatchSkipFailed(t *testing.T) {
	s1 := batchScript(t, "s1.mdl", batchEntityA)
	s2 := batchScript(t, "s2.mdl", "create or modify persistent entity MyFirstModule.Repro_BatchS2 (Name: String(50));\n"+
		"alter entity MyFirstModule.Repro_DoesNotExist add attribute X: String(10);")
	s3 := batchScript(t, "s3.mdl", batchEntityB)
	s4 := batchScript(t, "s4.mdl", "create or modify persistent entity MyFirstModule.Repro_BatchS4 (Note: String(20));\n"+
		"alter entity MyFirstModule.Repro_BatchS2 add attribute Extra: String(10);")
	mpr := batchProject(t)
	base := takeBatchSnapshot(t, mpr)

	out, code := execFiles(t, mpr, []string{"--skip-failed", "--no-check"}, s1, s2, s3, s4)
	if code == 0 {
		t.Errorf("skipped scripts should give a non-zero exit\n%s", out)
	}
	listing := entityListing(t, mpr)
	for _, name := range []string{"Repro_BatchA", "Repro_BatchB"} {
		if !hasEntity(listing, name) {
			t.Errorf("%s (independent script) was not applied:\n%s\noutput:\n%s", name, listing, out)
		}
	}
	for _, name := range []string{"Repro_BatchS2", "Repro_BatchS4"} {
		if hasEntity(listing, name) {
			t.Errorf("%s belongs to a skipped script and must not be written:\n%s", name, listing)
		}
	}
	if got := changesSince(t, base, mpr); len(got) == 0 {
		t.Errorf("no unit changed")
	}
	for _, f := range []string{"s2.mdl", "s4.mdl"} {
		if !strings.Contains(out, f+" skipped") && !strings.Contains(out, f+": ") {
			t.Errorf("report does not say %s was skipped:\n%s", f, out)
		}
	}
	if !strings.Contains(out, "2 skipped") || !strings.Contains(out, "2 of 4 scripts applied") {
		t.Errorf("summary line missing:\n%s", out)
	}
	if !strings.Contains(out, "Repro_DoesNotExist") {
		t.Errorf("report does not say why s2.mdl failed:\n%s", out)
	}
}

// A second run of the same batch writes nothing.
func TestExecBatchSecondRunWritesNothing(t *testing.T) {
	a := batchScript(t, "a.mdl", batchEntityA)
	b := batchScript(t, "b.mdl", batchEntityB)
	mpr := batchProject(t)

	if out, code := execFiles(t, mpr, nil, a, b); code != 0 {
		t.Fatalf("first run: exit %d\n%s", code, out)
	}
	base := takeBatchSnapshot(t, mpr)
	out, code := execFiles(t, mpr, nil, a, b)
	if code != 0 {
		t.Fatalf("second run: exit %d\n%s", code, out)
	}
	if got := changesSince(t, base, mpr); len(got) != 0 {
		t.Errorf("the second run wrote:\n  %s", strings.Join(got, "\n  "))
	}
}
