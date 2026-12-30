// SPDX-License-Identifier: Apache-2.0

package verify

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// The shape `mxcli test --junit` writes (recorded from a real run, with a failure,
// an error, a skip and two tests of the same name added).
const junitMixed = `<?xml version="1.0" encoding="UTF-8"?>
<testsuites>
  <testsuite name="tests" tests="6" failures="1" errors="1" skipped="1" time="0.073">
    <testcase name="Closing a request marks it Closed" classname="tests.ServiceFlow" file="tests/ServiceFlow.test.mdl" time="0.024"></testcase>
    <testcase name="Closing a request stamps the close time" classname="tests.ServiceFlow" file="tests/ServiceFlow.test.mdl" time="0.007">
      <failure message="expected $r/Closed = true, got false">expected $r/Closed = true, got false</failure>
    </testcase>
    <testcase name="Engineer targeting" classname="tests.ServiceFlow" file="tests/ServiceFlow.test.mdl" time="0.038">
      <error message="NullPointerException in ACT_Target">NullPointerException in ACT_Target</error>
    </testcase>
    <testcase name="Not yet" classname="tests.ServiceFlow" file="tests/ServiceFlow.test.mdl" time="0"><skipped message="wip"></skipped></testcase>
    <testcase name="Twin" classname="tests.Other" file="tests/Other.test.mdl" time="0"><failure message="a">a</failure></testcase>
    <testcase name="Twin" classname="tests.Other" file="tests/Other.test.mdl" time="0"><failure message="b">b</failure></testcase>
  </testsuite>
</testsuites>`

func TestTestFindingsFromJUnit(t *testing.T) {
	run, err := JUnitFindings([]byte(junitMixed), "")
	if err != nil {
		t.Fatal(err)
	}
	fs := run.Findings
	if run.Ran != 6 || len(run.Files) != 2 || !run.Files["tests/ServiceFlow.test.mdl"] {
		t.Errorf("ran = %d, files = %v; want 6 tests in 2 files", run.Ran, run.Files)
	}
	if len(fs) != 4 {
		t.Fatalf("findings = %+v; want the failure, the error and both twins (not the pass, not the skip)", fs)
	}
	keys := map[string]bool{}
	for _, f := range fs {
		if f.Stage != StageTest || f.Severity != "error" {
			t.Errorf("finding %+v: a failing test is an error of the test stage", f)
		}
		if keys[f.Key] {
			t.Errorf("two findings share key %q: two tests of one name must stay two", f.Key)
		}
		keys[f.Key] = true
		if strings.Contains(f.Message, f.Element) {
			t.Errorf("message %q repeats the test name, which the report prints beside it", f.Message)
		}
		if strings.Contains(f.Key, "expected") || strings.Contains(f.Key, "NullPointer") {
			t.Errorf("key %q holds the message, which changes between runs", f.Key)
		}
	}
	// The same failing test with another message is the same finding.
	again, _ := JUnitFindings([]byte(strings.Replace(junitMixed, "got false", "got empty", 2)), "")
	if again.Findings[0].Key != fs[0].Key {
		t.Errorf("a changed message changed the key: %q vs %q", again.Findings[0].Key, fs[0].Key)
	}
}

// A test file is named relative to the project, so the same baseline matches
// wherever the project is checked out and whatever directory verify ran in.
func TestTestFindingsKeyIsRelativeToTheProject(t *testing.T) {
	dir := t.TempDir()
	abs := strings.ReplaceAll(junitMixed, `file="tests/`, `file="`+filepath.ToSlash(dir)+`/tests/`)
	a, err := JUnitFindings([]byte(abs), dir)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := JUnitFindings([]byte(junitMixed), dir)
	fromAbs, fromRel := a.Findings, r.Findings
	if fromAbs[0].Key != fromRel[0].Key || fromAbs[0].Document != "tests/ServiceFlow.test.mdl" || !a.Files["tests/ServiceFlow.test.mdl"] {
		t.Errorf("absolute %q (%s) vs relative %q", fromAbs[0].Key, fromAbs[0].Document, fromRel[0].Key)
	}
}

// The control: an all-pass run has no findings, and a file that is not JUnit is
// an error rather than a clean run.
func TestTestFindingsPassAndUnreadable(t *testing.T) {
	pass := `<testsuites><testsuite name="t" tests="1"><testcase name="a" file="t/a.test.mdl"></testcase></testsuite></testsuites>`
	run, err := JUnitFindings([]byte(pass), "")
	if err != nil || len(run.Findings) != 0 || run.Ran != 1 {
		t.Errorf("all-pass: %+v %v", run, err)
	}
	if _, err := JUnitFindings([]byte("Error: build failed"), ""); err == nil {
		t.Error("text that is not JUnit was read as a run")
	}
	if _, err := JUnitFindings([]byte(`<testsuites></testsuites>`), ""); err == nil {
		t.Error("a report with no suite was read as a run")
	}
}

// A failing test fails its own bit, after the four earlier stages' bits.
func TestRunTestStageFailureBit(t *testing.T) {
	r := Run(Options{Stages: []string{StageTest}}, map[string]Stage{
		StageTest: ok(Outcome{New: []Finding{f(StageTest, "k", "error")}}),
	})
	// 16 would be the failure base itself, so a failed test would read as a
	// failure of no stage: its bit is 32, and the exit 48.
	if r.Exit != 48 {
		t.Errorf("exit = %d, want 48", r.Exit)
	}
	seen := map[int]string{}
	for stage, bit := range stageBit {
		if stage == StageJourneys {
			continue // shares smoke's bit on purpose (TestBuildAndSmokeExitBits)
		}
		if bit&ExitFailedBase != 0 || seen[bit] != "" {
			t.Errorf("stage %s has bit %d, which collides with the failure base or %q", stage, bit, seen[bit])
		}
		seen[bit] = stage
	}
	if _, err := Through(StageTest); err != nil {
		t.Errorf("--through test: %v", err)
	}
}

// A stage with nothing to do (no tests) needs no baseline: its missing baseline
// must not refuse the run.
func TestNoBaselineIgnoresASkippedStage(t *testing.T) {
	ranLint := false
	r := Run(Options{Stages: []string{StageLint, StageTest},
		Skip:       map[string]string{StageTest: "no tests (tests/)"},
		NoBaseline: map[string]string{StageTest: "verify-baseline/test.json"},
	}, map[string]Stage{StageLint: func() (Outcome, error) { ranLint = true; return Outcome{}, nil }})
	if !ranLint || r.Exit != ExitOK {
		t.Errorf("a skipped stage's missing baseline refused the run: exit %d, lint ran %v", r.Exit, ranLint)
	}
}

// report is informational: it never changes the exit code, not even when it
// cannot run, and it has no exit bit.
func TestReportNeverChangesTheExit(t *testing.T) {
	if _, ok := stageBit[StageReport]; ok {
		t.Error("report has an exit bit")
	}
	if got, err := ParseStages([]string{"report"}); err != nil || len(got) != 1 {
		t.Errorf("ParseStages(report) = %v, %v", got, err)
	}
	if got, err := Through(StageReport); err != nil || got[len(got)-1] != StageReport {
		t.Errorf("Through(report) = %v, %v", got, err)
	}
	r := Run(Options{Stages: []string{StageLint, StageReport}}, map[string]Stage{
		StageLint:   ok(Outcome{}),
		StageReport: func() (Outcome, error) { return Outcome{}, errors.New("report could not run") },
	})
	if r.Exit != ExitOK {
		t.Errorf("a report that could not run changed the exit to %d", r.Exit)
	}
	if st := statuses(r); st[StageReport] != StatusError {
		t.Errorf("report status = %q; it still says it could not run", st[StageReport])
	}
	// The control: the same run with lint failing still fails.
	r = Run(Options{Stages: []string{StageLint, StageReport}}, map[string]Stage{
		StageLint:   ok(Outcome{New: []Finding{f(StageLint, "k", "error")}}),
		StageReport: ok(Outcome{Note: "score 80"}),
	})
	if r.Exit != ExitFailedBase|2 {
		t.Errorf("exit = %d, want %d", r.Exit, ExitFailedBase|2)
	}
}

// The report line is the score, labelled as information rather than a pass, with
// no finding counts: the stage has no findings to count.
func TestReportRendersAsALine(t *testing.T) {
	var b strings.Builder
	WriteText(&b, Result{Project: "app.mpr", Stages: []StageResult{
		{Name: StageReport, Status: StatusPassed, New: []Finding{}, Note: "score 82.5/100 (Security 71)"},
	}}, "error")
	out := b.String()
	if !strings.Contains(out, "report   INFO     score 82.5/100 (Security 71)\n") {
		t.Errorf("report line:\n%s", out)
	}
	if strings.Contains(out, "pre-existing") || strings.Contains(out, "PASSED") {
		t.Errorf("the report line counts findings or says it passed:\n%s", out)
	}
}

// A testflow has no file: the report names it by its qualified name alone. It
// is filed under one pseudo-file, so a run of the testflows scopes their
// baseline the way a run of a .test.mdl file scopes that file's.
func TestJUnitFindingsTestflowsHaveAPseudoFile(t *testing.T) {
	run, err := JUnitFindings([]byte(`<testsuites><testsuite name="testflows">
<testcase name="Sales.TF_B"><failure message="expected 3, got 2"></failure></testcase>
</testsuite></testsuites>`), "/p")
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Findings) != 1 || run.Findings[0].Document != TestflowsDocument || !run.Files[TestflowsDocument] {
		t.Errorf("%+v", run)
	}
	if !strings.Contains(run.Findings[0].Key, "Sales.TF_B") || strings.Contains(run.Findings[0].Key, "expected") {
		t.Errorf("key %q", run.Findings[0].Key)
	}
}
