// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

// gitRepoWithProject makes a repository holding app/App.mpr, commits it as "old",
// then changes the working copy to "new". It returns the project path.
func gitRepoWithProject(t *testing.T) (root, project string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root = t.TempDir()
	project = filepath.Join(root, "app", "App.mpr")
	run := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", root, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	mustWrite(t, project, "old")
	run("add", ".")
	run("commit", "-q", "-m", "base")
	mustWrite(t, project, "new")
	return root, project
}

// fakeRecorder stands in for `mxcli verify --update-baseline` on the export: it
// checks it was pointed at the base's project and writes the stage files.
type fakeRecorder struct {
	calls    int
	sawOld   bool
	statuses map[string]string // stage -> status to report
}

func (f *fakeRecorder) record(args []string) ([]byte, []byte, error) {
	f.calls++
	var project, dir string
	var stages []string
	for i := 0; i < len(args)-1; i++ {
		switch args[i] {
		case "-p":
			project = args[i+1]
		case "--baseline-dir":
			dir = args[i+1]
		case "--stages":
			stages = strings.Split(args[i+1], ",")
		}
	}
	if b, err := os.ReadFile(project); err == nil && string(b) == "old" {
		f.sawOld = true
	}
	type stage struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	var out struct {
		Stages []stage `json:"stages"`
	}
	for _, s := range stages {
		st := f.statuses[s]
		if st == "" {
			st = verify.StatusPassed
		}
		if st == verify.StatusPassed {
			_ = os.WriteFile(filepath.Join(dir, s+".json"), []byte(`{"version":1}`), 0o644)
		}
		out.Stages = append(out.Stages, stage{s, st, "why"})
	}
	b, _ := json.Marshal(out)
	return b, nil, nil
}

func TestVerifyBaseRecordsTheRefNotTheWorkingCopy(t *testing.T) {
	root, project := gitRepoWithProject(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	f := &fakeRecorder{}
	stages := []string{verify.StageLint, verify.StageMxCheck}
	dir, err := verifyRecordBase(verifyBaseOptions{project: project, ref: "HEAD", stages: stages, record: f.record})
	if err != nil {
		t.Fatal(err)
	}
	if !f.sawOld {
		t.Error("the base was recorded on the working copy, not on the ref")
	}
	for _, n := range []string{"lint.json", "mxcheck.json"} {
		if !verifyFileExists(filepath.Join(dir, n)) {
			t.Errorf("%s not recorded in %s", n, dir)
		}
	}
	if b, _ := os.ReadFile(project); string(b) != "new" {
		t.Errorf("the working copy changed: %q", b)
	}
	if out, _ := exec.Command("git", "-C", root, "worktree", "list").Output(); strings.Count(string(out), "\n") != 1 {
		t.Errorf("the export's worktree was left behind:\n%s", out)
	}
	// The same commit again comes from the cache: nothing is recorded twice.
	if again, err := verifyRecordBase(verifyBaseOptions{project: project, ref: "HEAD", stages: stages, record: f.record}); err != nil || again != dir || f.calls != 1 {
		t.Errorf("second run: dir %q (first %q), %d recordings, %v", again, dir, f.calls, err)
	}
	// A stage not yet cached is recorded on its own.
	if _, err := verifyRecordBase(verifyBaseOptions{project: project, ref: "HEAD", stages: []string{verify.StageLint, verify.StageTest}, record: f.record}); err != nil || f.calls != 2 {
		t.Errorf("a new stage: %d recordings, %v", f.calls, err)
	}
}

// A base without tests has no failing tests: its baseline is empty rather than
// missing, so every test failing now is new. A stage the base could not record
// is an error, not a missing file the run would then refuse over.
func TestVerifyBaseSkippedAndFailedStages(t *testing.T) {
	_, project := gitRepoWithProject(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	f := &fakeRecorder{statuses: map[string]string{verify.StageTest: verify.StatusSkipped}}
	dir, err := verifyRecordBase(verifyBaseOptions{project: project, ref: "HEAD", stages: []string{verify.StageTest}, record: f.record})
	if err != nil {
		t.Fatal(err)
	}
	b, err := verify.LoadMxBaseline(filepath.Join(dir, "test.json"))
	if err != nil || b == nil || len(b.Findings) != 0 {
		t.Errorf("a base without tests: %+v, %v", b, err)
	}

	f = &fakeRecorder{statuses: map[string]string{verify.StageLint: verify.StatusError}}
	_, err = verifyRecordBase(verifyBaseOptions{project: project, ref: "HEAD", stages: []string{verify.StageLint}, record: f.record})
	if err == nil || !strings.Contains(err.Error(), "lint") {
		t.Errorf("a base lint could not record was not an error: %v", err)
	}
}

func TestVerifyBaseRefusesWhatItCannotExport(t *testing.T) {
	_, project := gitRepoWithProject(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	f := &fakeRecorder{}
	if _, err := verifyRecordBase(verifyBaseOptions{project: project, ref: "no-such-ref", stages: []string{verify.StageLint}, record: f.record}); err == nil {
		t.Error("an unknown ref was accepted")
	}
	outside := filepath.Join(t.TempDir(), "App.mpr")
	mustWrite(t, outside, "x")
	if _, err := verifyRecordBase(verifyBaseOptions{project: outside, ref: "HEAD", stages: []string{verify.StageLint}, record: f.record}); err == nil {
		t.Error("a project outside any repository was accepted")
	}
	if f.calls != 0 {
		t.Errorf("recorded %d times for exports that cannot exist", f.calls)
	}
}

// --base compares the scores too: the base's report.json is recorded with the
// rest, so the report line says how the score moved since the ref.
func TestVerifyBaseRecordsTheScores(t *testing.T) {
	_, project := gitRepoWithProject(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	f := &fakeRecorder{}
	dir, err := verifyRecordBase(verifyBaseOptions{project: project, ref: "HEAD", stages: []string{verify.StageReport}, record: f.record})
	if err != nil || f.calls != 1 || !verifyFileExists(filepath.Join(dir, "report.json")) {
		t.Errorf("report.json at the base: dir %q, %d recordings, %v", dir, f.calls, err)
	}
}
