// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#3171 (mendixlabs/mxcli#2206): docker check and build copy the
// project before running mx, and every folder but a fixed few went along —
// test data, screenshots, browser profiles: up to 15 GB a check. A
// .mxcliignore at the project root now names what the copy leaves out.
func TestCopyProjectTree_HonoursMxcliIgnore_Issue3171(t *testing.T) {
	src := t.TempDir()
	files := []string{
		"App.mpr", "mprcontents/a/b.mxunit", "javasource/x/Y.java",
		"scratch/big.bin", "docs/media/clip.bin", "docs/README.md",
		"widgets/scratch/kept-only-if-unanchored.txt", "theme/movie.mp4", "theme/web/main.scss",
	}
	for _, f := range files {
		p := filepath.Join(src, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ignore := "# scratch\n/scratch/\ndocs/media/\n*.mp4\n*.mpr\nmprcontents/\n"
	if err := os.WriteFile(filepath.Join(src, copyIgnoreFile), []byte(ignore), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "copy")
	if err := copyProjectTree(src, dst); err != nil {
		t.Fatal(err)
	}
	exists := func(f string) bool { _, err := os.Stat(filepath.Join(dst, f)); return err == nil }
	for _, f := range []string{"scratch/big.bin", "docs/media/clip.bin", "theme/movie.mp4"} {
		if exists(f) {
			t.Errorf("%s is ignored by .mxcliignore and was copied", f)
		}
	}
	// Kept: unanchored /scratch/ only matches at the root; the model is never
	// ignored; everything else is copied as before.
	for _, f := range []string{"App.mpr", "mprcontents/a/b.mxunit", "javasource/x/Y.java", "docs/README.md",
		"widgets/scratch/kept-only-if-unanchored.txt", "theme/web/main.scss"} {
		if !exists(f) {
			t.Errorf("%s was left out of the copy", f)
		}
	}
}

func TestCopyIgnore_RefusesUnsupportedPatterns_Issue3171(t *testing.T) {
	for _, line := range []string{"!keep/", "docs/**/media"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, copyIgnoreFile), []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := readCopyIgnore(dir); err == nil || !strings.Contains(err.Error(), "not supported") {
			t.Errorf("%q: want a refusal, got %v", line, err)
		}
	}
}
