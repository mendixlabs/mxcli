// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// reportBaselineVersion is the version of verify-baseline/report.json.
const reportBaselineVersion = 1

// reportScores are the quality report's scores: what the report stage prints and
// what its baseline (report.json) records.
type reportScores struct {
	Version    int              `json:"version,omitempty"`
	Overall    float64          `json:"overallScore"`
	Categories []reportCategory `json:"categories"`
	Accepted   int              `json:"accepted"`
}

type reportCategory struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

// parseReportScores reads the scores out of `mxcli report --format json`.
func parseReportScores(data []byte) (reportScores, error) {
	var r struct {
		OverallScore *float64         `json:"overallScore"`
		Accepted     int              `json:"accepted"`
		Categories   []reportCategory `json:"categories"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return reportScores{}, err
	}
	if r.OverallScore == nil {
		return reportScores{}, fmt.Errorf("the report has no overall score")
	}
	return reportScores{Overall: *r.OverallScore, Categories: r.Categories, Accepted: r.Accepted}, nil
}

func scoreText(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// sameScore compares scores at the report's precision (one decimal).
func sameScore(a, b float64) bool { return math.Abs(a-b) < 0.05 }

// line is the report stage's one line. Against a baseline it says how the
// overall score moved and, for each category that moved, what it was; with no
// baseline, or nothing moved, it lists the scores as they are.
func (s reportScores) line(base *reportScores) string {
	was := map[string]float64{}
	moved := false
	if base != nil {
		for _, c := range base.Categories {
			was[c.Name] = c.Score
		}
		moved = !sameScore(s.Overall, base.Overall)
		for _, c := range s.Categories {
			if w, ok := was[c.Name]; ok && !sameScore(w, c.Score) {
				moved = true
			}
		}
	}
	line := "score " + scoreText(s.Overall) + "/100"
	if moved && !sameScore(s.Overall, base.Overall) {
		dir := "down"
		if s.Overall > base.Overall {
			dir = "up"
		}
		line += fmt.Sprintf(", %s %s from %s", dir, scoreText(math.Round(math.Abs(s.Overall-base.Overall)*10)/10), scoreText(base.Overall))
	}
	var cats []string
	for _, c := range s.Categories {
		t := c.Name + " " + scoreText(c.Score)
		if w, ok := was[c.Name]; ok && !sameScore(w, c.Score) {
			t += ", was " + scoreText(w)
		}
		cats = append(cats, t)
	}
	sep := ", "
	if moved {
		sep = "; " // a category's "was" carries a comma
	}
	if len(cats) > 0 {
		line += " (" + strings.Join(cats, sep) + ")"
	}
	if s.Accepted > 0 || (base != nil && base.Accepted > 0) {
		line += fmt.Sprintf("; %d accepted", s.Accepted)
		// Accepting a finding raises the score without changing the app.
		if base != nil && base.Accepted != s.Accepted {
			line += fmt.Sprintf(", was %d", base.Accepted)
		}
	}
	if base != nil && !moved && base.Accepted == s.Accepted {
		line += "; unchanged since the baseline"
	}
	return line
}

// loadReportBaseline reads report.json, or returns (nil, nil) when there is none.
func loadReportBaseline(path string) (*reportScores, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var b reportScores
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("read score baseline %s: %w", path, err)
	}
	if b.Version != reportBaselineVersion {
		return nil, fmt.Errorf("score baseline %s has version %d; this mxcli reads %d", path, b.Version, reportBaselineVersion)
	}
	return &b, nil
}

func writeReportBaseline(path string, s reportScores) error {
	s.Version = reportBaselineVersion
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
