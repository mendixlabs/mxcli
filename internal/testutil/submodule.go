// SPDX-License-Identifier: Apache-2.0

package testutil

import (
	"os"
	"testing"
)

// RequireSubmodulesEnv, when set to 1, turns a missing git submodule from a
// skipped test into a failed one. Set it where the submodules are expected (the
// release gate, CI): a skip prints nothing in a green run, so a checkout that
// never ran `git submodule update --init` passes with those tests unrun.
const RequireSubmodulesEnv = "MXCLI_REQUIRE_SUBMODULES"

// SubmoduleSkipMarker starts the message of every test skipped for a missing
// submodule, so a run's output can be counted for them:
//
//	go test -json ./... | grep -c SUBMODULE-SKIP
const SubmoduleSkipMarker = "SUBMODULE-SKIP"

// SubmoduleMissing ends a test whose fixture lives in a git submodule that is
// not checked out (err is what looking for it returned). Without
// MXCLI_REQUIRE_SUBMODULES=1 the test is skipped with a marked message; with it
// the test fails.
func SubmoduleMissing(t testing.TB, submodule string, err error) {
	t.Helper()
	if os.Getenv(RequireSubmodulesEnv) == "1" {
		t.Fatalf("%s is required (%s=1) but not initialised: %v; run `git submodule update --init %s`",
			submodule, RequireSubmodulesEnv, err, submodule)
	}
	t.Skipf("%s %s not initialised (run `git submodule update --init %s`): %v",
		SubmoduleSkipMarker, submodule, submodule, err)
}
