// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"strings"
)

// The OWASP Top 10 (2025) as this model review sees it: which categories its
// findings and lint rules fall under, and which it cannot speak to at all.
// The mapping is made when the page is rendered, from a finding's ID and a
// lint rule's ID, so a review collected before it existed is mapped too.

// owaspCategory is one OWASP Top 10 category: what this review checks for
// it, and what it leaves to another tool.
type owaspCategory struct {
	ID, Name       string
	Checks, Leaves string
}

var owaspTop10 = []owaspCategory{
	{"A01", "Broken Access Control",
		"Who can read what (access rules without an XPath constraint), client-callable flows that trust the object the page passes, guest access, the security level.",
		"Access through Java actions, OQL datasets, published services' own authentication and nanoflows; server-side request forgery."},
	{"A02", "Security Misconfiguration",
		"Security level, strict mode, test switches that default to on.",
		"Hosting: HTTP headers, TLS, CORS, and the constant values a deployment sets."},
	{"A03", "Software Supply Chain Failures", "",
		"`mxcli report dependencies` checks Marketplace modules and jars against the OSV vulnerability database."},
	{"A04", "Cryptographic Failures",
		"Constants whose committed default looks like key material or a secret.",
		"Hashing and encryption choices in Java, TLS, encryption at rest."},
	{"A05", "Injection", "",
		"Queries built from strings (Java, external database connectors) and HTML or JavaScript that renders unescaped data: code review or a dynamic scanner."},
	{"A06", "Insecure Design", "",
		"Threat modelling: a review of the design, not of the model."},
	{"A07", "Authentication Failures",
		"Password minimum length, demo users, secrets committed as constant defaults.",
		"SSO and OIDC configuration, lockout, session timeout."},
	{"A08", "Software or Data Integrity Failures", "",
		"Deserialisation in Java actions, how updates and integrations are signed."},
	{"A09", "Security Logging and Alerting Failures", "",
		"Whether security events are logged and someone is alerted."},
	{"A10", "Mishandling of Exceptional Conditions", "",
		"Error handlers that carry on or show the user internal detail."},
}

// owaspFindingPrefixes maps a finding's ID, by its prefix, to the categories
// it falls under.
var owaspFindingPrefixes = []struct {
	prefix string
	cats   []string
}{
	{"flow:", []string{"A01"}},
	{"constant-secret:", []string{"A04", "A07"}},
	{"constant-config:", []string{"A04", "A07"}},
	{"constant-testmode:", []string{"A02"}},
	{"setting:security-off", []string{"A01", "A02"}},
	{"setting:security-prototype", []string{"A01", "A02"}},
	{"setting:guest-access", []string{"A01"}},
	{"setting:strict-mode-off", []string{"A02"}},
	{"setting:demo-users", []string{"A07"}},
	{"setting:password-length", []string{"A07"}},
}

// owaspLint maps a security lint rule to its category. The rules that check
// access is not too narrow (a page a role cannot open or that renders empty
// for it: SEC010–SEC012, MPR007) are no vulnerability and map to none.
var owaspLint = map[string]string{
	"SEC001": "A01", "SEC004": "A01", "SEC006": "A01", "SEC007": "A01", "SEC008": "A01", "SEC009": "A01",
	"CONV006": "A01", "CONV007": "A01", "CONV008": "A01",
	"SEC005": "A02", "SEC013": "A02",
	"SEC002": "A07", "SEC003": "A07",
}

func owaspOfFinding(id string) []string {
	for _, p := range owaspFindingPrefixes {
		if strings.HasPrefix(id, p.prefix) {
			return p.cats
		}
	}
	return nil
}

func owaspOfRule(rule string) []string {
	if c, ok := owaspLint[rule]; ok {
		return []string{c}
	}
	return nil
}

func owaspCell(cats []string) string {
	if len(cats) == 0 {
		return "—"
	}
	return strings.Join(cats, ", ")
}

// owaspBlocks is the coverage table: per category the open findings and
// unreviewed lint findings, what this review checks, and what it leaves to
// another tool. A finding that falls under two categories counts in both.
func owaspBlocks(d SecurityData, ann *Annotations) []Block {
	open, high := map[string]int{}, map[string]int{}
	for _, f := range d.Findings {
		if n, ok := ann.Peek("finding:" + f.ID); ok && n.Status != "" && n.Status != "open" {
			continue
		}
		for _, c := range owaspOfFinding(f.ID) {
			open[c]++
			if f.Severity == "high" {
				high[c]++
			}
		}
	}
	lint := map[string]int{}
	for _, r := range d.LintRules {
		if n, ok := ann.Peek("rule:" + r.Rule); ok && n.Status != "" && n.Status != "real" && n.Status != "unreviewed" {
			continue
		}
		for _, c := range owaspOfRule(r.Rule) {
			lint[c] += r.Count - r.Accepted
		}
	}
	t := Table{Columns: []string{"Category", "Open findings", "Lint findings", "What this review checks", "Left to"}}
	for _, c := range owaspTop10 {
		checks, of, lf, cls := c.Checks, "", "", ""
		if checks == "" {
			checks, cls = "not checked", "info"
		} else {
			of, lf = fmt.Sprint(open[c.ID]), fmt.Sprint(lint[c.ID])
			switch {
			case high[c.ID] > 0:
				cls = "bad"
			case open[c.ID] > 0 || lint[c.ID] > 0:
				cls = "warn"
			default:
				cls = "ok"
			}
		}
		t.Rows = append(t.Rows, []string{c.ID + ":2025 " + c.Name, of, lf, checks, c.Leaves})
		t.Classes = append(t.Classes, []string{cls, "num", "num", "", ""})
	}
	return []Block{t}
}
