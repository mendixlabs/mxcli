// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"strings"
	"testing"
)

func TestOwaspOfFindingAndRule(t *testing.T) {
	for id, want := range map[string]string{
		"flow:Shop.ACT_Subscribe":            "A01",
		"constant-secret:Shop.EncryptionKey": "A04, A07",
		"constant-config:Shop.Key:Local":     "A04, A07",
		"constant-testmode:Shop.MockDataOn":  "A02",
		"setting:security-prototype":         "A01, A02",
		"setting:demo-users":                 "A07",
		"setting:password-length":            "A07",
		"setting:unknown":                    "—",
	} {
		if got := owaspCell(owaspOfFinding(id)); got != want {
			t.Errorf("finding %s = %q, want %q", id, got, want)
		}
	}
	for rule, want := range map[string]string{"SEC007": "A01", "SEC002": "A07", "SEC013": "A02", "SEC012": "—", "MPR007": "—"} {
		if got := owaspCell(owaspOfRule(rule)); got != want {
			t.Errorf("rule %s = %q, want %q", rule, got, want)
		}
	}
}

// Every finding the review can raise has a category: a new finding kind
// without one would show "—" and count nowhere.
func TestOwaspCoversEveryFindingTheReviewRaises(t *testing.T) {
	seen := map[string]bool{}
	for _, level := range []string{"CheckNothing", "CheckFormsAndMicroflows", "CheckEverything"} {
		f := securityFixture(t)
		d, err := CollectSecurity(f.cat, SecurityInput{Settings: SecuritySettings{Known: true, Level: level,
			DemoUsersEnabled: true, DemoUsers: []DemoUser{{Name: "demo_user", Roles: []string{"User"}}},
			GuestAccess: true, PasswordMinLength: 4}})
		if err != nil {
			t.Fatal(err)
		}
		for _, fd := range d.Findings {
			kind, _, _ := strings.Cut(fd.ID, ":")
			if kind == "setting" {
				kind = fd.ID
			}
			seen[kind] = true
			if owaspOfFinding(fd.ID) == nil {
				t.Errorf("finding %s has no OWASP category", fd.ID)
			}
		}
	}
	// Each kind the review raises, so a fixture change that stops raising
	// one is seen rather than passing on fewer findings.
	for _, k := range []string{"flow", "constant-secret", "constant-testmode", "setting:security-off", "setting:security-prototype",
		"setting:demo-users", "setting:guest-access", "setting:strict-mode-off", "setting:password-length"} {
		if !seen[k] {
			t.Errorf("fixture raises no %s finding (saw %v)", k, seen)
		}
	}
}

func TestRenderSecurity_OwaspCoverage(t *testing.T) {
	d := SecurityData{
		Findings: []Finding{
			{ID: "flow:Shop.ACT_A", Severity: "high", Title: "a"},
			{ID: "constant-secret:Shop.Key", Severity: "high", Title: "k"},
			{ID: "setting:password-length", Severity: "low", Title: "p"},
		},
		LintRules: []LintRule{
			{Rule: "SEC007", Severity: "error", Count: 3, Accepted: 1},
			{Rule: "SEC005", Severity: "warning", Count: 1},
			{Rule: "SEC012", Severity: "error", Count: 2},
		},
	}
	env, _ := NewEnvelope("security", "Shop", "now", "t", d, SecurityMethod, SecurityLimits, nil)
	ann := &Annotations{Items: map[string]Note{
		"finding:constant-secret:Shop.Key": {Status: "fixed"},
		"rule:SEC005":                      {Status: "intended"},
	}}
	doc, err := RenderSecurity(env, ann)
	if err != nil {
		t.Fatal(err)
	}
	var md bytes.Buffer
	_ = RenderMarkdown(&md, doc)
	s := md.String()
	mustContain(t, s,
		// The flow is open; SEC007 has 2 unaccepted findings.
		"| A01:2025 Broken Access Control | 1 | 2 |",
		// SEC005 is intended: no open lint finding.
		"| A02:2025 Security Misconfiguration | 0 | 0 |",
		// The fixed key no longer counts; the password length does.
		"| A04:2025 Cryptographic Failures | 0 | 0 |",
		"| A07:2025 Authentication Failures | 1 | 0 |",
		"| A05:2025 Injection |  |  | not checked |",
		"`mxcli report dependencies`",
		// The category is on each finding and lint rule.
		"| high | A01 | a",
		"| SEC007 | A01 | error |",
		"| SEC012 | — | error |",
	)
	if !strings.Contains(s, "OWASP Top 10") {
		t.Error("no OWASP section")
	}
}
