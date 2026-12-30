// SPDX-License-Identifier: Apache-2.0

package verify

import (
	"errors"
	"strings"
	"testing"
)

// A page is identified by what was asked for and who asked, never by what it
// said: a page that fails differently is the same failing page.
func TestPageFindingsKeyByPageAndUser(t *testing.T) {
	fs := PageFindings([]string{"/p/a", "/p/b"}, [][]string{nil, {"console error: x", "rows=0"}}, "Administrator")
	if len(fs) != 1 {
		t.Fatalf("%d findings for one failing page: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Stage != StageSmoke || f.Severity != "error" || f.Document != "/p/b" || !strings.Contains(f.Message, "console error: x") {
		t.Errorf("finding: %+v", f)
	}
	again := PageFindings([]string{"/p/b"}, [][]string{{"another reason"}}, "Administrator")
	if again[0].Key != f.Key {
		t.Errorf("the same page changed key with its message: %q vs %q", again[0].Key, f.Key)
	}
	other := PageFindings([]string{"/p/b"}, [][]string{{"console error: x"}}, "User")
	if other[0].Key == f.Key {
		t.Error("the same page seen by another role has the same key")
	}
	// No targets is the app's root, as playwright check reads it.
	if root := PageFindings(nil, [][]string{{"blank"}}, ""); len(root) != 1 || root[0].Document != "/" {
		t.Errorf("root page: %+v", root)
	}
}

// smoke has bit 64 and build 128; neither overlaps another stage or the base.
func TestBuildAndSmokeExitBits(t *testing.T) {
	seen := ExitFailedBase
	for _, s := range AllStages {
		b := stageBit[s]
		if s == StageJourneys {
			// Shares smoke's bit: both are the app in a browser, and every bit
			// is taken. The output names which stage failed.
			if b != stageBit[StageSmoke] {
				t.Errorf("journeys bit %d, smoke %d", b, stageBit[StageSmoke])
			}
			continue
		}
		if b&seen != 0 {
			t.Errorf("stage %s bit %d overlaps", s, b)
		}
		seen |= b
	}
	if stageBit[StageSmoke] != 64 || stageBit[StageBuild] != 128 {
		t.Errorf("bits: smoke %d, build %d", stageBit[StageSmoke], stageBit[StageBuild])
	}
	if seen > 255 {
		t.Errorf("exit codes reach %d, past what a process can return", seen)
	}
}

// smoke checks the app build put up: when build failed or could not run there
// is nothing to check, and saying "passed" or failing again would both mislead.
func TestSmokeSkippedWhenBuildDidNotPass(t *testing.T) {
	fail := Outcome{New: []Finding{{Stage: StageBuild, Code: "BUILD", Severity: "error", Key: "b", MxStage: -1}}}
	ran := false
	smoke := func() (Outcome, error) { ran = true; return Outcome{}, nil }
	for name, build := range map[string]Stage{
		"failed": ok(fail),
		"error":  func() (Outcome, error) { return Outcome{}, errors.New("no JDK") },
	} {
		ran = false
		r := Run(Options{Project: "App.mpr", Stages: []string{StageBuild, StageSmoke}}, map[string]Stage{StageBuild: build, StageSmoke: smoke})
		st := statuses(r)
		if ran || st[StageSmoke] != StatusSkipped {
			t.Errorf("build %s: smoke ran=%v status %s", name, ran, st[StageSmoke])
		}
	}
	// Control: a build that passed lets smoke run.
	r := Run(Options{Project: "App.mpr", Stages: []string{StageBuild, StageSmoke}}, map[string]Stage{StageBuild: ok(Outcome{}), StageSmoke: smoke})
	if !ran || statuses(r)[StageSmoke] != StatusPassed {
		t.Errorf("after a passing build smoke did not run: %v", statuses(r))
	}
	// Smoke alone checks whatever app is already running.
	ran = false
	Run(Options{Project: "App.mpr", Stages: []string{StageSmoke}}, map[string]Stage{StageSmoke: smoke})
	if !ran {
		t.Error("smoke without build did not run")
	}
}

// The report stays last, so --through report is still "everything, plus the
// score"; build and smoke come after test.
func TestBuildAndSmokeOrder(t *testing.T) {
	want := []string{StageCheck, StageExec, StageLint, StageMxCheck, StageTest, StageBuild, StageSmoke, StageJourneys, StageReport}
	if strings.Join(AllStages, ",") != strings.Join(want, ",") {
		t.Errorf("order %v", AllStages)
	}
}
