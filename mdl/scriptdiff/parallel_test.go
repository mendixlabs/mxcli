// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// writeTree creates n files spread over nested directories under root and returns
// their paths relative to root with their contents.
func writeTree(t *testing.T, root string, n int) map[string]string {
	t.Helper()
	files := map[string]string{}
	for i := 0; i < n; i++ {
		rel := filepath.Join(fmt.Sprintf("d%d", i%7), fmt.Sprintf("e%d", i%3), fmt.Sprintf("f%d.txt", i))
		content := fmt.Sprintf("content %d", i)
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		files[rel] = content
	}
	return files
}

func TestCopyProjectCopiesEveryFileAndSkipsBuildDirs(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	files := writeTree(t, src, 300)
	for _, skipped := range []string{".git", "deployment", "packages", "node_modules"} {
		if err := os.MkdirAll(filepath.Join(src, skipped), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, skipped, "big.bin"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scratch := filepath.Join(base, "scratch")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(scratch, "project")

	if err := copyProject(src, dst); err != nil {
		t.Fatalf("copyProject: %v", err)
	}
	for rel, want := range files {
		got, err := os.ReadFile(filepath.Join(dst, rel))
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
		if string(got) != want {
			t.Fatalf("%s: got %q, want %q", rel, got, want)
		}
	}
	for _, skipped := range []string{".git", "deployment", "packages", "node_modules"} {
		if _, err := os.Stat(filepath.Join(dst, skipped)); !os.IsNotExist(err) {
			t.Errorf("%s was copied; it must be left out", skipped)
		}
	}
}

func TestRemoveAllParallelRemovesTheTree(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tree")
	writeTree(t, dir, 200)
	if err := removeAllParallel(dir, 3); err != nil {
		t.Fatalf("removeAllParallel: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("%s still exists", dir)
	}
	if err := removeAllParallel(dir, 3); err != nil {
		t.Fatalf("removing a missing folder must not fail: %v", err)
	}
}

func TestHashFileIsSHA256(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	data := []byte("hello mxcli")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := hashFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := sha256.Sum256(data); got != want {
		t.Fatalf("got %x, want %x", got, want)
	}
	if _, err := hashFile(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("hashing a missing file must fail")
	}
}
