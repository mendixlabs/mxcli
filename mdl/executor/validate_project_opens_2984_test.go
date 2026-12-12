// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// A check opens the project only for a statement that needs it. Opening one is
// the expensive part of a check on a cold project: on MPR v2 it builds the unit
// index, which reads every unit. MDL-OFFLINE01 opened its own connection for
// every script to look for an offline navigation profile, and the layout-grid
// row-weight check opened the shared one to read the Mendix version, both
// before looking for the construct they check (ako/mxcli#2984). So a script
// with neither paid for two project opens.
//
// Counts, not time: validationProjectOpens is exact. The control is the code
// before the fix, which opened the project twice for each of these scripts.
func TestValidateProgramOpensTheProjectOnlyWhenAStatementNeedsIt_Issue2984(t *testing.T) {
	p := projectFixture(t)
	execAgainst(t, p, `create or replace navigation "PhoneOffline"
  home page "MyFirstModule"."Home_Web";`)

	page := func(attr string) string {
		return `create page MyFirstModule.P (title: 'P', layout: Atlas_Core.Atlas_Default, params: ( $Thing: MyFirstModule.Thing )) {
  dataview dv (datasource: $Thing) {
    textbox tb (label: 'L', attribute: ` + attr + `)
  }
}`
	}
	cases := []struct {
		name      string
		src       string
		maxOpens  int64
		offline01 bool
	}{
		// Nothing in the script reads the project.
		{"no page", "create module Zz;", 0, false},
		// The page resolves its layout through the shared connection; the
		// one-hop path gives MDL-OFFLINE01 nothing to check.
		{"one-hop path", page("Name"), 1, false},
		// Same diagnostics as before: the rule still fires, on the shared
		// connection rather than a second one.
		{"two-hop path", page("A_B/B_C/Name"), 1, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prog, errs := visitor.Build(c.src)
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs)
			}
			before := validationProjectOpens.Load()
			violations := ValidateProgram(prog, p)
			opens := validationProjectOpens.Load() - before

			reported := false
			for _, v := range violations {
				if v.RuleID == "MDL-OFFLINE01" {
					reported = true
				}
			}
			if reported != c.offline01 {
				var ids []string
				for _, v := range violations {
					ids = append(ids, v.RuleID)
				}
				t.Fatalf("MDL-OFFLINE01 reported = %v, want %v (violations: %s)",
					reported, c.offline01, strings.Join(ids, ", "))
			}
			if opens > c.maxOpens {
				t.Fatalf("check opened the project %d times, want at most %d", opens, c.maxOpens)
			}
		})
	}
}
