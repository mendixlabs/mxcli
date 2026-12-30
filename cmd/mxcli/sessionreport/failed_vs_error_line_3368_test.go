// SPDX-License-Identifier: Apache-2.0

package sessionreport

import (
	"bytes"
	"strings"
	"testing"
)

// ako/mxcli#3368: `failures 67` mixed 16 calls the harness marked is_error with
// 51 calls that succeeded and only printed a line that looks like an error.
// They are different things, so the report counts them apart.
func TestFailedCallsApartFromErrorLines_3368(t *testing.T) {
	f := newFixture()
	f.model(0, bash("e1", "mxcli exec app.mdl -p app.mpr"))
	f.result("e1", "Exit code 1\nError: refused", true)
	f.model(0, bash("e2", "go test ./... | tail -3"))
	f.result("e2", "FAILED: 2 tests", false)
	f.model(0, bash("e3", "mxcli check x.mdl | tail -1"))
	f.result("e3", "Error: parse failed", false)
	f.model(0, bash("ok", "mxcli exec b.mdl -p app.mpr"))
	f.result("ok", "Created entity A.B", false)
	f.model(0)
	r := analyze(t, f)
	if r.Failures != 3 || r.FailedCalls != 1 || r.ErrorLineCalls != 2 {
		t.Fatalf("failures %d, failed calls %d, error-line calls %d; want 3, 1, 2",
			r.Failures, r.FailedCalls, r.ErrorLineCalls)
	}
	var out bytes.Buffer
	Render(&out, r)
	if !strings.Contains(out.String(), "failed calls 1, error lines in successful calls 2") {
		t.Errorf("render does not split the count:\n%s", out.String())
	}
}

// The documentation cases #2525 left: `mxcli syntax` in a shell loop, or beside
// an echo, still only reads.
func TestSyntaxInLoopIsNotAFailure_3368(t *testing.T) {
	for _, tc := range []struct {
		cmd    string
		failed bool
	}{
		{"for t in page microflow; do ./mxcli syntax $t; done", false},
		{"./mxcli syntax page; echo ---; ./mxcli syntax microflow", false},
		{"for f in *.md; do cat $f; done | head -40", false},
		// Controls: a loop that applies, or an echo beside a check, still fails.
		{"for f in *.mdl; do ./mxcli exec $f -p app.mpr; done", true},
		{"echo start; ./mxcli check x.mdl | tail -2", true},
	} {
		failed, _ := detectFailure("Bash", tc.cmd, false, "ERROR: `Action: OPEN LINK` without a URL")
		if failed != tc.failed {
			t.Errorf("%s: failed = %v, want %v", tc.cmd, failed, tc.failed)
		}
	}
}
