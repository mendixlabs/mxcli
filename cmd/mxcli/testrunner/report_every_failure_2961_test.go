// SPDX-License-Identifier: Apache-2.0

package testrunner

import (
	"strings"
	"testing"
)

// ako/mxcli#2961: a failed test reported the actual value of one comparison at
// most. A combined `@expect $A = 3 and $B = 2` reported none, and after the
// first failing `@expect` the rest were not evaluated, so a second wrong value
// showed only on the next run, each a build.

// A combined assertion reports the observed value of every comparison it can
// type, labelled with the side the test observed.
func TestCombinedExpectReportsEachActual_2961(t *testing.T) {
	got := expectOf("$A = 3 and $B = 2 and $C = 1").Actual
	want := "'$A = ' + toString($A) + ', $B = ' + toString($B) + ', $C = ' + toString($C)"
	if got != want {
		t.Errorf("actual expression\n got: %s\nwant: %s", got, want)
	}
	// A comparison whose type cannot be pinned contributes nothing; the
	// others still report.
	got = expectOf("$S = 'x' or $Obj = empty").Actual
	if got != "'$S = ' + $S" {
		t.Errorf("mixed or: got %q", got)
	}
	// A single comparison keeps its bare form.
	if got := expectOf("$A = 3").Actual; got != "toString($A)" {
		t.Errorf("single comparison: got %q", got)
	}
}

// Every @expect is evaluated in the generated microflow: none is gated on the
// verdict still being PASS, and a later failure is appended to an earlier one.
func TestEveryExpectIsEvaluated_Microflow_2961(t *testing.T) {
	var b strings.Builder
	writeExpectCheck(&b, expectOf("$B = 2"))
	got := b.String()
	if strings.HasPrefix(strings.TrimSpace(got), "IF $Verdict = '"+verdictPass+"' THEN\n    IF $B = 2") ||
		strings.Contains(got, "IF $Verdict = '"+verdictPass+"' THEN\n    IF $B = 2 THEN") {
		t.Errorf("the assertion is still gated on an earlier PASS:\n%s", got)
	}
	if !strings.Contains(got, "SET $Verdict = $Verdict + '; expected $B = 2, actual: ' + toString($B);") {
		t.Errorf("a later failure is not appended to an earlier one:\n%s", got)
	}
}

// The endpoint's interpreter does the same: it collects every failure.
func TestEveryExpectIsEvaluated_Endpoint_2961(t *testing.T) {
	if !strings.Contains(endpointJava, `String.join("; ", failures)`) {
		t.Error("the endpoint interpreter still returns at the first failing @expect")
	}
}
