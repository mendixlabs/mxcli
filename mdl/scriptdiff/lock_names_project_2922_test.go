// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mendixlabs/mxcli/modelsdk/mpr"
)

// ako/mxcli#2922: diff refuses a script while Studio Pro's lock is beside the
// project, as exec does, but the refusal named the lock file of diff's own
// scratch copy, with the time the copy was made. The reader was told to delete
// a file in a temp folder that is gone by the time they read it.
func TestScratchLockRefusalNamesTheProject_2922(t *testing.T) {
	t.Setenv(mpr.AllowStudioProOpenEnv, "")
	projectDir := t.TempDir()
	mprPath := filepath.Join(projectDir, "Probe.mpr")
	if err := os.WriteFile(mprPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(projectDir, "Probe.mpr.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	locked := time.Date(2026, 12, 7, 22, 12, 8, 0, time.UTC)
	if err := os.Chtimes(lock, locked, locked); err != nil {
		t.Fatal(err)
	}

	s, err := NewScratch(mprPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	var spErr *mpr.StudioProOpenError
	if err := mpr.CheckStudioProOpen(s.Mpr); !errors.As(err, &spErr) {
		t.Fatalf("write to the scratch copy of a locked project: err = %v, want *StudioProOpenError", err)
	}
	if !sameFile(spErr.LockPath, lock) {
		t.Errorf("refusal names lock file %s, want the project's %s", spErr.LockPath, lock)
	}
	if !spErr.LockTime.Equal(locked) {
		t.Errorf("refusal names lock time %s, want the project lock's %s", spErr.LockTime, locked)
	}

	// The project's lock decides, not a copy of it: once Studio Pro closes the
	// project, the scratch copy is writable again.
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := mpr.CheckStudioProOpen(s.Mpr); err != nil {
		t.Errorf("after the project's lock is gone: err = %v, want nil", err)
	}
}
