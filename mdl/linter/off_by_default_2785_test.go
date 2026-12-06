// SPDX-License-Identifier: Apache-2.0

package linter

import (
	"context"
	"strings"
	"testing"
)

// ako/mxcli#2785: a rule can be off by default. It runs only when the lint
// config names it — enabled, or with options alone — or the caller enables it.
type offRule struct{ ranRule }

func (offRule) OffByDefault() bool { return true }

func TestOffByDefaultRuleRunsOnlyWhenAskedFor(t *testing.T) {
	run := func(cfg *Config) []string {
		l := New(NewLintContextFromDB(nil))
		l.AddRule(ranRule{id: "ON"})
		l.AddRule(offRule{ranRule{id: "OFF"}})
		if cfg != nil {
			cfg.ApplyConfig(l)
		}
		if _, err := l.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		ran, _ := l.RulesRun()
		return ran
	}
	if got := strings.Join(run(nil), ","); got != "ON" {
		t.Errorf("no config: ran %q, want ON only", got)
	}
	opts := &Config{Rules: map[string]RuleConfigYAML{"OFF": {Options: map[string]any{"x": 1}}}}
	if got := strings.Join(run(opts), ","); got != "OFF,ON" {
		t.Errorf("config with options: ran %q, want OFF,ON", got)
	}
	no := false
	disabled := &Config{Rules: map[string]RuleConfigYAML{"OFF": {Enabled: &no}}}
	if got := strings.Join(run(disabled), ","); got != "ON" {
		t.Errorf("config enabled:false: ran %q, want ON", got)
	}
}
