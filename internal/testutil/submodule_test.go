// SPDX-License-Identifier: Apache-2.0

package testutil

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

type recorder struct{ skipped, failed string }

func (r *recorder) Helper()                   {}
func (r *recorder) Skipf(f string, a ...any)  { r.skipped = fmt.Sprintf(f, a...) }
func (r *recorder) Fatalf(f string, a ...any) { r.failed = fmt.Sprintf(f, a...) }

// ako/mxcli#2982: a missing submodule skipped silently; the skip is now
// countable, and fails when the run requires submodules.
func TestSubmoduleMissing_2982(t *testing.T) {
	missing := errors.New("stat testdata/testapp/TestApp/TestApp.mpr: no such file or directory")

	t.Setenv(RequireSubmodulesEnv, "")
	var r recorder
	SubmoduleMissing(&r, "testdata/testapp", missing)
	if r.failed != "" || !strings.HasPrefix(r.skipped, SubmoduleSkipPrefix+" testdata/testapp ") ||
		!strings.Contains(r.skipped, "git submodule update --init testdata/testapp") {
		t.Errorf("by default: skipped %q, failed %q; want a %s skip naming the remedy", r.skipped, r.failed, SubmoduleSkipPrefix)
	}

	t.Setenv(RequireSubmodulesEnv, "1")
	r = recorder{}
	SubmoduleMissing(&r, "testdata/testapp", missing)
	if r.skipped != "" || !strings.Contains(r.failed, "testdata/testapp") {
		t.Errorf("with %s=1: skipped %q, failed %q; want a failure", RequireSubmodulesEnv, r.skipped, r.failed)
	}
}
