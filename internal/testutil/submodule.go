// SPDX-License-Identifier: Apache-2.0

package testutil

import "os"

// RequireSubmodulesEnv turns a missing submodule from a skip into a failure.
// CI's test job checks the submodules out and sets it, so an absence there is a
// regression in the workflow rather than an unrun test nobody sees.
const RequireSubmodulesEnv = "MXCLI_REQUIRE_SUBMODULES"

// SubmoduleSkipPrefix starts the skip message, so a run's skips for a missing
// submodule can be counted: go test -v ./... | grep -c SUBMODULE-SKIP.
const SubmoduleSkipPrefix = "SUBMODULE-SKIP"

// SkipOrFailer is the part of testing.TB that SubmoduleMissing uses.
type SkipOrFailer interface {
	Helper()
	Skipf(format string, args ...any)
	Fatalf(format string, args ...any)
}

// SubmoduleMissing ends a test whose fixture is in a git submodule that this
// checkout has not initialised; err is why the fixture could not be read.
//
// A skip prints nothing in a green run, so a clone without submodules passed
// with these tests unrun and nobody could tell (ako/mxcli#2982). The skip now
// says which submodule and how to get it, starts with SubmoduleSkipPrefix, and
// fails instead when RequireSubmodulesEnv is 1.
func SubmoduleMissing(t SkipOrFailer, submodule string, err error) {
	t.Helper()
	if os.Getenv(RequireSubmodulesEnv) == "1" {
		t.Fatalf("%s is not initialised and %s=1 requires it (git submodule update --init %s): %v",
			submodule, RequireSubmodulesEnv, submodule, err)
		return
	}
	t.Skipf("%s %s is not initialised (git submodule update --init %s): %v",
		SubmoduleSkipPrefix, submodule, submodule, err)
}
