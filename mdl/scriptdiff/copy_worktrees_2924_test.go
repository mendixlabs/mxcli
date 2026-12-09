// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCopyProjectSkipsNestedProjectCheckouts is ako/mxcli#2924
// (mendixlabs/mxcli#2065): `mxcli diff` copied the whole project folder, and a
// checkout that keeps git worktrees under .claude/worktrees — each a full copy
// of the project — made diff not finish. A nested folder that is another
// project checkout (its own .git, file or folder, and an .mpr) is left out, as
// is theme-cache; exec reads and writes neither.
//
// The controls: a nested .git without an .mpr (a submodule under javasource,
// which exec can write to) and an .mpr without a .git (an ordinary folder that
// happens to hold one) are still copied, and so are .claude's other files.
func TestCopyProjectSkipsNestedProjectCheckouts(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("App.mpr", "model")
	write(".claude/settings.json", "{}")
	// A git worktree: .git is a file pointing at the main repository.
	write(".claude/worktrees/wt1/.git", "gitdir: ../../../.git/worktrees/wt1")
	write(".claude/worktrees/wt1/App.mpr", "model copy")
	write(".claude/worktrees/wt1/mprcontents/ab/cd/unit.mxunit", "unit")
	// A full clone elsewhere in the folder: .git is a folder.
	write("scratch/clone/.git/HEAD", "ref: refs/heads/main")
	write("scratch/clone/App.mpr", "model copy")
	write("theme-cache/web/main.css", "compiled")
	// Controls.
	write("javasource/lib/.git", "gitdir: ../../.git/modules/lib")
	write("javasource/lib/Lib.java", "class Lib {}")
	write("resources/fixtures/Old.mpr", "a stored model, no checkout")

	scratch := filepath.Join(base, "scratch-out")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(scratch, "project")
	if err := copyProject(src, dst); err != nil {
		t.Fatalf("copyProject: %v", err)
	}

	for _, gone := range []string{".claude/worktrees/wt1", "scratch/clone", "theme-cache"} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Errorf("%s was copied; it must be left out", gone)
		}
	}
	for _, kept := range []string{"App.mpr", ".claude/settings.json", "javasource/lib/Lib.java", "javasource/lib/.git", "resources/fixtures/Old.mpr"} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(kept))); err != nil {
			t.Errorf("%s was not copied: %v", kept, err)
		}
	}
}
