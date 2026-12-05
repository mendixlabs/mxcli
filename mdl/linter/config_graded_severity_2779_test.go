// SPDX-License-Identifier: Apache-2.0

package linter

import (
	"context"
	"testing"
)

// gradedRule grades its own findings, as CONV017 does (ako/mxcli#2779).
type gradedRule struct{ stubRule }

func (r *gradedRule) DefaultSeverity() Severity { return SeverityInfo }
func (r *gradedRule) Check(_ *LintContext) []Violation {
	return []Violation{
		{RuleID: r.id, Severity: SeverityWarning, Message: "queries per object"},
		{RuleID: r.id, Severity: SeverityInfo, Message: "derives a value"},
	}
}

// A lint config that names the rule without a severity (to pass options, or
// to enable it) carries the rule's default, and used to overwrite every
// finding with it: the graded warning came out as info.
func TestApplyConfig_KeepsAFindingsOwnSeverityUnlessOneIsStated_2779(t *testing.T) {
	run := func(cfg *Config) []Violation {
		l := New(nil)
		l.AddRule(&gradedRule{stubRule{"CONV017"}})
		cfg.ApplyConfig(l)
		vs, err := l.Run(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return vs
	}
	enabled := true
	vs := run(&Config{Rules: map[string]RuleConfigYAML{"CONV017": {Enabled: &enabled}}})
	if len(vs) != 2 || vs[0].Severity != SeverityWarning || vs[1].Severity != SeverityInfo {
		t.Errorf("a config naming no severity flattened the findings: %+v", vs)
	}
	// Control: a stated severity still applies to every finding.
	vs = run(&Config{Rules: map[string]RuleConfigYAML{"CONV017": {Severity: "error"}}})
	for _, v := range vs {
		if v.Severity != SeverityError {
			t.Errorf("a stated severity was not applied: %+v", v)
		}
	}
}
