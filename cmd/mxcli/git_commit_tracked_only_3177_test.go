// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#3177: `mxcli git commit` stages everything with `git add -A`, so
// a scratch script an agent left in the project folder landed in the app's
// history. --tracked-only stages the model — new documents included — the
// tracked files and what the user staged, and leaves other new files out.
func TestGitCommit_TrackedOnlyLeavesUntrackedFilesOut(t *testing.T) {
	dir, mprPath := doctorNoteRepo(t)
	doctorEnv(t, dir)

	// A new document: a new, untracked unit file that must be committed.
	units := baseUnits(t)
	newMf := "11111111-0000-0000-0000-000000000009"
	units[newMf] = tUnit{tMod, unitDoc(t, "Microflows$Microflow", "ACT_New")}
	writeProject(t, dir, "11.13.0", units)
	if err := os.MkdirAll(filepath.Join(dir, "mdlsource"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"mdlsource/story.mdl":    "mdl 1;",
		"mdlsource/tmp-test.mdl": "scratch",
		"untracked-note.txt":     "note to self",
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "add", "mdlsource/story.mdl") // staged by hand

	var out bytes.Buffer
	if err := commitRunWith(mprPath, "Add Thing", commitOptions{trackedOnly: true}, &out); err != nil {
		t.Fatalf("commit: %v\n%s", err, out.String())
	}
	files := committedFiles(t, dir)
	for _, want := range []string{"App.mpr", newMf + ".mxunit", "mdlsource/story.mdl"} {
		if !strings.Contains(files, want) {
			t.Errorf("%s must be committed:\n%s", want, files)
		}
	}
	for _, left := range []string{"tmp-test.mdl", "untracked-note.txt"} {
		if strings.Contains(files, left) {
			t.Errorf("%s is untracked and outside the model; --tracked-only must leave it out:\n%s", left, files)
		}
		if !strings.Contains(out.String(), left) {
			t.Errorf("the report must name %s as left out:\n%s", left, out.String())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "untracked-note.txt")); err != nil {
		t.Error("a file left out was deleted")
	}
}
