// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// everythingGiven is a readiness input where every report that decides a
// blocking question was given and found nothing.
func everythingGiven() ReadinessInput {
	return ReadinessInput{
		Quality:       &linter.JSONReport{Consistency: &linter.ConsistencyCheck{Ran: true}},
		Release:       &ReleaseData{},
		Dependencies:  &DependencyData{VulnChecked: true, Line: "LTS", MendixVersion: "10.24.3"},
		Configuration: &ConfigurationData{},
		Security:      &SecurityData{},
		Tests:         &TestsData{HasResults: true},
		Traceability:  &TraceabilityData{},
		Annotations:   map[string]*Annotations{},
	}
}

// The verdict follows the stated rule (ako/mxcli#2427).
func TestReadinessVerdict(t *testing.T) {
	if d := ComputeReadiness(everythingGiven()); d.Verdict != VerdictReady || len(d.Blocking)+len(d.Risks) != 0 {
		t.Errorf("all clear: verdict %q, blocking %v, risks %v", d.Verdict, d.Blocking, d.Risks)
	}

	// A report that decides a blocking question and was not given is never passing.
	in := everythingGiven()
	in.Release = nil
	if d := ComputeReadiness(in); d.Verdict != VerdictIncomplete {
		t.Errorf("release not given: verdict %q, want %q", d.Verdict, VerdictIncomplete)
	}
	in = everythingGiven()
	in.Quality.Consistency = &linter.ConsistencyCheck{Ran: false, NotRun: "no mx for 11.16.1"}
	if d := ComputeReadiness(in); d.Verdict != VerdictIncomplete {
		t.Errorf("mx check did not run: verdict %q, want %q", d.Verdict, VerdictIncomplete)
	}
	// Performance and architecture decide no blocking question.
	in = everythingGiven()
	in.Architecture = &ArchitectureData{Cycles: []Cycle{{Modules: []string{"Billing", "Sales"}}}}
	if d := ComputeReadiness(in); d.Verdict != VerdictReadyRisks || len(d.Risks) != 1 {
		t.Errorf("a cycle is a risk: verdict %q, risks %v", d.Verdict, d.Risks)
	}
}

func TestReadinessBlockingItems(t *testing.T) {
	in := everythingGiven()
	in.Quality.Consistency.Errors = 3
	in.Release.Changes = []ReleaseChange{
		{Effect: EffectDestroys, Kind: "entity", Name: "Sales.Order", What: "Sales.Order is removed"},
		{Effect: EffectDestroys, Kind: "attribute", Name: "Sales.Order.Note", What: "Sales.Order.Note is removed"},
	}
	in.Dependencies.Libraries = []DepLibrary{{Group: "org.x", Name: "lib", Version: "1.0",
		Vulns: []DepVuln{{ID: "GHSA-1", Severity: "HIGH"}, {ID: "GHSA-2", Severity: "LOW"}}}}
	in.Configuration.Endpoints = []ConfigEndpoint{{Where: "Sales.Rates", Kind: "REST client base URL", Value: "http://localhost:9000", Fixed: true, Host: "localhost"},
		{Where: "Sales.Api", Kind: "REST client base URL", Value: "https://api.partner.com", Fixed: true, Host: "external"}}
	in.Security.Findings = []Finding{{ID: "demo-users", Severity: "high", Title: "Demo users are enabled"},
		{ID: "key", Severity: "high", Title: "A committed key"}}
	in.Tests.Tests = []TestInfo{{Name: "t_order", Status: "failed"}, {Name: "t_ok", Status: "passed"}}
	in.Traceability.Milestones = []TraceMilestone{{Name: "M2", Requirements: []TraceRequirement{
		{ID: "US-1", Title: "Pay", Status: StatusNotBuilt}, {ID: "US-2", Title: "Track", Status: StatusBuilt, Tests: []string{"t"}}}},
		{Name: "M3", Requirements: []TraceRequirement{{ID: "US-9", Title: "Later", Status: StatusNotBuilt}}}}
	in.Milestone = "M2"
	// Verdicts recorded on the other reports, and one sign-off here.
	in.Annotations["release"] = &Annotations{Items: map[string]Note{"release:attribute:Sales.Order.Note": {Status: "accepted", Note: "never filled"}}}
	in.Annotations["security"] = &Annotations{Items: map[string]Note{"finding:key": {Status: "fixed"}}}
	in.SignOff = &Annotations{Items: map[string]Note{"readiness:test:t_order": {Status: "signed off", Note: "known flake, ticket 12"}}}

	d := ComputeReadiness(in)
	got := map[string]string{}
	for _, b := range d.Blocking {
		got[b.Key] = b.Source
	}
	for key, src := range map[string]string{
		"builds": "quality", "release:entity:Sales.Order": "release", "vuln:GHSA-1": "dependencies",
		"endpoint:Sales.Rates": "configuration", "finding:demo-users": "security", "requirement:US-1": "traceability",
	} {
		if got[key] != src {
			t.Errorf("want blocking %s from %s; blocking: %v", key, src, got)
		}
	}
	for _, key := range []string{"release:attribute:Sales.Order.Note", "vuln:GHSA-2", "endpoint:Sales.Api", "finding:key", "test:t_order", "requirement:US-9"} {
		if _, ok := got[key]; ok {
			t.Errorf("%s is not blocking", key)
		}
	}
	accepted := map[string]string{}
	for _, a := range d.Accepted {
		accepted[a.Key] = a.Note
	}
	if accepted["release:attribute:Sales.Order.Note"] != "accepted: never filled" || accepted["test:t_order"] != "signed off: known flake, ticket 12" {
		t.Errorf("accepted items carry what accepts them: %v", accepted)
	}
	if d.Verdict != VerdictNotReady {
		t.Errorf("verdict %q, want %q", d.Verdict, VerdictNotReady)
	}

	env, _ := NewEnvelope("readiness", "App", "now", "test", d, ReadinessMethod, ReadinessLimits, nil)
	doc, err := RenderReadiness(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	var html bytes.Buffer
	_ = RenderHTML(&html, doc)
	mustContain(t, html.String(), `<a href="release.html">Release</a>`, "readiness:vuln:GHSA-1", "A penetration test", "not ready",
		// a reader with many prose decisions should not think they were not read (ako/mxcli#2451)
		"A decision written only as prose in the brain is not read as accepting anything",
		"any one makes it not ready")
}

// A link in a cell is rendered only to a report page in the same folder:
// annotation text is written by people.
func TestInlineLinksOnlyToReportPages(t *testing.T) {
	got := inline("see [Security](security.html) and [x](javascript:alert(1)) and [y](https://evil.example/a.html)")
	if !strings.Contains(got, `<a href="security.html">Security</a>`) {
		t.Errorf("a page link renders: %s", got)
	}
	if strings.Contains(got, `href="javascript`) || strings.Contains(got, `href="https`) {
		t.Errorf("only relative .html pages are linked: %s", got)
	}
}

// A report that was given its inputs but failed says "failed: <why>", not
// "not given": the evidence exists and broke, which calls for a different
// action than evidence never collected (ako/mxcli#2452).
func TestReadinessSaysFailedNotNotGiven(t *testing.T) {
	in := everythingGiven()
	in.Tests = nil
	in.Performance = nil
	in.Failed = map[string]string{"tests": "the test run failed: docker up: exit status 1"}
	d := ComputeReadiness(in)
	note := map[string]string{}
	for _, s := range d.Sources {
		note[s.Kind] = s.Note
	}
	if note["tests"] != "failed: the test run failed: docker up: exit status 1" {
		t.Errorf("tests note = %q", note["tests"])
	}
	if !strings.HasPrefix(note["performance"], "not given") {
		t.Errorf("performance was not given: %q", note["performance"])
	}

	// Given, rendered, but without test results: the report's own warning says why.
	in = everythingGiven()
	in.Tests.HasResults = false
	in.Warnings = map[string][]string{"tests": {"Test results file `out/junit.xml` does not exist: no test results were read."}}
	d = ComputeReadiness(in)
	for _, s := range d.Sources {
		if s.Kind == "tests" && (s.Assessed || !strings.Contains(s.Note, "out/junit.xml` does not exist")) {
			t.Errorf("tests source = %+v", s)
		}
	}
}

// The UI report is a risk source, never blocking (docs/11-proposals/
// PROPOSAL_report_ui.md): open contrast failures per page and mode, open layout
// defects that hide or block content, open WCAG failures beyond contrast, and
// pages that could not be measured. Warn-only layout and WCAG checks, the
// palette and the score never reach readiness.
func TestReadinessUI(t *testing.T) {
	in := everythingGiven()
	if d := ComputeReadiness(in); readinessSource(d, "ui").Assessed || readinessSource(d, "ui").Decides {
		t.Errorf("ui not given: %+v, want not assessed and not deciding", readinessSource(d, "ui"))
	}
	if d := ComputeReadiness(in); d.Verdict != VerdictReady {
		t.Errorf("ui not given: verdict %q, want %q: a running app is not needed to ship", d.Verdict, VerdictReady)
	}

	fail := func(widget string) UIContrast { return UIContrast{UIContrastText: UIContrastText{Widget: widget}} }
	home := UIPage{Name: "Shop.Home", Home: true, Status: UIPageChecked,
		UIModeResult: UIModeResult{Failed: 3, Failures: []UIContrast{fail("title"), fail("hint")}},
		Dark:         &UIModeResult{Changed: 5, Failed: 1, Failures: []UIContrast{fail("hint")}},
		Layout: &UILayout{Findings: []UILayoutFinding{
			{Check: UILayoutCut, Widget: "name"}, {Check: UILayoutSmall, Widget: "close"},
			{Check: UILayoutSpill, Widget: "price"}, {Check: UILayoutTouching, Widget: "a + b"},
		}},
		Score: &UIScoreMeasures{},
		Wcag: &UIWcag{Lang: "", FocusWalked: true, Findings: []UIWcagFinding{
			{Check: UIWcagName, Criterion: "1.1.1", Widget: "logo", Count: 1},
			{Check: UIWcagFocus, Criterion: "2.4.7", Widget: "search", Count: 1},
			{Check: UIWcagFocus, Criterion: "2.4.7", Widget: "brand", Count: 1},
			{Check: UIWcagLang, Criterion: "3.1.1", Widget: "html", Count: 1},
			{Check: UIWcagH1, Criterion: "1.3.1", Widget: "page", Count: 1},
			{Check: UIWcagFocusFaint, Criterion: "1.4.11", Widget: "toggle", Count: 1},
			{Check: UIWcagBoundary, Criterion: "1.4.11", Widget: "txtSearch", Count: 4},
		}},
	}
	menu := UIPage{Name: "Shop.Menu", Status: UIPageChecked, UIModeResult: UIModeResult{Failed: 1, Failures: []UIContrast{fail("tag")}},
		Wcag: &UIWcag{Error: "Target closed"}}
	in.UI = &UIData{Modes: []string{"light", "dark"}, Pages: []UIPage{home, menu,
		{Name: "Shop.Edit", Status: UIPageNotChecked, Reason: "needs a parameter"},
		{Name: "Shop.Cart", Status: UIPageFailed, Reason: "the page did not mount"},
	}}
	in.Annotations["ui"] = &Annotations{Items: map[string]Note{
		"contrast:Shop.Menu:tag":       {Status: "accepted", Note: "brand tag"},
		"layout:Shop.Home:small:close": {Status: "fixed"},
		"contrast-dark:Shop.Home:hint": {Status: "open"},
		"wcag:Shop.Home:lang:html":     {Status: "accepted", Note: "set per tenant"},
		"wcag:Shop.Home:focus:brand":   {Status: "fixed"},
	}}
	d := ComputeReadiness(in)
	if s := readinessSource(d, "ui"); !s.Assessed || s.Decides || d.Verdict != VerdictReadyRisks || len(d.Blocking) != 0 {
		t.Fatalf("ui: verdict %q, source %+v, blocking %v", d.Verdict, readinessSource(d, "ui"), d.Blocking)
	}
	got := map[string]string{}
	for _, r := range d.Risks {
		if r.Source == "ui" {
			got[r.Key] = r.Text
		}
	}
	want := map[string]string{
		// 3 failed, the probe listed 2: the third has no widget and is open.
		"contrast:Shop.Home":      "3 text runs below WCAG AA contrast",
		"contrast-dark:Shop.Home": "1 text run below WCAG AA contrast in dark mode",
		// cut is open; small was fixed; spill and touching are warnings only.
		"layout:Shop.Home": "1 layout defect (cut off)",
		"page:Shop.Cart":   "could not be measured: the page did not mount",
		// name and focus on search are open; lang accepted, brand fixed; the
		// heading and the faint ring are warnings only.
		"wcag:Shop.Home": "2 WCAG failures beyond contrast (no accessible name, focus not visible)",
		"wcag:Shop.Menu": "the WCAG checks could not run: Target closed",
	}
	for k, w := range want {
		if !strings.Contains(got[k], w) {
			t.Errorf("risk %s = %q, want %q", k, got[k], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("ui risks %v, want only %v", got, want)
	}
	var accepted []string
	for _, a := range d.Accepted {
		if a.Source == "ui" {
			accepted = append(accepted, a.Key+" "+a.Note)
		}
	}
	sort.Strings(accepted)
	if len(accepted) != 2 || !strings.Contains(accepted[0], "contrast:Shop.Menu:tag accepted: brand tag") || !strings.Contains(accepted[1], "wcag:Shop.Home:lang:html accepted: set per tenant") {
		t.Errorf("ui accepted = %v", accepted)
	}

	// A theme without a dark mode: the dark walk repeats light's, so its
	// failures are not counted twice.
	in.UI.Pages[0].Dark.Changed = 0
	for _, r := range ComputeReadiness(in).Risks {
		if r.Key == "contrast-dark:Shop.Home" {
			t.Errorf("dark failures counted for a theme with no dark mode")
		}
	}
}

func readinessSource(d *ReadinessData, kind string) ReadinessSource {
	for _, s := range d.Sources {
		if s.Kind == kind {
			return s
		}
	}
	return ReadinessSource{}
}

// A ui.json in the reports folder reaches readiness: the envelope is decoded
// into the UI input, not left as "not given".
func TestReadinessInputFrom_UI(t *testing.T) {
	env, err := NewEnvelope("ui", "Shop", "2026-12-04", "dev", UIData{Pages: []UIPage{
		{Name: "Shop.Cart", Status: UIPageFailed, Reason: "the page did not mount"},
	}}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	in, err := ReadinessInputFrom(map[string]*Envelope{"ui": env}, nil, map[string]*Annotations{})
	if err != nil || in.UI == nil || len(in.UI.Pages) != 1 {
		t.Fatalf("ui envelope decoded to %+v (%v)", in.UI, err)
	}
	if !contains(ReadinessKinds, "ui") {
		t.Errorf("readiness does not read ui.json from the folder: %v", ReadinessKinds)
	}
}

// ako/mxcli#2887: a strong-copyleft licence is a risk per library, unknown
// ones one risk together; a reviewed one is accepted; never blocking. A
// dependencies report collected before licences were read adds none.
func TestReadinessLicences(t *testing.T) {
	in := everythingGiven()
	in.Dependencies.LicencesRead = true
	in.Dependencies.Libraries = []DepLibrary{
		{Group: "com.itextpdf", Name: "itextpdf", Version: "5.5.13.3", Licences: []string{"AGPL-3.0"}},
		{Name: "mysql-connector-j", Version: "8.3.0", Licences: []string{"GPL-2.0"}},
		{Group: "ch.qos.logback", Name: "logback-classic", Version: "1.2.13", Licences: []string{"EPL-1.0", "LGPL-2.1"}},
		{Name: "bcprov-jdk18on", Version: "1.78"},
		{Name: "hibernate-core", Version: "5.6.15.Final"},
	}
	in.Annotations["dependencies"] = &Annotations{Items: map[string]Note{
		"licence:mysql-connector-j": {Status: "accepted", Note: "commercial licence"},
	}}
	d := ComputeReadiness(in)
	if d.Verdict != VerdictReadyRisks || len(d.Blocking) != 0 {
		t.Fatalf("licences are risks, never blocking: verdict %q, blocking %v", d.Verdict, d.Blocking)
	}
	var risks []string
	for _, r := range d.Risks {
		risks = append(risks, r.Key+" = "+r.Text)
	}
	got := strings.Join(risks, "\n")
	for _, want := range []string{
		"licence:com.itextpdf:itextpdf = com.itextpdf:itextpdf:5.5.13.3 is AGPL-3.0 (strong copyleft): review how the app is distributed and hosted",
		"licences-unknown = 2 Java librar(ies) declare no licence mxcli recognises: bcprov-jdk18on:1.78, hibernate-core:5.6.15.Final",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing risk %q in:\n%s", want, got)
		}
	}
	if len(d.Risks) != 2 {
		t.Errorf("want 2 risks (logback is weak copyleft), got:\n%s", got)
	}
	if len(d.Accepted) != 1 || d.Accepted[0].Key != "licence:mysql-connector-j" || !strings.Contains(d.Accepted[0].Note, "commercial licence") {
		t.Errorf("the reviewed licence is accepted: %+v", d.Accepted)
	}

	in.Dependencies.LicencesRead = false
	if d := ComputeReadiness(in); len(d.Risks) != 0 {
		t.Errorf("licences not read add no risk: %v", d.Risks)
	}
}
