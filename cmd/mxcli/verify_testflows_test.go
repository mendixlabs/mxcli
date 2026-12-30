// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/testrunner"
	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

func discoverReturning(tfs []testrunner.Testflow, err error) func(string) ([]testrunner.Testflow, error) {
	return func(string) ([]testrunner.Testflow, error) { return tfs, err }
}

// A project with only testflows (11.18+) has tests: the stage is not skipped
// with "no tests". An excluded testflow does not count; a project older than
// 11.18 (discovery refuses it) has none.
func TestVerifyTestPlanCountsTestflows(t *testing.T) {
	project := filepath.Join(t.TempDir(), "App.mpr") // no tests/ folder
	two := []testrunner.Testflow{{Module: "Sales", Name: "TF_A"}, {Module: "Sales", Name: "TF_B"}, {Module: "Sales", Name: "TF_Off", Excluded: true}}

	paths, n, skip := verifyTestPlan(nil, project, discoverReturning(two, nil))
	if len(paths) != 0 || n != 2 || skip != "" {
		t.Errorf("testflows only: paths %v, %d testflows, skip %q", paths, n, skip)
	}
	// Control: no testflows and no tests/ is still skipped, with the reason.
	if _, n, skip := verifyTestPlan(nil, project, discoverReturning(nil, nil)); n != 0 || !strings.Contains(skip, "tests") {
		t.Errorf("nothing to run: %d testflows, skip %q", n, skip)
	}
	if _, n, skip := verifyTestPlan(nil, project, discoverReturning(nil, errors.New("native testflows need Mendix 11.18 or later"))); n != 0 || skip == "" {
		t.Errorf("an older project: %d testflows, skip %q", n, skip)
	}
	// --tests names what to run: the testflows are not added to an explicit set.
	if err := os.MkdirAll(filepath.Join(filepath.Dir(project), "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if paths, n, _ := verifyTestPlan([]string{"tests"}, project, discoverReturning(two, nil)); len(paths) != 1 || n != 0 {
		t.Errorf("--tests: paths %v, %d testflows", paths, n)
	}
	if paths, n, _ := verifyTestPlan(nil, project, discoverReturning(two, nil)); len(paths) != 1 || n != 2 {
		t.Errorf("tests/ and testflows: paths %v, %d testflows", paths, n)
	}
}

const tfJUnit = `<testsuites><testsuite name="testflows">
<testcase name="Sales.TF_A"></testcase>
<testcase name="Sales.TF_B"><failure message="expected 3, got 2"></failure></testcase>
</testsuite></testsuites>`

const mdlJUnit = `<testsuites><testsuite name="tests">
<testcase name="order total" file="tests/Orders.test.mdl"><failure message="wrong"></failure></testcase>
</testsuite></testsuites>`

// junitFake answers `mxcli test` by writing a JUnit report at --junit.
func junitFake(calls *[]string, reports map[string]string) func(args ...string) ([]byte, []byte, error) {
	return func(args ...string) ([]byte, []byte, error) {
		*calls = append(*calls, strings.Join(args, " "))
		kind := "mdl"
		for _, a := range args {
			if a == "--testflows" {
				kind = "testflows"
			}
		}
		for i, a := range args {
			if a == "--junit" && i+1 < len(args) {
				_ = os.WriteFile(args[i+1], []byte(reports[kind]), 0o644)
			}
		}
		return nil, nil, nil
	}
}

// Both kinds run, and their failures share one baseline: a testflow is keyed by
// its qualified name, so it is the same test however its message changes.
func TestTestStageRunsTestflowsBesideTestFiles(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "App.mpr")
	var calls []string
	v := &verifyRunner{project: project, baselineDir: dir, tests: []string{filepath.Join(dir, "tests")}, testflows: 2,
		subFn: junitFake(&calls, map[string]string{"mdl": mdlJUnit, "testflows": tfJUnit})}
	if err := verify.WriteMxBaseline(filepath.Join(dir, "test.json"), "mxcli test", "", nil); err != nil {
		t.Fatal(err)
	}
	out, err := v.test()
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || !strings.Contains(calls[1], "test --testflows -p "+project) {
		t.Errorf("runs: %q", calls)
	}
	var names []string
	for _, f := range out.New {
		names = append(names, f.Element)
	}
	if strings.Join(names, ",") != "order total,Sales.TF_B" {
		t.Errorf("new failures %v", names)
	}
	if !strings.Contains(out.Note, "2 testflow(s)") || !strings.Contains(out.Note, "1 test(s)") {
		t.Errorf("note %q", out.Note)
	}

	// Recorded, the testflow failure is pre-existing on the next run, under
	// another message too.
	v.update, v.acceptErrors = true, true
	if _, err := v.test(); err != nil {
		t.Fatal(err)
	}
	v.update, v.acceptErrors = false, false
	v.subFn = junitFake(&calls, map[string]string{"mdl": mdlJUnit, "testflows": strings.Replace(tfJUnit, "expected 3, got 2", "expected 3, got 1", 1)})
	if out, err := v.test(); err != nil || len(out.New) != 0 || out.PreExisting != 2 {
		t.Errorf("after recording: %+v, %v", out, err)
	}

	// Testflows only: one run, no test files.
	calls = nil
	v.tests, v.subFn = nil, junitFake(&calls, map[string]string{"testflows": tfJUnit})
	if _, err := v.test(); err != nil || len(calls) != 1 || !strings.Contains(calls[0], "--testflows") {
		t.Errorf("testflows only: %q, %v", calls, err)
	}
}
