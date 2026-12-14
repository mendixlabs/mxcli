// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// refusingRename refuses the first n renames, as Windows refuses a rename over
// a definition a reader holds open, and counts every attempt.
func refusingRename(t *testing.T, n int) *int {
	t.Helper()
	calls := 0
	old := renameFile
	t.Cleanup(func() { renameFile = old })
	renameFile = func(from, to string) error {
		calls++
		if calls <= n {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: os.ErrPermission}
		}
		return os.Rename(from, to)
	}
	return &calls
}

func withRenameRetryWindow(t *testing.T, d time.Duration) {
	t.Helper()
	old := renameRetryWindow
	t.Cleanup(func() { renameRetryWindow = old })
	renameRetryWindow = d
}

// A rename refused while a reader holds the definition fell back at once to an
// in-place write, which truncates the file under that reader (#2983). The
// refusal clears in milliseconds, so the rename is retried first.
func TestWriteDefinitionFileRetriesARefusedRename(t *testing.T) {
	withRenameRetryWindow(t, time.Second)
	calls := refusingRename(t, 3)
	path := filepath.Join(t.TempDir(), "W.def.json")
	if err := os.WriteFile(path, []byte(`{"old":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := writeDefinitionFile(path, []byte(`{"new":true}`)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != `{"new":true}` {
		t.Fatalf("content = %s, want the new definition", got)
	}
	if *calls != 4 {
		t.Errorf("rename attempted %d time(s), want 4: three refusals, then the rename that lands", *calls)
	}
	if left, _ := filepath.Glob(path + ".tmp-*"); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

// Control: with no retry window (every platform but Windows), a refusal still
// falls back to the in-place write at once, and the definition is still written.
func TestWriteDefinitionFileFallsBackWithoutARetryWindow(t *testing.T) {
	withRenameRetryWindow(t, 0)
	calls := refusingRename(t, 1000)
	path := filepath.Join(t.TempDir(), "W.def.json")

	if err := writeDefinitionFile(path, []byte(`{"new":true}`)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != `{"new":true}` {
		t.Fatalf("content = %s, want the new definition", got)
	}
	if *calls != 1 {
		t.Errorf("rename attempted %d time(s), want 1 before the fallback", *calls)
	}
	if left, _ := filepath.Glob(path + ".tmp-*"); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}
