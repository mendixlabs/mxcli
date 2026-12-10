// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#2845: a run that died between its first write and Commit or
// Rollback left the project half-written, its before-images in a temporary
// folder nothing looked at again. A journal kept in the project, with a
// manifest written before each change it protects, is rolled back by the next
// run that takes the write lock.

// abandon simulates a crash: the process forgets the journal without
// committing or rolling it back, and its folder stays on disk.
func abandon(j *Journal) {
	journalMu.Lock()
	if activeJournal == j {
		activeJournal = nil
	}
	journalMu.Unlock()
}

type durableFixture struct {
	dir, mpr, unit, created string
}

// newDurableFixture is a project folder with a .mpr and a unit file.
func newDurableFixture(t *testing.T) durableFixture {
	t.Helper()
	dir := t.TempDir()
	f := durableFixture{
		dir:     dir,
		mpr:     filepath.Join(dir, "App.mpr"),
		unit:    filepath.Join(dir, "mprcontents", "ab", "cd", "unit.mxunit"),
		created: filepath.Join(dir, "mprcontents", "ef", "01", "new.mxunit"),
	}
	writeTestFile(t, f.mpr, "the database before")
	writeTestFile(t, f.unit, "the unit before")
	return f
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// projectFiles is every file and directory under dir, .mxcli left out.
func projectFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() && rel == ".mxcli" {
			return filepath.SkipDir
		}
		if d.IsDir() {
			out[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameFiles(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// writeThroughJournal changes the fixture the way a run does: each file is
// journaled before it is changed.
func writeThroughJournal(t *testing.T, f durableFixture) {
	t.Helper()
	for _, step := range []struct {
		journal func() error
		path    string
		content string
	}{
		{func() error { return journalDB(f.mpr) }, f.mpr, "the database after"},
		{func() error { return journalFile(f.unit) }, f.unit, "the unit after"},
		{func() error { return journalFile(f.created) }, f.created, "a unit the run created"},
	} {
		if err := step.journal(); err != nil {
			t.Fatalf("journal %s: %v", step.path, err)
		}
		writeTestFile(t, step.path, step.content)
	}
}

func TestRecoverJournalsRollsBackAnAbandonedRun(t *testing.T) {
	f := newDurableFixture(t)
	before := projectFiles(t, f.dir)

	j, err := BeginJournalIn(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	writeThroughJournal(t, f)
	abandon(j) // the process dies here

	// The control: the crash left the project changed.
	if sameFiles(before, projectFiles(t, f.dir)) {
		t.Fatal("the run changed nothing; the test proves nothing")
	}

	runs, err := RecoverJournals(f.dir)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if len(runs) != 1 || runs[0].PID != os.Getpid() {
		t.Errorf("recovered %+v, want the one abandoned run", runs)
	}
	if after := projectFiles(t, f.dir); !sameFiles(before, after) {
		t.Errorf("after recovery the project is not as before:\nbefore %v\nafter  %v", before, after)
	}
	if left, _ := os.ReadDir(filepath.Join(f.dir, ".mxcli", "journal")); len(left) != 0 {
		t.Errorf("the recovered journal was not removed: %v", left)
	}
	// Nothing left to recover the second time.
	if runs, err := RecoverJournals(f.dir); err != nil || len(runs) != 0 {
		t.Errorf("a second recovery found %v (err %v), want nothing", runs, err)
	}
}

// The manifest lists a before-image before the file it protects changes: a
// crash right after the journal call must already be recoverable.
func TestManifestListsABeforeImageBeforeTheChange(t *testing.T) {
	f := newDurableFixture(t)
	j, err := BeginJournalIn(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Rollback()
	if err := journalFile(f.unit); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(j.dir, journalManifestName))
	if err != nil {
		t.Fatal(err)
	}
	var m journalManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	rel, _ := filepath.Rel(f.dir, f.unit)
	if c, ok := m.Files[rel]; !ok || c == "" {
		t.Errorf("the manifest does not list a before-image of %s: %s", f.unit, data)
	}
}

// The journal this process has open is not someone else's crashed run.
func TestRecoverJournalsLeavesTheOpenJournalAlone(t *testing.T) {
	f := newDurableFixture(t)
	j, err := BeginJournalIn(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	writeThroughJournal(t, f)
	runs, err := RecoverJournals(f.dir)
	if err != nil || len(runs) != 0 {
		t.Errorf("recovered %v (err %v) while the run is still open", runs, err)
	}
	if got, _ := os.ReadFile(f.unit); string(got) != "the unit after" {
		t.Errorf("an open run's write was undone: %q", got)
	}
	if err := j.Rollback(); err != nil {
		t.Fatal(err)
	}
}

// A journal that cannot be rolled back is kept and reported, so the caller
// refuses to write over a half-written project.
func TestRecoverJournalsKeepsAJournalItCannotRollBack(t *testing.T) {
	f := newDurableFixture(t)
	j, err := BeginJournalIn(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	writeThroughJournal(t, f)
	abandon(j)
	// Lose a before-image.
	var m journalManifest
	data, _ := os.ReadFile(filepath.Join(j.dir, journalManifestName))
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	rel, _ := filepath.Rel(f.dir, f.unit)
	if err := os.Remove(filepath.Join(j.dir, m.Files[rel])); err != nil {
		t.Fatal(err)
	}

	runs, err := RecoverJournals(f.dir)
	if err == nil || !strings.Contains(err.Error(), "roll back the interrupted run") {
		t.Errorf("recover with a missing before-image: err = %v, want a refusal", err)
	}
	if len(runs) != 0 {
		t.Errorf("reported %v as recovered", runs)
	}
	if _, serr := os.Stat(j.dir); serr != nil {
		t.Errorf("the journal was removed although it could not be rolled back: %v", serr)
	}
}
