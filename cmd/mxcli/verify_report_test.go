// SPDX-License-Identifier: Apache-2.0

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

const reportJSON = `{"overallScore": 82.5, "accepted": 22,
  "categories": [{"name": "Security", "score": 71}, {"name": "Quality", "score": 66.4}, {"name": "Performance", "score": 100}]}`

func mustScores(t *testing.T, data string) reportScores {
	t.Helper()
	s, err := parseReportScores([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A score that fell is the finding the bootstrap skill promises: the line names
// the overall change and every category that moved, with what it was.
func TestReportLineAgainstTheBaseline(t *testing.T) {
	base := mustScores(t, reportJSON)
	now := mustScores(t, `{"overallScore": 80, "accepted": 22,
	  "categories": [{"name": "Security", "score": 67}, {"name": "Quality", "score": 66.4}, {"name": "Performance", "score": 100}]}`)
	got := now.line(&base)
	want := "score 80/100, down 2.5 from 82.5 (Security 67, was 71; Quality 66.4; Performance 100); 22 accepted"
	if got != want {
		t.Errorf("line =\n %q\nwant\n %q", got, want)
	}
	// The control: the same scores say so, and nothing reads as fallen.
	if same := base.line(&base); !strings.Contains(same, "unchanged since the baseline") || strings.Contains(same, "down") {
		t.Errorf("unchanged: %q", same)
	}
	up := mustScores(t, `{"overallScore": 84, "accepted": 22, "categories": [{"name": "Security", "score": 74}]}`)
	if l := up.line(&base); !strings.Contains(l, "up 1.5 from 82.5") || !strings.Contains(l, "Security 74, was 71") {
		t.Errorf("up: %q", l)
	}
}

// Accepting findings raises the score without changing the app, so a rise that
// came with more acceptances says so.
func TestReportLineNamesNewAcceptances(t *testing.T) {
	base := mustScores(t, reportJSON)
	now := mustScores(t, `{"overallScore": 85, "accepted": 30,
	  "categories": [{"name": "Security", "score": 71}, {"name": "Quality", "score": 66.4}, {"name": "Performance", "score": 100}]}`)
	if l := now.line(&base); !strings.Contains(l, "30 accepted, was 22") {
		t.Errorf("line: %q", l)
	}
}

func TestReportBaselineRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "report.json")
	if b, err := loadReportBaseline(p); err != nil || b != nil {
		t.Fatalf("missing baseline: %v, %v", b, err)
	}
	s := mustScores(t, reportJSON)
	if err := writeReportBaseline(p, s); err != nil {
		t.Fatal(err)
	}
	b, err := loadReportBaseline(p)
	if err != nil || b == nil || b.Overall != 82.5 || len(b.Categories) != 3 || b.Accepted != 22 {
		t.Fatalf("read back %+v, %v", b, err)
	}
	if l := s.line(b); !strings.Contains(l, "unchanged since the baseline") {
		t.Errorf("a recorded baseline compared with itself: %q", l)
	}
}
