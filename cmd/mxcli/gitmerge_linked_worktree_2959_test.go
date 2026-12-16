// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#2959: a branch merged while it is still checked out in a linked
// worktree cannot be deleted in Studio Pro ("Cannot delete branch … as it is
// the current HEAD of a linked repository"). git merge said only how to push;
// it now names the worktree and the command that removes it.
func TestGitMerge_NamesTheLinkedWorktreeOfTheMergedBranch_2959(t *testing.T) {
	for _, tc := range []struct {
		name string
		from string // where the merged branch starts
	}{
		{"merge commit", "HEAD~1"},
		{"fast-forward", "HEAD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, mprPath := doctorNoteRepo(t)
			doctorEnv(t, dir)
			gitIn(t, dir, "branch", "agent", tc.from)
			wt := filepath.Join(t.TempDir(), "agent-wt")
			gitIn(t, dir, "worktree", "add", "-q", wt, "agent")
			if err := os.WriteFile(filepath.Join(wt, "NOTES.txt"), []byte("agent\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			gitIn(t, wt, "add", "NOTES.txt")
			gitIn(t, wt, "commit", "-q", "-m", "agent work")
			// A worktree on another branch is none of this merge's business.
			other := filepath.Join(t.TempDir(), "other-wt")
			gitIn(t, dir, "worktree", "add", "-q", "-b", "unrelated", other, "HEAD~1")

			noMx := mxRunners{merge: func(base, mine, theirs string, shas [3]string) (int, string, error) {
				t.Fatal("mx must not run on a merge git resolves itself")
				return 0, "", nil
			}}
			var out bytes.Buffer
			if err := mergeRun(mprPath, "agent", "", "", "", false, noMx, &out); err != nil {
				t.Fatalf("mergeRun: %v\n%s", err, out.String())
			}
			got := out.String()
			resolved, _ := filepath.EvalSymlinks(wt)
			if !strings.Contains(got, "git worktree remove") ||
				!(strings.Contains(got, wt) || strings.Contains(got, resolved)) {
				t.Errorf("output does not name the linked worktree %s or how to remove it:\n%s", wt, got)
			}
			if strings.Contains(got, "other-wt") {
				t.Errorf("output names a worktree on an unmerged branch:\n%s", got)
			}
		})
	}
}
