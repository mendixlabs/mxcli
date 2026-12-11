// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Recovery stays inside the project it is recovering: a manifest naming a
// file elsewhere — by an absolute path, by "..", or through a symbolic link —
// is refused whole, and nothing is restored or removed.

// plantRun writes a journal run folder holding manifest m and the given
// before-images, written directly rather than by a run.
func plantRun(t *testing.T, project string, m map[string]any, copies map[string]string) string {
	t.Helper()
	dir := filepath.Join(project, ".mxcli", "journal", "run-planted")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range copies {
		writeTestFile(t, filepath.Join(dir, name), content)
	}
	if _, ok := m["version"]; !ok {
		m["version"] = journalManifestVersion
	}
	m["pid"] = 999999
	m["host"] = "another-host" // never treated as a live run of this host
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, journalManifestName), string(data))
	return dir
}

// outside is a folder beside the project with a file in it.
func outside(t *testing.T) (dir, victim string) {
	t.Helper()
	dir = t.TempDir()
	victim = filepath.Join(dir, "victim.txt")
	writeTestFile(t, victim, "the user's file")
	return dir, victim
}

func mustRefuse(t *testing.T, project, runDir string) {
	t.Helper()
	runs, err := RecoverJournals(project)
	if err == nil || !strings.Contains(err.Error(), "refusing to roll back") {
		t.Errorf("recover: err = %v, want a refusal", err)
	}
	if len(runs) != 0 {
		t.Errorf("reported %v as recovered", runs)
	}
	if _, serr := os.Stat(runDir); serr != nil {
		t.Errorf("the refused journal was removed: %v", serr)
	}
}

func mustBeIntact(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s is gone: %v", path, err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", path, got, want)
	}
}

// The control for the refusals below: a planted manifest whose paths stay in
// the project is recovered, so what refuses the others is where they point.
func TestRecoverJournalsAppliesAManifestInsideTheProject(t *testing.T) {
	project := t.TempDir()
	writeTestFile(t, filepath.Join(project, "made-by-the-run.txt"), "x")
	writeTestFile(t, filepath.Join(project, "changed.txt"), "after")
	plantRun(t, project, map[string]any{"files": map[string]string{
		"made-by-the-run.txt": "",
		"changed.txt":         "1",
	}}, map[string]string{"1": "before"})

	runs, err := RecoverJournals(project)
	if err != nil || len(runs) != 1 {
		t.Fatalf("recover: runs %v, err %v; want the planted run recovered", runs, err)
	}
	if _, err := os.Stat(filepath.Join(project, "made-by-the-run.txt")); !os.IsNotExist(err) {
		t.Errorf("a file the run created was not removed: %v", err)
	}
	mustBeIntact(t, filepath.Join(project, "changed.txt"), "before")
}

func TestRecoverJournalsRefusesAPathOutsideTheProject(t *testing.T) {
	for name, path := range map[string]func(project, victim string) string{
		"absolute": func(_, victim string) string { return victim },
		"dot-dot": func(project, victim string) string {
			rel, _ := filepath.Rel(project, victim)
			return rel
		},
	} {
		t.Run(name, func(t *testing.T) {
			project := t.TempDir()
			_, victim := outside(t)
			_, other := outside(t)
			inside := filepath.Join(project, "made-by-the-run.txt")
			writeTestFile(t, inside, "x")
			run := plantRun(t, project, map[string]any{"files": map[string]string{
				path(project, victim): "",  // delete
				path(project, other):  "1", // overwrite
				"made-by-the-run.txt": "",  // a valid entry beside them
			}}, map[string]string{"1": "planted"})

			mustRefuse(t, project, run)
			mustBeIntact(t, victim, "the user's file")
			mustBeIntact(t, other, "the user's file")
			// Refused whole: not even the valid entry was acted on.
			mustBeIntact(t, inside, "x")
		})
	}
}

func TestRecoverJournalsRefusesADatabaseOutsideTheProject(t *testing.T) {
	project := t.TempDir()
	_, victim := outside(t)
	run := plantRun(t, project, map[string]any{"dbs": map[string]any{
		"App.mpr": []map[string]string{{"path": victim, "copy": ""}},
	}}, nil)

	mustRefuse(t, project, run)
	mustBeIntact(t, victim, "the user's file")
}

// A before-image is read from the journal folder only.
func TestRecoverJournalsRefusesABeforeImageOutsideTheJournal(t *testing.T) {
	project := t.TempDir()
	_, secret := outside(t)
	run := plantRun(t, project, map[string]any{"files": map[string]string{
		"leak.txt": secret,
	}}, nil)

	mustRefuse(t, project, run)
	if _, err := os.Stat(filepath.Join(project, "leak.txt")); !os.IsNotExist(err) {
		t.Errorf("a file outside the journal was copied into the project: %v", err)
	}

	// Nor through a link in the journal folder.
	if err := os.Symlink(secret, filepath.Join(run, "1")); err != nil {
		t.Skipf("symlinks: %v", err)
	}
	plantRun(t, project, map[string]any{"files": map[string]string{"leak.txt": "1"}}, nil)
	mustRefuse(t, project, run)
	if _, err := os.Stat(filepath.Join(project, "leak.txt")); !os.IsNotExist(err) {
		t.Errorf("a linked before-image was copied into the project: %v", err)
	}
}

func TestRecoverJournalsRefusesASymbolicLinkInTheProject(t *testing.T) {
	project := t.TempDir()
	out, victim := outside(t)
	if err := os.Symlink(out, filepath.Join(project, "link")); err != nil {
		t.Skipf("symlinks: %v", err)
	}
	run := plantRun(t, project, map[string]any{"files": map[string]string{
		filepath.Join("link", "victim.txt"): "",
	}}, nil)

	mustRefuse(t, project, run)
	mustBeIntact(t, victim, "the user's file")
}

// Format 1 held absolute paths; this build does not guess what they meant.
func TestRecoverJournalsRefusesAFormat1Manifest(t *testing.T) {
	project := t.TempDir()
	_, victim := outside(t)
	run := plantRun(t, project, map[string]any{"version": 1, "files": map[string]string{victim: ""}}, nil)

	mustRefuse(t, project, run)
	mustBeIntact(t, victim, "the user's file")
}

// A crashed project copied elsewhere: recovering the copy restores the copy,
// and leaves the original alone. With absolute paths it rolled back the
// original instead.
func TestRecoverJournalsInACopyRestoresTheCopy(t *testing.T) {
	f := newDurableFixture(t)
	before := projectFiles(t, f.dir)
	j, err := BeginJournalIn(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	writeThroughJournal(t, f)
	abandon(j)
	crashed := projectFiles(t, f.dir)
	if sameFiles(before, crashed) {
		t.Fatal("the run changed nothing; the test proves nothing")
	}

	copyDir := filepath.Join(t.TempDir(), "copy")
	if err := os.CopyFS(copyDir, os.DirFS(f.dir)); err != nil {
		t.Fatal(err)
	}
	runs, err := RecoverJournals(copyDir)
	if err != nil || len(runs) != 1 {
		t.Fatalf("recover the copy: runs %v, err %v", runs, err)
	}
	if got := projectFiles(t, copyDir); !sameFiles(before, got) {
		t.Errorf("the copy was not restored:\nwant %v\ngot  %v", before, got)
	}
	if got := projectFiles(t, f.dir); !sameFiles(crashed, got) {
		t.Errorf("recovering the copy changed the original:\nwant %v\ngot  %v", crashed, got)
	}
}

// A durable journal cannot record a file outside its project — recovery would
// refuse it — so the write is refused rather than left unprotected.
func TestDurableJournalRefusesAFileOutsideTheProject(t *testing.T) {
	f := newDurableFixture(t)
	_, victim := outside(t)
	j, err := BeginJournalIn(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Rollback()
	if err := journalFile(victim); err == nil || !strings.Contains(err.Error(), "outside the project") {
		t.Errorf("journal a file outside the project: err = %v, want a refusal", err)
	}
}

// Recovery resolves the project's symbolic links; the journal this process
// has open is still recognised when the project was named through one.
func TestRecoverJournalsLeavesTheOpenJournalAloneThroughALink(t *testing.T) {
	f := newDurableFixture(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(f.dir, link); err != nil {
		t.Skipf("symlinks: %v", err)
	}
	via := durableFixture{
		dir:     link,
		mpr:     filepath.Join(link, "App.mpr"),
		unit:    filepath.Join(link, "mprcontents", "ab", "cd", "unit.mxunit"),
		created: filepath.Join(link, "mprcontents", "ef", "01", "new.mxunit"),
	}
	j, err := BeginJournalIn(via.dir)
	if err != nil {
		t.Fatal(err)
	}
	writeThroughJournal(t, via)
	runs, err := RecoverJournals(via.dir)
	if err != nil || len(runs) != 0 {
		t.Errorf("recovered %v (err %v) while the run is still open", runs, err)
	}
	mustBeIntact(t, f.unit, "the unit after")
	if err := j.Rollback(); err != nil {
		t.Fatal(err)
	}
	mustBeIntact(t, f.unit, "the unit before")
}

// mendixlabs/mxcli#2118: under a relative -p the writer journals relative unit
// paths. They are recorded, and a crashed run is recovered, from the project
// named the same relative way.
func TestDurableJournalWithARelativeProjectPath(t *testing.T) {
	f := newDurableFixture(t)
	before := projectFiles(t, f.dir)
	t.Chdir(filepath.Dir(f.dir))
	base := filepath.Base(f.dir)
	rel := durableFixture{
		dir:     base,
		mpr:     filepath.Join(base, "App.mpr"),
		unit:    filepath.Join(base, "mprcontents", "ab", "cd", "unit.mxunit"),
		created: filepath.Join(base, "mprcontents", "ef", "01", "new.mxunit"),
	}
	j, err := BeginJournalIn(rel.dir)
	if err != nil {
		t.Fatal(err)
	}
	writeThroughJournal(t, rel) // fails here when a relative path is refused
	abandon(j)
	if sameFiles(before, projectFiles(t, f.dir)) {
		t.Fatal("the run changed nothing; the test proves nothing")
	}
	runs, err := RecoverJournals(rel.dir)
	if err != nil || len(runs) != 1 {
		t.Fatalf("recover: runs %v, err %v", runs, err)
	}
	if after := projectFiles(t, f.dir); !sameFiles(before, after) {
		t.Errorf("not restored:\nbefore %v\nafter  %v", before, after)
	}
}
