// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ako/mxcli#3170 (mendixlabs/mxcli#2205): after a Studio Pro crash its lock
// file stayed behind, and every write was refused with the same message
// whether Studio Pro ran or not. An agent cannot tell, so it stopped and
// waited for a developer. The lock file names the process; the refusal says
// whether that process is still running.
func TestStudioProOpen_NamesWhetherTheLockProcessRuns_3170(t *testing.T) {
	t.Setenv(AllowStudioProOpenEnv, "")
	for _, tc := range []struct {
		name, lock, want, notWant string
	}{
		// A pid far above any pid_max: never running.
		{"stale", `{"SessionId":"x","ProcessId":2147480000}`, "process 2147480000, which is not running", "which is running"},
		{"live", fmt.Sprintf(`{"SessionId":"x","ProcessId":%d}`, os.Getpid()), fmt.Sprintf("process %d, which is running", os.Getpid()), "not running"},
		// Control: a lock without a readable process id keeps the old message.
		{"no pid", ``, "If Studio Pro is not running", "which is"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			mpr := filepath.Join(dir, "App.mpr")
			if err := os.WriteFile(filepath.Join(dir, "app.mpr.lock"), []byte(tc.lock), 0o644); err != nil {
				t.Fatal(err)
			}
			err := CheckStudioProOpen(mpr)
			var spErr *StudioProOpenError
			if !errors.As(err, &spErr) {
				t.Fatalf("err = %v, want *StudioProOpenError (the write is still refused)", err)
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.want) || strings.Contains(msg, tc.notWant) {
				t.Errorf("message %q: want %q, not %q", msg, tc.want, tc.notWant)
			}
		})
	}
}
