// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/cmd/mxcli/docker"
	"github.com/mendixlabs/mxcli/cmd/mxcli/verify"
)

// The JSON is what `mxcli lint --format json` and `mxcli check --format json`
// print (recorded from a run on a scaffolded project).
const lintJSON = `{
  "violations": [
    {"ruleId": "SEC013", "severity": "warning", "message": "Security level is Off", "module": "", "document": "ProjectSecurity", "documentType": "security", "suggestion": "ALTER APP SECURITY"},
    {"ruleId": "MDL098", "severity": "error", "message": "return reads $Nope", "module": "", "document": "Sp.A", "documentType": "microflow"}
  ],
  "summary": {"total": 2, "errors": 1, "warnings": 1, "infos": 0, "hints": 0}
}`

func TestParseViolations(t *testing.T) {
	fs, err := parseViolations("lint", []byte(lintJSON))
	if err != nil || len(fs) != 2 {
		t.Fatalf("got %v, %v", fs, err)
	}
	if fs[1].Code != "MDL098" || fs[1].Severity != "error" || fs[1].Document != "Sp.A" || fs[1].Stage != "lint" || fs[1].MxStage != -1 {
		t.Errorf("finding = %+v", fs[1])
	}
	if fs[0].Key == fs[1].Key {
		t.Error("two different findings share a key")
	}
	// An empty report is an empty list, not nil: it must encode as [] for a reader.
	empty, err := parseViolations("lint", []byte(`{"violations": [], "summary": {}}`))
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("empty report = %v, %v", empty, err)
	}
	// Control: output that is not the report (a crash, a banner) is an error, never "no findings".
	if _, err := parseViolations("lint", []byte("Error: boom")); err == nil {
		t.Error("unparseable output was read as an empty report")
	}
}

func TestParseLintBaselineSummary(t *testing.T) {
	stderr := "Connected to: x\nLint baseline /p/lint.json: 2 new, 140 already known, 3 fixed\n"
	if n, ok := parseLintBaselineSummary(stderr); !ok || n != 140 {
		t.Errorf("got %d, %v, want 140", n, ok)
	}
	if n, ok := parseLintBaselineSummary("Lint baseline lint.json: 0 new, 5 already known (a scoped run: fixed findings are not counted)"); !ok || n != 5 {
		t.Errorf("scoped form: got %d, %v", n, ok)
	}
	if _, ok := parseLintBaselineSummary("nothing"); ok {
		t.Error("a missing summary line must not read as zero")
	}
}

func TestMxVersionOf(t *testing.T) {
	for in, want := range map[string]string{
		"/root/.mxcli/mxbuild/11.16.1/modeler/mx": "11.16.1",
		`C:\mx\11.12.1.5\modeler\mx.exe`:          "",
		"/usr/bin/mx":                             "",
	} {
		if in == `C:\mx\11.12.1.5\modeler\mx.exe` {
			continue // a Windows path is split on its own separator by filepath.ToSlash only on Windows
		}
		if got := verifyMxVersionOf(in); got != want {
			t.Errorf("verifyMxVersionOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// mx check warnings and deprecations are not part of the gate, and a finding's
// module is part of its document name.
func TestMxFindingsKeepsErrorsOnly(t *testing.T) {
	data := `{"serialization_version": 1,
	 "errors": [{"code": "CE0109", "message": "Undefined variable 'X'.", "locations": [{"module-name": "Sp", "document-name": "Microflow 'F'", "element-name": "End event", "element-id": "e1", "unit-id": "u1"}]}],
	 "warnings": [{"code": "CW0055", "message": "No on click", "locations": []}],
	 "deprecations": [], "total-problems": 2}`
	r, err := docker.ParseCheckJSON([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	fs := mxFindings(r)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want the error only", len(fs))
	}
	f := fs[0]
	if f.Code != "CE0109" || f.Document != "Sp.Microflow 'F'" || f.Element != "End event" || f.Unit != "u1" || f.MxStage != 2 {
		t.Errorf("finding = %+v", f)
	}
	if !strings.Contains(f.Key, "u1/e1") {
		t.Errorf("the key must carry the IDs, got %q", f.Key)
	}
}

// With nothing runnable the command still prints exactly one JSON document on
// stdout, exits 0, and reports why each stage was skipped. Flag errors exit 1
// with nothing on stdout.
func TestVerifyOutputContract(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns mxcli")
	}
	mpr := jsonPurityFixture(t)
	dir := filepath.Dir(mpr)

	r := runMainStreams(t, dir, "verify", "-p", mpr, "--stages", "check", "--format", "json")
	if r.exitCode != 0 {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", r.exitCode, r.stdout, r.stderr)
	}
	dec := json.NewDecoder(strings.NewReader(r.stdout))
	var doc struct {
		Exit   int `json:"exit"`
		Stages []struct {
			Name, Status, Note string
		} `json:"stages"`
	}
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
	}
	if dec.More() {
		t.Errorf("more than one document on stdout:\n%s", r.stdout)
	}
	if len(doc.Stages) != len(verify.AllStages) || doc.Stages[0].Name != "check" || doc.Stages[0].Status != "skipped" || doc.Stages[0].Note != "no scripts given" {
		t.Errorf("stages = %+v", doc.Stages)
	}

	for _, args := range [][]string{
		{"verify", "-p", mpr, "--stages", "sarif"},
		{"verify", "-p", mpr, "--format", "sarif"},
		{"verify", "-p", mpr, "--fail-on", "info"},
	} {
		r := runMainStreams(t, dir, args...)
		if r.exitCode != 1 || strings.TrimSpace(r.stdout) != "" {
			t.Errorf("mxcli %v: exit %d, stdout %q; want exit 1 and nothing on stdout\nstderr:\n%s", args, r.exitCode, r.stdout, r.stderr)
		}
	}
}

// The baselines have to be committed to be any use: a fresh clone, or a reaped
// cloud session, starts with none, and every run then reports every finding as
// new. So the default location must not be one the generated .gitignore hides.
func TestDefaultVerifyBaselineDirIsNotGitIgnored(t *testing.T) {
	dir := defaultVerifyBaselineDir(filepath.Join("proj", "App.mpr"))
	if got := filepath.Base(dir); got != "verify-baseline" || filepath.Base(filepath.Dir(dir)) != "proj" {
		t.Fatalf("default dir = %q", dir)
	}
	for _, line := range strings.Split(mendixGitignore, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		pattern := strings.Trim(line, "/")
		if pattern == "verify-baseline" || pattern == "*" || strings.HasPrefix(pattern, "verify") {
			t.Errorf(".gitignore pattern %q hides the default baseline directory", line)
		}
	}
}

// What `lint --format json --baseline` prints when the project's custom rules were
// not installed (recorded shape from a real run): the findings of the rules that
// did not run are "not checked", and the report names them.
const lintJSONRulesMissing = `{
  "violations": [
    {"ruleId": "SEC013", "severity": "warning", "message": "Security level is Off", "document": "ProjectSecurity", "documentType": "security"},
    {"ruleId": "MPR017", "severity": "warning", "message": "MPR017 could not run: read 5 entities but could not read their attributes", "document": "", "documentType": "", "ruleFailure": true}
  ],
  "baseline": {"path": "lint.json", "new": 1, "unchanged": 3, "fixed": 0, "notChecked": 60,
    "rulesNotRun": ["ARCH001", "CONV001", "SEC007"], "ruleFailures": ["MPR017"], "configChanged": true},
  "summary": {"total": 2, "errors": 0, "warnings": 2, "infos": 0, "hints": 0}
}`

func TestParseReportKeepsRuleFailuresOutOfTheFindings(t *testing.T) {
	fs, bl, err := parseReport("lint", []byte(lintJSONRulesMissing))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 1 || fs[0].Code != "SEC013" {
		t.Errorf("findings = %+v; a rule that could not run is not a finding about the project", fs)
	}
	if bl == nil || bl.Unchanged != 3 || bl.NotChecked != 60 {
		t.Fatalf("baseline = %+v", bl)
	}
	msg := bl.incomplete()
	for _, want := range []string{"ARCH001, CONV001, SEC007 did not run", "MPR017 could not run", "60 baseline finding(s) of those rules are not checked, not fixed", "configuration differs", "re-record"} {
		if !strings.Contains(msg, want) {
			t.Errorf("incomplete() lacks %q:\n%s", want, msg)
		}
	}
	// The control: a complete comparison says nothing, and neither does no baseline.
	_, ok, _ := parseReport("lint", []byte(`{"violations": [], "baseline": {"new": 0, "unchanged": 5, "fixed": 2}}`))
	if ok.incomplete() != "" {
		t.Errorf("a complete comparison was flagged: %q", ok.incomplete())
	}
	var none *lintBaselineJSON
	if none.incomplete() != "" {
		t.Error("no baseline must not be incomplete")
	}
}

// The advice follows the cause. A rule that is not installed needs the rules and
// config where lint runs; a rule that ran into an error (MPR017 is built in) needs
// a second attempt, and the rule's own message; only a changed config suggests
// re-recording.
func TestIncompleteAdviceMatchesTheCause(t *testing.T) {
	notRun := (&lintBaselineJSON{RulesNotRun: []string{"SEC007"}, NotChecked: 2}).incomplete()
	if !strings.Contains(notRun, "installed") || strings.Contains(notRun, "second attempt") || strings.Contains(strings.ToLower(notRun), "re-record") {
		t.Errorf("a rule that did not run:\n%s", notRun)
	}
	failed := (&lintBaselineJSON{RulesNotRun: []string{"MPR017"}, RuleFailures: []string{"MPR017"}, NotChecked: 3,
		failureMessages: map[string]string{"MPR017": "MPR017 could not run: read 35 entities but could not read their attributes"}}).incomplete()
	for _, want := range []string{"read 35 entities but could not read their attributes", "second attempt", "3 baseline finding(s) of those rules are not checked"} {
		if !strings.Contains(failed, want) {
			t.Errorf("a rule that failed lacks %q:\n%s", want, failed)
		}
	}
	for _, not := range []string{"installed", "did not run", "re-record"} {
		if strings.Contains(strings.ToLower(failed), not) {
			t.Errorf("a rule that failed must not say %q (it is built in and ran):\n%s", not, failed)
		}
	}
	cfg := (&lintBaselineJSON{ConfigChanged: true}).incomplete()
	if !strings.Contains(strings.ToLower(cfg), "re-record") || strings.Contains(cfg, "installed") || strings.Contains(cfg, "second attempt") {
		t.Errorf("a changed config:\n%s", cfg)
	}
}

// lint refuses to record a baseline while a rule cannot run (exit 2); verify says
// so, with the rule's message, instead of reporting a baseline that was not written.
func TestVerifyRefusal(t *testing.T) {
	stderr := "Connected to: x\nError: the baseline was not recorded: MPR017 could not run, so it would hold none of their findings.\n" +
		"  MPR017 could not run: read 5 entities but could not read their attributes\n" +
		"  A rule that ran into an error usually runs on a second attempt; run the command again.\n"
	got := verifyRefusal([]byte(stderr))
	for _, want := range []string{"MPR017 could not run, so it would hold none of their findings.", "read 5 entities", "second attempt"} {
		if !strings.Contains(got, want) {
			t.Errorf("refusal lacks %q: %s", want, got)
		}
	}
	if strings.Contains(got, "Connected to") || strings.Contains(got, "Error:") {
		t.Errorf("refusal carries unrelated output: %s", got)
	}
	// Unrecognised stderr falls back to its last lines, never to nothing.
	if got := verifyRefusal([]byte("boom")); got != "boom" {
		t.Errorf("fallback = %q", got)
	}
}

func TestVerifyStageSelection(t *testing.T) {
	join := func(s []string, err error) string {
		if err != nil {
			return "ERR: " + err.Error()
		}
		return strings.Join(s, ",")
	}
	cases := []struct {
		name         string
		stages       []string
		stagesSet    bool
		through      string
		apply, files bool
		want         string
	}{
		{"default without scripts", nil, false, "", false, false, "check,lint,mxcheck"},
		{"default with --apply goes through mxcheck", nil, false, "", true, true, "check,exec,lint,mxcheck"},
		{"--through exec", nil, false, "exec", true, true, "check,exec"},
		{"--through lint", nil, false, "lint", true, true, "check,exec,lint"},
		{"--stages is an explicit set", []string{"lint"}, true, "", false, false, "lint"},
		{"--stages and --through are two answers", []string{"lint"}, true, "lint", false, false, "ERR"},
		{"--apply needs scripts", nil, false, "", true, false, "ERR"},
		{"exec never runs without --apply (through)", nil, false, "exec", false, true, "ERR"},
		{"exec never runs without --apply (stages)", []string{"exec"}, true, "", false, true, "ERR"},
		{"unknown stage", nil, false, "sarif", true, true, "ERR"},
		{"--through test without --apply leaves exec out", nil, false, "test", false, false, "check,lint,mxcheck,test"},
		{"--through test with --apply", nil, false, "test", true, true, "check,exec,lint,mxcheck,test"},
		{"test is never a default", nil, false, "", true, true, "check,exec,lint,mxcheck"},
		{"--stages test alone", []string{"test"}, true, "", false, false, "test"},
		{"--through report runs everything read-only", nil, false, "report", false, false, "check,lint,mxcheck,test,build,smoke,journeys,report"},
		{"--stages report alone", []string{"report"}, true, "", false, false, "report"},
	}
	for _, c := range cases {
		got := join(verifyStageSelection(c.stages, c.stagesSet, c.through, c.apply, c.files))
		if strings.HasPrefix(c.want, "ERR") != strings.HasPrefix(got, "ERR") || (!strings.HasPrefix(c.want, "ERR") && got != c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// Bad flag combinations are usage errors: exit 1 and nothing on stdout.
func TestVerifyApplyFlagErrors(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns mxcli")
	}
	mpr := jsonPurityFixture(t)
	dir := filepath.Dir(mpr)
	for _, args := range [][]string{
		{"verify", "-p", mpr, "--apply"},
		{"verify", "-p", mpr, "--stages", "lint", "--through", "lint"},
		{"verify", "-p", mpr, "--through", "exec"},
		{"verify", "-p", mpr, "--apply", "x.mdl", "--update-baseline"},
		{"verify", "-p", mpr, "--accept-errors"},
	} {
		r := runMainStreams(t, dir, args...)
		if r.exitCode != 1 || strings.TrimSpace(r.stdout) != "" {
			t.Errorf("mxcli %v: exit %d, stdout %q; want exit 1 and nothing on stdout\nstderr:\n%s", args, r.exitCode, r.stdout, r.stderr)
		}
	}
}

// What `mxcli check a.mdl d.mdl` prints when the second file fails (recorded from a
// real run): the finding keeps the violation and the verdict, not the progress or
// the colour codes.
func TestVerifyCleanCheckText(t *testing.T) {
	raw := "Checking syntax: c.mdl\n\x1b[32m✓\x1b[0m Syntax OK (1 statements)\nConnected to: /tmp/x/Spike.mpr (Mendix 11.16.1)\n\n" +
		"Validating references against: Spike.mpr\n(Note: References to objects created within the script are skipped)\n✓ All references valid\n" +
		"Building catalog (fast mode)...\n✓ Catalog ready (0.1s)\n\nCheck passed!\n\n" +
		"Checking d.mdl against a scratch copy of the project holding what the 1 file(s) before it write (the project itself is not changed)\n" +
		"1 of 2 files failed: d.mdl\n\nWARNING: This is a vibe-coded PoC, alpha quality, use with caution.\n\n\x1b[36m(no module)\x1b[0m\n-----------\n" +
		"  \x1b[31m✗\x1b[0m return reads $Nope, which nothing in this microflow defines \x1b[2m[MDL098]\x1b[0m\n      at \x1b[2mSp.ACT_D\x1b[0m\n\n1 issues: 1 errors, 0 warnings, 0 info\n"
	got := verifyCleanCheckText(raw)
	for _, want := range []string{"1 of 2 files failed: d.mdl", "return reads $Nope", "[MDL098]", "at Sp.ACT_D", "1 issues: 1 errors"} {
		if !strings.Contains(got, want) {
			t.Errorf("cleaned text lacks %q:\n%s", want, got)
		}
	}
	for _, drop := range []string{"\x1b[", "Connected to", "Catalog ready", "Check passed", "vibe-coded"} {
		if strings.Contains(got, drop) {
			t.Errorf("cleaned text still has %q:\n%s", drop, got)
		}
	}
}

// lint reports what its already-known findings are by severity (the findings of the
// run minus the new ones), and verify carries it into its summary.
func TestKnownBySeverity(t *testing.T) {
	all := map[string]int{"error": 2, "warning": 5, "info": 60}
	fresh := map[string]int{"warning": 1}
	got := knownBySeverity(all, fresh)
	if got["error"] != 2 || got["warning"] != 4 || got["info"] != 60 {
		t.Errorf("known = %v", got)
	}
	if k := knownBySeverity(map[string]int{"info": 3}, map[string]int{"info": 3}); len(k) != 0 {
		t.Errorf("nothing known must be empty, got %v", k)
	}
	_, bl, err := parseReport("lint", []byte(`{"violations": [], "baseline": {"new": 0, "unchanged": 63, "unchangedBySeverity": {"warning": 1, "info": 62}}}`))
	if err != nil || bl.UnchangedBySeverity["warning"] != 1 || bl.UnchangedBySeverity["info"] != 62 {
		t.Errorf("parsed = %+v, %v", bl, err)
	}
}

func TestVerifyListFindings(t *testing.T) {
	fs := []verify.Finding{
		{Code: "CE0109", Document: "Sp.Microflow 'A'", Element: "End event"},
		{Code: "CE0117", Document: "Sp.Microflow 'B'"},
		{Code: "CE0001", Document: "x"}, {Code: "CE0002", Document: "y"},
	}
	got := verifyListFindings(fs, 2)
	if !strings.Contains(got, "CE0109 Sp.Microflow 'A' / End event") || !strings.Contains(got, "CE0117 Sp.Microflow 'B'") || !strings.Contains(got, "and 2 more") || strings.Contains(got, "CE0001") {
		t.Errorf("listing = %q", got)
	}
}

// A lint finding the baseline held and the change removed is "fixed" in lint's
// comparison; the stage reports it as resolved, as the mx check stage does
// (ako/mxcli#2506).
func TestLintOutcomeCarriesFixedAsResolved(t *testing.T) {
	_, bl, err := parseReport("lint", []byte(`{"violations": [], "baseline": {"new": 0, "unchanged": 451, "fixed": 1}}`))
	if err != nil {
		t.Fatal(err)
	}
	out := lintOutcome(nil, bl, 0, "")
	if out.Resolved != 1 || out.PreExisting != 451 {
		t.Errorf("outcome = resolved %d, pre-existing %d; want 1 and 451", out.Resolved, out.PreExisting)
	}
	// The control: nothing fixed reports nothing resolved.
	_, bl, _ = parseReport("lint", []byte(`{"violations": [], "baseline": {"new": 0, "unchanged": 451, "fixed": 0}}`))
	if out := lintOutcome(nil, bl, 0, ""); out.Resolved != 0 {
		t.Errorf("resolved = %d with nothing fixed", out.Resolved)
	}
}

// The stages that compare against a baseline are lint and mxcheck; a missing
// file is reported for a selected one only, and never while recording.
func TestVerifyMissingBaselines(t *testing.T) {
	dir := t.TempDir()
	stages := []string{verify.StageCheck, verify.StageLint, verify.StageMxCheck, verify.StageTest}
	got := verifyMissingBaselines(stages, dir, false)
	if len(got) != 3 || got[verify.StageLint] != filepath.Join(dir, "lint.json") || got[verify.StageMxCheck] != filepath.Join(dir, "mxcheck.json") ||
		got[verify.StageTest] != filepath.Join(dir, "test.json") {
		t.Errorf("missing = %v", got)
	}
	if got := verifyMissingBaselines(stages, dir, true); len(got) != 0 {
		t.Errorf("recording reported missing baselines: %v", got)
	}
	if got := verifyMissingBaselines([]string{verify.StageMxCheck}, dir, false); len(got) != 1 {
		t.Errorf("an unselected stage was reported: %v", got)
	}
	// The control: with the files there, nothing is missing.
	for _, n := range []string{"lint.json", "mxcheck.json", "test.json"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := verifyMissingBaselines(stages, dir, false); len(got) != 0 {
		t.Errorf("missing with both files present: %v", got)
	}
}

// The test stage runs the tests/ folder next to the project unless --tests names
// others; with none there it has nothing to do and says where it looked.
func TestVerifyTestPaths(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "App.mpr")
	if paths, note := verifyTestPaths(nil, project); len(paths) != 0 || !strings.Contains(note, filepath.Join(dir, "tests")) {
		t.Errorf("no tests/: paths %v, note %q", paths, note)
	}
	if err := os.MkdirAll(filepath.Join(dir, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if paths, note := verifyTestPaths(nil, project); len(paths) != 1 || paths[0] != filepath.Join(dir, "tests") || note != "" {
		t.Errorf("tests/ present: paths %v, note %q", paths, note)
	}
	// A named path that does not exist is not silently dropped.
	if paths, note := verifyTestPaths([]string{"nope/"}, project); len(paths) != 0 || !strings.Contains(note, "nope") {
		t.Errorf("missing --tests path: paths %v, note %q", paths, note)
	}
	// Paths are absolute, so the test files the report names are relative to nothing
	// but the project.
	paths, _ := verifyTestPaths([]string{"tests"}, project)
	if len(paths) != 1 || !filepath.IsAbs(paths[0]) {
		t.Errorf("paths %v are not absolute", paths)
	}
}

// A run of some test files says nothing about the tests in the others: their
// baseline failures are neither resolved nor dropped when the baseline is
// re-recorded.
func TestTestBaselineOutsideTheRunIsNotResolved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.json")
	fail := func(file, name string) verify.Finding {
		return verify.Finding{Stage: verify.StageTest, Code: "FAIL", Severity: "error", Document: file, Element: name,
			Key: "test\x00" + file + "\x00" + name, MxStage: -1}
	}
	other := fail("tests/Other.test.mdl", "old failure")
	if err := verify.WriteMxBaseline(path, "mxcli test", "", []verify.Finding{other}); err != nil {
		t.Fatal(err)
	}
	ran := map[string]bool{"tests/A.test.mdl": true}
	inRun := func(f verify.Finding) bool { return ran[f.Document] }

	v := &verifyRunner{}
	out, err := v.againstBaselineIn("test", path, "mxcli test", "", nil, false, inRun)
	if err != nil {
		t.Fatal(err)
	}
	if out.Resolved != 0 {
		t.Errorf("a failure in a file that did not run was resolved: %+v", out)
	}
	// The control: the same file in the run, now passing, is resolved.
	ran["tests/Other.test.mdl"] = true
	if out, _ := v.againstBaselineIn("test", path, "mxcli test", "", nil, false, inRun); out.Resolved != 1 {
		t.Errorf("a failure that passes again was not resolved: %+v", out)
	}
	delete(ran, "tests/Other.test.mdl")

	// Re-recording a run of A keeps Other's failure.
	v.update = true
	if _, err := v.againstBaselineIn("test", path, "mxcli test", "", nil, false, inRun); err != nil {
		t.Fatal(err)
	}
	b, err := verify.LoadMxBaseline(path)
	if err != nil || b == nil || len(b.Findings) != 1 || b.Findings[0].Key != other.Key {
		t.Errorf("re-recording a subset dropped the rest: %+v, %v", b, err)
	}
}

// The report stage is one line: the overall score and each category's, in the
// report's order. Recorded shape from `mxcli report --format json`.
func TestVerifyReportSummary(t *testing.T) {
	data := `{"projectName": "FieldService", "overallScore": 82.5, "accepted": 22,
	  "categories": [{"name": "Security", "score": 71}, {"name": "Quality", "score": 66.4}, {"name": "Performance", "score": 100}],
	  "violations": []}`
	got, err := verifyReportSummary([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if want := "score 82.5/100 (Security 71, Quality 66.4, Performance 100); 22 accepted"; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
	if _, err := verifyReportSummary([]byte("Error: no project")); err == nil {
		t.Error("text that is not a report was read as one")
	}
	if _, err := verifyReportSummary([]byte(`{"projectName": "x"}`)); err == nil {
		t.Error("a report without a score was read as one")
	}
}
