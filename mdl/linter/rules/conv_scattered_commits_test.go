// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#2785: an entry point whose call tree commits the same entity in
// more than one microflow. Off by default, info, with excludes for logging
// and staging that commit as they go.
func TestScatteredCommits(t *testing.T) {
	cat, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	db := cat.CatalogDB()
	for _, q := range []string{
		`INSERT INTO microflows_data (Id, Name, QualifiedName, ModuleName, MicroflowType) VALUES
		 ('1', 'ACT_Save',       'S.ACT_Save',       'S', 'MICROFLOW'),
		 ('2', 'SUB_SaveOrder',  'S.SUB_SaveOrder',  'S', 'MICROFLOW'),
		 ('3', 'SUB_SaveLines',  'S.SUB_SaveLines',  'S', 'MICROFLOW'),
		 ('4', 'Nightly',        'S.Nightly',        'S', 'MICROFLOW'),
		 ('5', 'SUB_Helper',     'S.SUB_Helper',     'S', 'MICROFLOW'),
		 ('6', 'ACT_Once',       'S.ACT_Once',       'S', 'MICROFLOW')`,
		`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ModuleName) VALUES
		 ('MICROFLOW', '', 'S.ACT_Save',      'ENTITY',    '', 'S.Order',         'commit',   'S'),
		 ('MICROFLOW', '', 'S.ACT_Save',      'MICROFLOW', '', 'S.SUB_SaveOrder', 'call',     'S'),
		 ('MICROFLOW', '', 'S.ACT_Save',      'MICROFLOW', '', 'S.SUB_SaveLines', 'call',     'S'),
		 ('MICROFLOW', '', 'S.SUB_SaveOrder', 'ENTITY',    '', 'S.Order',         'commit',   'S'),
		 ('MICROFLOW', '', 'S.SUB_SaveOrder', 'ENTITY',    '', 'Log.Entry',       'commit',   'S'),
		 ('MICROFLOW', '', 'S.SUB_SaveLines', 'ENTITY',    '', 'S.Line',          'commit',   'S'),
		 ('MICROFLOW', '', 'S.SUB_SaveLines', 'ENTITY',    '', 'Log.Entry',       'commit',   'S'),
		 ('SCHEDULED_EVENT', '', 'S.SE_Nightly', 'MICROFLOW', '', 'S.Nightly',    'schedule', 'S'),
		 ('MICROFLOW', '', 'S.Nightly',       'MICROFLOW', '', 'S.SUB_SaveLines', 'call',     'S'),
		 ('MICROFLOW', '', 'S.Nightly',       'ENTITY',    '', 'S.Line',          'commit',   'S'),
		 ('MICROFLOW', '', 'S.SUB_Helper',    'MICROFLOW', '', 'S.SUB_SaveOrder', 'call',     'S'),
		 ('MICROFLOW', '', 'S.SUB_Helper',    'ENTITY',    '', 'S.Order',         'commit',   'S'),
		 ('MICROFLOW', '', 'S.ACT_Once',      'ENTITY',    '', 'S.Order',         'commit',   'S')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	run := func(opts map[string]any) []string {
		r := NewScatteredCommitsRule()
		if opts != nil {
			r.Configure(opts)
		}
		var out []string
		for _, v := range r.Check(linter.NewLintContextFromDB(db)) {
			if v.RuleID != "CONV025" || v.Severity != linter.SeverityInfo {
				t.Errorf("%s/%v", v.RuleID, v.Severity)
			}
			out = append(out, v.Message)
		}
		return out
	}

	got := strings.Join(run(nil), "\n")
	for _, want := range []string{
		"'S.ACT_Save' (an ACT_ microflow) commits Log.Entry in 2 microflows of its call tree: S.SUB_SaveLines, S.SUB_SaveOrder.",
		"'S.ACT_Save' (an ACT_ microflow) commits S.Order in 2 microflows of its call tree: S.ACT_Save, S.SUB_SaveOrder.",
		"'S.Nightly' (run by a scheduled event) commits S.Line in 2 microflows of its call tree: S.Nightly, S.SUB_SaveLines.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// Not an entry point (S.SUB_Helper), one place only (S.ACT_Once).
	for _, not := range []string{"S.SUB_Helper'", "S.ACT_Once"} {
		if strings.Contains(got, not) {
			t.Errorf("unexpected finding for %s:\n%s", not, got)
		}
	}
	if n := len(run(nil)); n != 3 {
		t.Errorf("want 3 findings, got %d:\n%s", n, got)
	}

	// Excludes: the log module, and an entity.
	got = strings.Join(run(map[string]any{"exclude_modules": []any{"Log"}, "exclude_entities": "S.Line"}), "\n")
	if strings.Contains(got, "Log.Entry") || strings.Contains(got, "S.Line") || !strings.Contains(got, "S.Order") {
		t.Errorf("excludes not applied:\n%s", got)
	}
}

func TestScatteredCommits_OffByDefault(t *testing.T) {
	if !NewScatteredCommitsRule().OffByDefault() {
		t.Error("CONV025 should be off by default")
	}
	if NewScatteredCommitsRule().RequiredCatalogMode() != linter.CatalogFull {
		t.Error("CONV025 reads refs: CatalogFull")
	}
}
