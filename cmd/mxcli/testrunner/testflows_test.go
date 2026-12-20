// SPDX-License-Identifier: Apache-2.0

package testrunner

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/modelsdk/mpr"
)

func TestResolveTestflows_FollowsFolderChainToModule(t *testing.T) {
	headers := []mpr.UnitHeaderRef{
		{ID: "t2", ContainerID: "f2", Name: "TF_B"},
		{ID: "t1", ContainerID: "m1", Name: "TF_A", Excluded: true},
		{ID: "t3", ContainerID: "orphan", Name: "Lost"},
	}
	modules := map[string]string{"m1": "Sales", "m2": "Billing"}
	folders := map[string]string{"f1": "m2", "f2": "f1"} // Billing/f1/f2
	got := resolveTestflows(headers, modules, folders)
	want := []Testflow{{Module: "Billing", Name: "TF_B"}, {Module: "Sales", Name: "TF_A", Excluded: true}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestResolveTestflows_CyclicChainTerminates(t *testing.T) {
	got := resolveTestflows(
		[]mpr.UnitHeaderRef{{ContainerID: "a", Name: "X"}},
		map[string]string{}, map[string]string{"a": "b", "b": "a"})
	if len(got) != 0 {
		t.Errorf("got %v for a chain that reaches no module", got)
	}
}

func TestSelectTestflows(t *testing.T) {
	all := []Testflow{
		{Module: "Billing", Name: "TF_Invoice"},
		{Module: "Sales", Name: "TF_Off", Excluded: true},
		{Module: "Sales", Name: "TF_Total"},
	}
	for _, tc := range []struct {
		name      string
		selectors []string
		want      []string
		wantErr   string
	}{
		{"none selects every included testflow", nil, []string{"Billing.TF_Invoice", "Sales.TF_Total"}, ""},
		{"qualified name, any case", []string{"sales.tf_total"}, []string{"Sales.TF_Total"}, ""},
		{"module name selects its included testflows", []string{"Sales"}, []string{"Sales.TF_Total"}, ""},
		{"duplicates collapse", []string{"Sales", "Sales.TF_Total"}, []string{"Sales.TF_Total"}, ""},
		{"unknown is refused with the list", []string{"Sales.Nope"}, nil, "Billing.TF_Invoice"},
		{"excluded by name is refused", []string{"Sales.TF_Off"}, nil, "excluded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SelectTestflows(all, tc.selectors)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
	if _, err := SelectTestflows(nil, nil); err == nil || !strings.Contains(err.Error(), "no testflows") {
		t.Errorf("empty project: err = %v", err)
	}
}

// testRunBodyMeasured is the response the 11.18.0 runtime gave for ako/TestApp's
// two testflows (asserting false and true), verbatim.
const testRunBodyMeasured = `{"events":[{"runId":"adbeb08d-6d1d-4dcc-b6bc-f9833ee1f05a","type":"runStarted"},{"caseId":"TestExample.Testflow","type":"testStarted"},{"activityId":"5653ed29-2159-4b0a-9f82-5a957793092c","caseId":"TestExample.Testflow","message":"doesnt work as expected","passed":false,"type":"assertionResult"},{"caseId":"TestExample.Testflow","durationMs":8,"message":"doesnt work as expected","status":"failed","type":"testFinished"},{"caseId":"TestExample.Testflow_2","type":"testStarted"},{"caseId":"TestExample.Testflow_2","durationMs":0,"message":null,"status":"passed","type":"testFinished"},{"runId":"adbeb08d-6d1d-4dcc-b6bc-f9833ee1f05a","type":"runFinished"}]}`

func TestParseTestRunEvents_Measured1118(t *testing.T) {
	res, err := parseTestRunEvents([]byte(testRunBodyMeasured), []string{"TestExample.Testflow", "TestExample.Testflow_2"})
	if err != nil {
		t.Fatal(err)
	}
	f, p := res.Tests[0], res.Tests[1]
	if f.Status != StatusFail || f.Message != "doesnt work as expected" || f.Duration != 8*time.Millisecond {
		t.Errorf("Testflow = %+v", f)
	}
	if p.Status != StatusPass || p.Message != "" {
		t.Errorf("Testflow_2 = %+v", p)
	}
	// The runtime reports failed assertions only, so no row may claim to know
	// how many assertions ran — "no assertions" on Testflow_2 would be false.
	if res.VacuousCount() != 0 || !p.AssertionsUncounted || strings.Contains(resultNote(p), "assertion") {
		t.Errorf("vacuous=%d uncounted=%v note=%q", res.VacuousCount(), p.AssertionsUncounted, resultNote(p))
	}
}

// A synthetic response covering the statuses the measured run did not.
const testRunBody = `{"events":[
 {"type":"runStarted","runId":"r1"},
 {"type":"testFinished","caseId":"Sales.TF_Pass","status":"passed","durationMs":12,"message":null},
 {"type":"assertionResult","caseId":"Sales.TF_Fail","passed":false,"message":"first","activityId":"a2"},
 {"type":"assertionResult","caseId":"Sales.TF_Fail","passed":false,"message":"second","activityId":"a3"},
 {"type":"testFinished","caseId":"Sales.TF_Fail","status":"failed","durationMs":7},
 {"type":"testFinished","caseId":"Sales.TF_Gone","status":"notFound","durationMs":0},
 {"type":"testFinished","caseId":"Sales.TF_Boom","status":"error","durationMs":3,"message":"NullPointerException"},
 {"type":"testFinished","caseId":"Sales.TF_New","status":"skipped","durationMs":0},
 {"type":"runFinished","runId":"r1"}]}`

func TestParseTestRunEvents(t *testing.T) {
	ids := []string{"Sales.TF_Pass", "Sales.TF_Fail", "Sales.TF_Gone", "Sales.TF_Boom", "Sales.TF_New", "Sales.TF_Silent"}
	res, err := parseTestRunEvents([]byte(testRunBody), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tests) != len(ids) {
		t.Fatalf("%d rows for %d requested cases", len(res.Tests), len(ids))
	}
	by := map[string]TestResult{}
	for _, r := range res.Tests {
		by[r.ID] = r
	}
	check := func(id string, st TestStatus, msg string) {
		t.Helper()
		r := by[id]
		if r.Status != st || !strings.Contains(r.Message, msg) {
			t.Errorf("%s = %s %q, want %s containing %q", id, r.Status, r.Message, st, msg)
		}
	}
	check("Sales.TF_Pass", StatusPass, "")
	check("Sales.TF_Fail", StatusFail, "first; second") // no testFinished message: the failed assertions'

	check("Sales.TF_Gone", StatusError, "no testflow")
	check("Sales.TF_Boom", StatusError, "NullPointerException")
	check("Sales.TF_New", StatusError, `unknown status "skipped"`)
	// A requested case the runtime never finished must not read as a pass.
	check("Sales.TF_Silent", StatusError, "did not report")

	if by["Sales.TF_Pass"].Duration != 12*time.Millisecond {
		t.Errorf("TF_Pass duration = %s", by["Sales.TF_Pass"].Duration)
	}
	if res.AllPassed() {
		t.Error("AllPassed with failures in the run")
	}
}

// Control: a run where everything passed is a pass, so the test above is not
// passing on an ERROR-everything parser.
func TestParseTestRunEvents_AllPassed(t *testing.T) {
	body := `{"events":[{"type":"testFinished","caseId":"M.T","status":"passed","durationMs":1}]}`
	res, err := parseTestRunEvents([]byte(body), []string{"M.T"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.AllPassed() {
		t.Errorf("rows %+v: want all passed", res.Tests)
	}
}

func TestParseTestRunEvents_RunFailed(t *testing.T) {
	_, err := parseTestRunEvents([]byte(`{"events":[{"type":"runFailed","message":"Another test run is still running."}]}`), []string{"M.T"})
	if err == nil || !strings.Contains(err.Error(), "Another test run") || errors.Is(err, errRuntimeStarting) {
		t.Errorf("err = %v, want a non-retryable refusal", err)
	}
	_, err = parseTestRunEvents([]byte(`{"events":[{"type":"runFailed","message":"The app is still starting up, try again later."}]}`), []string{"M.T"})
	if !errors.Is(err, errRuntimeStarting) {
		t.Errorf("err = %v, want errRuntimeStarting", err)
	}
}

func TestRunDevTests_RetriesWhileStartingUp(t *testing.T) {
	calls := 0
	call := func(_ docker.M2EEOptions, ids []string) ([]byte, error) {
		calls++
		if calls == 1 {
			return []byte(`{"events":[{"type":"runFailed","message":"The app is still starting up"}]}`), nil
		}
		return []byte(`{"events":[{"type":"testFinished","caseId":"M.T","status":"passed"}]}`), nil
	}
	res, err := runDevTests(docker.M2EEOptions{}, []string{"M.T"}, 10*time.Second, call)
	if err != nil || calls != 2 || !res.AllPassed() {
		t.Errorf("calls=%d err=%v res=%+v", calls, err, res)
	}
}

func TestRunDevTests_NotFoundNamesTheVersion(t *testing.T) {
	call := func(docker.M2EEOptions, []string) ([]byte, error) { return nil, docker.ErrDevTestsNotFound }
	_, err := runDevTests(docker.M2EEOptions{}, []string{"M.T"}, time.Second, call)
	if err == nil || !strings.Contains(err.Error(), "11.18") {
		t.Errorf("err = %v", err)
	}
}

func TestValidateTestflowOptions(t *testing.T) {
	ok := RunOptions{Local: true}
	if err := validateTestflowOptions(ok); err != nil {
		t.Errorf("plain --testflows refused: %v", err)
	}
	for name, o := range map[string]RunOptions{
		"attach":     {Local: true, Attach: true},
		"watch":      {Local: true, Watch: true},
		"legacy":     {Local: true, LegacyRunner: true},
		"reuse":      {Local: true, ReuseBuild: true},
		"files":      {Local: true, TestFiles: []string{"a.test.mdl"}},
		"assertions": {Local: true, RequireAssertions: true},
	} {
		if err := validateTestflowOptions(o); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
