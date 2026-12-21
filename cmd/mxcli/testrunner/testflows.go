// SPDX-License-Identifier: Apache-2.0

package testrunner

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/modelsdk/mpr"
)

// Native testflows (Mendix 11.18+, PROPOSAL_native_testflows.md Phase B).
//
// A testflow is a model document (Microflows$Testflow) the runtime discovers
// and runs itself through /dev/tests_run. So unlike the .test.mdl path this
// injects nothing, generates nothing and has nothing to clean up: it boots the
// app as a --local run does and asks the runtime to run the testflows.

// testflowTypeName is the testflow document's storage name.
const testflowTypeName = "Microflows$Testflow"

// Testflow is one testflow the project holds.
type Testflow struct {
	Module   string
	Name     string
	Excluded bool
}

// QualifiedName is the testflow's case id: Module.Name.
func (t Testflow) QualifiedName() string { return t.Module + "." + t.Name }

// DiscoverTestflows lists the testflows in the project, sorted by qualified
// name. It refuses a project older than 11.18, which cannot hold one.
func DiscoverTestflows(projectPath string) ([]Testflow, error) {
	r, err := mpr.Open(projectPath)
	if err != nil {
		return nil, fmt.Errorf("opening project: %w", err)
	}
	defer r.Close()

	if pv := r.ProjectVersion(); pv != nil && !pv.IsAtLeast(11, 18) {
		return nil, fmt.Errorf("native testflows need Mendix 11.18 or later; this project is %s", pv.String())
	}
	headers, err := r.ListUnitHeaders(testflowTypeName)
	if err != nil {
		return nil, fmt.Errorf("listing testflows: %w", err)
	}
	modules, err := r.ListModules()
	if err != nil {
		return nil, fmt.Errorf("listing modules: %w", err)
	}
	folders, err := r.ListFolders()
	if err != nil {
		return nil, fmt.Errorf("listing folders: %w", err)
	}

	moduleName := make(map[string]string, len(modules))
	for _, m := range modules {
		moduleName[m.ID] = m.Name
	}
	parent := make(map[string]string, len(folders))
	for _, f := range folders {
		parent[f.ID] = f.ContainerID
	}
	return resolveTestflows(headers, moduleName, parent), nil
}

// resolveTestflows names each testflow header by the module its folder chain
// ends in. A header whose chain reaches no module is dropped: it is not a
// document the runtime can address.
func resolveTestflows(headers []mpr.UnitHeaderRef, moduleName, folderParent map[string]string) []Testflow {
	var out []Testflow
	for _, h := range headers {
		c := h.ContainerID
		for i := 0; i < 64; i++ { // bounded: a malformed chain must not loop
			if _, ok := moduleName[c]; ok {
				break
			}
			p, ok := folderParent[c]
			if !ok {
				break
			}
			c = p
		}
		mod, ok := moduleName[c]
		if !ok {
			continue
		}
		out = append(out, Testflow{Module: mod, Name: h.Name, Excluded: h.Excluded})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].QualifiedName() < out[j].QualifiedName() })
	return out
}

// SelectTestflows picks the case ids to run. No selector runs every testflow
// that is not excluded. A selector is either a qualified name (Module.Testflow)
// or a module name, which selects that module's testflows. A selector that
// matches nothing, or names an excluded testflow, is refused before the boot.
func SelectTestflows(all []Testflow, selectors []string) ([]string, error) {
	var ids []string
	seen := map[string]bool{}
	add := func(t Testflow) {
		if !seen[t.QualifiedName()] {
			seen[t.QualifiedName()] = true
			ids = append(ids, t.QualifiedName())
		}
	}
	if len(selectors) == 0 {
		for _, t := range all {
			if !t.Excluded {
				add(t)
			}
		}
		if len(ids) == 0 {
			if len(all) > 0 {
				return nil, fmt.Errorf("every testflow in the project is excluded from the project")
			}
			return nil, fmt.Errorf("the project has no testflows")
		}
		return ids, nil
	}

	var unknown []string
	for _, sel := range selectors {
		matched := false
		for _, t := range all {
			switch {
			case strings.EqualFold(sel, t.QualifiedName()):
				if t.Excluded {
					return nil, fmt.Errorf("testflow %s is excluded from the project, so the runtime cannot run it", t.QualifiedName())
				}
				add(t)
				matched = true
			case !strings.Contains(sel, ".") && strings.EqualFold(sel, t.Module) && !t.Excluded:
				add(t)
				matched = true
			}
		}
		if !matched {
			unknown = append(unknown, sel)
		}
	}
	if len(unknown) > 0 {
		names := make([]string, 0, len(all))
		for _, t := range all {
			names = append(names, t.QualifiedName())
		}
		avail := "the project has no testflows"
		if len(names) > 0 {
			avail = "testflows: " + strings.Join(names, ", ")
		}
		return nil, fmt.Errorf("no testflow or module matches %s (%s)", strings.Join(unknown, ", "), avail)
	}
	return ids, nil
}

// testRunEvent is one event of a /dev/tests_run response, flat as the 11.18.0
// runtime writes it. Fields an event type does not use are absent, and
// "message" is null on a passed test.
//
// Measured on 11.18.0 (ako/TestApp): runStarted {runId}, testStarted {caseId},
// assertionResult {caseId, activityId, message, passed}, testFinished {caseId,
// durationMs, message, status}, runFinished {runId}. Only a FAILED assertion
// produces an assertionResult; a passing one produces nothing.
type testRunEvent struct {
	Type       string  `json:"type"`
	CaseID     string  `json:"caseId"`
	Status     string  `json:"status"`
	DurationMs int64   `json:"durationMs"`
	Message    *string `json:"message"`
	Passed     *bool   `json:"passed"`
	ActivityID string  `json:"activityId"`
}

func (e testRunEvent) message() string {
	if e.Message == nil {
		return ""
	}
	return *e.Message
}

// errRuntimeStarting is the runtime refusing a run because the app is still
// starting up: worth retrying, unlike every other refusal.
var errRuntimeStarting = errors.New("the app is still starting up")

// parseTestRunEvents turns a /dev/tests_run response into a suite result.
//
// Every requested case gets exactly one row: a case the runtime never
// finished is an ERROR, so a run that stops early cannot read as a pass. An
// unknown status is an ERROR carrying the raw value, since the endpoint is a
// public beta and may grow statuses. Rows carry no assertion count: the
// runtime reports failed assertions only, so a count would understate.
func parseTestRunEvents(body []byte, caseIDs []string) (*SuiteResult, error) {
	var resp struct {
		Events  []testRunEvent `json:"events"`
		Message string         `json:"message"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("unreadable /dev/tests_run response: %w", err)
	}

	result := &SuiteResult{Name: "testflows", Started: time.Now()}
	rows := make(map[string]*TestResult, len(caseIDs))
	failed := map[string][]string{}
	order := append([]string(nil), caseIDs...)
	row := func(id string) *TestResult {
		if r, ok := rows[id]; ok {
			return r
		}
		r := &TestResult{ID: id, Name: id, Status: StatusError, AssertionsUncounted: true,
			Message: "the runtime did not report a result for this testflow"}
		rows[id] = r
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
		return r
	}
	for _, id := range caseIDs {
		row(id)
	}

	for _, ev := range resp.Events {
		switch ev.Type {
		case "runFailed":
			if isStartingUp(ev.message()) {
				return nil, fmt.Errorf("%w: %s", errRuntimeStarting, ev.message())
			}
			return nil, fmt.Errorf("the runtime refused the test run: %s", ev.message())
		case "assertionResult":
			if ev.CaseID == "" || ev.Passed == nil || *ev.Passed {
				continue
			}
			row(ev.CaseID)
			failed[ev.CaseID] = append(failed[ev.CaseID], ev.message())
		case "testFinished":
			if ev.CaseID == "" {
				continue
			}
			r := row(ev.CaseID)
			r.Duration = time.Duration(ev.DurationMs) * time.Millisecond
			r.Message = ev.message()
			switch ev.Status {
			case "passed":
				r.Status = StatusPass
			case "failed":
				r.Status = StatusFail
			case "error":
				r.Status = StatusError
			case "notFound":
				r.Status = StatusError
				if r.Message == "" {
					r.Message = "the runtime has no testflow " + ev.CaseID + " (rebuild the app, or check the name)"
				}
			default:
				r.Status = StatusError
				r.Message = strings.TrimSpace(fmt.Sprintf("unknown status %q from the runtime %s", ev.Status, ev.message()))
			}
		}
	}

	for id, msgs := range failed {
		r := rows[id]
		if r.Status == StatusFail && r.Message == "" {
			r.Message = strings.Join(msgs, "; ")
		}
	}
	for _, id := range order {
		result.Tests = append(result.Tests, *rows[id])
		result.Duration += rows[id].Duration
	}
	return result, nil
}

func isStartingUp(msg string) bool {
	return strings.Contains(strings.ToLower(msg), "still starting")
}

// runDevTests asks the runtime to run the case ids, retrying while the app
// reports that it is still starting up, until the deadline.
func runDevTests(admin docker.M2EEOptions, caseIDs []string, timeout time.Duration, call func(docker.M2EEOptions, []string) ([]byte, error)) (*SuiteResult, error) {
	deadline := time.Now().Add(timeout)
	admin.Timeout = timeout
	for {
		body, err := call(admin, caseIDs)
		if err != nil && body == nil {
			if errors.Is(err, docker.ErrDevTestsNotFound) {
				return nil, fmt.Errorf("%w: native testflows need Mendix 11.18 or later in development mode", err)
			}
			return nil, err
		}
		res, perr := parseTestRunEvents(body, caseIDs)
		if perr == nil && err != nil {
			// A non-200 whose body still parsed as a run: report the HTTP error.
			return nil, err
		}
		if errors.Is(perr, errRuntimeStarting) && time.Now().Before(deadline) {
			time.Sleep(time.Second)
			continue
		}
		if perr != nil && err != nil {
			return nil, fmt.Errorf("%v: %s", err, strings.TrimSpace(string(body)))
		}
		return res, perr
	}
}

// RunTestflows boots the project on mxcli's local runtime and runs its native
// testflows through /dev/tests_run. selectors are testflow or module names;
// none runs every testflow.
func RunTestflows(opts RunOptions, selectors []string) (*SuiteResult, error) {
	w := opts.Stdout
	if w == nil {
		w = os.Stdout
	}
	if err := validateTestflowOptions(opts); err != nil {
		return nil, err
	}
	if opts.ProjectPath != "" && !filepath.IsAbs(opts.ProjectPath) {
		if abs, err := filepath.Abs(opts.ProjectPath); err == nil {
			opts.ProjectPath = abs
		}
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}

	all, err := DiscoverTestflows(opts.ProjectPath)
	if err != nil {
		return nil, err
	}
	ids, err := SelectTestflows(all, selectors)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(w, "Found %d testflow(s); running %d\n", len(all), len(ids))

	if err := checkTestPortsFree(opts); err != nil {
		return nil, err
	}
	logPath := filepath.Join(filepath.Dir(opts.ProjectPath), ".mxcli", "test-runtime.log")
	fmt.Fprintln(w, "Starting local runtime (no Docker, nothing injected)...")
	app, err := docker.StartLocalApp(localAppOptions(opts, logPath, nil, w))
	if err != nil {
		return nil, fmt.Errorf("local runtime: %w", err)
	}
	defer app.Stop()

	fmt.Fprintf(w, "Running %d testflow(s) through %s...\n", len(ids), "/dev/tests_run")
	call := docker.RunDevTests
	if opts.Verbose {
		call = func(o docker.M2EEOptions, ids []string) ([]byte, error) {
			body, err := docker.RunDevTests(o, ids)
			fmt.Fprintf(w, "--- /dev/tests_run response ---\n%s\n--- end ---\n", body)
			return body, err
		}
	}
	result, err := runDevTests(app.Runtime.AdminOptions(), ids, timeout, call)
	if err != nil {
		return nil, fmt.Errorf("%w\n  hint: the runtime log is %s", err, logPath)
	}
	PrintResults(w, result, opts.Color)
	if jerr := writeJUnit(opts, result, w); jerr != nil {
		return result, jerr
	}
	return result, nil
}

// validateTestflowOptions refuses the flags a native testflow run cannot honour.
func validateTestflowOptions(opts RunOptions) error {
	if err := validatePorts(opts); err != nil {
		return err
	}
	switch {
	case opts.Attach:
		return fmt.Errorf("--testflows cannot be combined with --attach yet: it boots its own runtime")
	case opts.Watch:
		return fmt.Errorf("--testflows cannot be combined with --watch yet")
	case opts.LegacyRunner:
		return fmt.Errorf("--testflows cannot be combined with --legacy-runner: the runtime runs testflows itself")
	case opts.ReuseBuild:
		return fmt.Errorf("--testflows cannot be combined with --reuse-build; use --skip-build to reuse the deployment")
	case opts.RequireAssertions:
		return fmt.Errorf("--require-assertions applies to .test.mdl tests, not testflows")
	case len(opts.TestFiles) > 0:
		return fmt.Errorf("--testflows takes testflow or module names, not test files")
	}
	return nil
}

// ListTestflows prints the project's testflows, one qualified name per line.
func ListTestflows(projectPath string, w io.Writer) error {
	all, err := DiscoverTestflows(projectPath)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		fmt.Fprintln(w, "The project has no testflows.")
		return nil
	}
	for _, t := range all {
		if t.Excluded {
			fmt.Fprintf(w, "%s (excluded)\n", t.QualifiedName())
			continue
		}
		fmt.Fprintln(w, t.QualifiedName())
	}
	fmt.Fprintf(w, "%d testflow(s)\n", len(all))
	return nil
}
