// SPDX-License-Identifier: Apache-2.0

package verify

import (
	"errors"
	"path/filepath"
	"testing"
)

// Playwright's JUnit reporter names a test by its spec file (classname) and
// title, and gives no file attribute. A journey is keyed by both, never by why it
// failed, and a report with a single <testsuite> root reads too.
func TestJourneyFindings(t *testing.T) {
	run, err := JourneyFindings([]byte(`<testsuites>
<testsuite name="journeys/shift.spec.ts">
<testcase name="swap a shift" classname="journeys/shift.spec.ts"><failure message="expected 2 dialogs to be 1">trace</failure></testcase>
<testcase name="open the board" classname="journeys/shift.spec.ts"></testcase>
</testsuite></testsuites>`))
	if err != nil {
		t.Fatal(err)
	}
	if run.Ran != 2 || len(run.Findings) != 1 {
		t.Fatalf("%+v", run)
	}
	f := run.Findings[0]
	if f.Stage != StageJourneys || f.Document != "journeys/shift.spec.ts" || f.Element != "swap a shift" || f.Severity != "error" {
		t.Errorf("finding %+v", f)
	}
	other, _ := JourneyFindings([]byte(`<testsuite name="x"><testcase name="swap a shift" classname="journeys/shift.spec.ts"><failure message="another reason"/></testcase></testsuite>`))
	if len(other.Findings) != 1 || other.Findings[0].Key != f.Key {
		t.Errorf("the same journey changed key with its message: %+v", other)
	}
	if _, err := JourneyFindings([]byte("not xml")); err == nil {
		t.Error("text that is not JUnit was read")
	}
}

func TestJourneysSkippedWhenBuildDidNotPass(t *testing.T) {
	ran := false
	j := func() (Outcome, error) { ran = true; return Outcome{}, nil }
	r := Run(Options{Project: "App.mpr", Stages: []string{StageBuild, StageJourneys}}, map[string]Stage{
		StageBuild: func() (Outcome, error) { return Outcome{}, errors.New("no JDK") }, StageJourneys: j})
	if ran || statuses(r)[StageJourneys] != StatusSkipped {
		t.Errorf("journeys ran after a build that could not run: %v", statuses(r))
	}
	// A failing journey fails with smoke's bit.
	fail := Outcome{New: []Finding{{Stage: StageJourneys, Code: "FAIL", Severity: "error", Key: "j", MxStage: -1}}}
	r = Run(Options{Project: "App.mpr", Stages: []string{StageJourneys}}, map[string]Stage{StageJourneys: ok(fail)})
	if r.Exit != ExitFailedBase|64 {
		t.Errorf("exit %d", r.Exit)
	}
}

func TestJourneysBaselineKeepsTheCommand(t *testing.T) {
	p := filepath.Join(t.TempDir(), "journeys.json")
	if err := WriteMxBaseline(p, "journeys", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := SetBaselineJourneys(p, "npx playwright test", []string{"Sim.Clock=fast"}, &Database{Type: "postgresql", Name: "app", Password: "@env:PGPASS"}); err != nil {
		t.Fatal(err)
	}
	b, err := LoadMxBaseline(p)
	if err != nil || b.Command != "npx playwright test" || len(b.Constants) != 1 || b.Checker != "journeys" ||
		b.Database == nil || b.Database.Name != "app" || b.Database.Password != "@env:PGPASS" {
		t.Errorf("%+v, %v", b, err)
	}
}
