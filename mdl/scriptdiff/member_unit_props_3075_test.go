// SPDX-License-Identifier: Apache-2.0

package scriptdiff

import (
	"strings"
	"testing"
)

// ako/mxcli#3075 (mendixlabs/mxcli#2137): a unit rendered member by member —
// project security — reported only its demo users when one changed, and
// dropped the unit's own settings change (SecurityLevel) from the report.
func TestDiffShowsProjectSettingsBesideAMemberChange(t *testing.T) {
	mpr := pedAppCopy(t)
	level := "alter app security ( SecurityLevel: PRODUCTION );\n"

	// Control: the settings change alone names the key.
	rep, err := Run(mpr, parse(t, "mdl 1;\n"+level), Options{NewBackend: fileEngine})
	if err != nil {
		t.Fatal(err)
	}
	if got := render(rep); !strings.Contains(got, "changed: SecurityLevel") {
		t.Fatalf("control: settings-only diff does not name SecurityLevel:\n%s", got)
	}

	for name, script := range map[string]string{
		"drop then alter": "mdl 1;\ndrop demo user if exists 'demo_user';\n" + level,
		"alter then drop": "mdl 1;\n" + level + "drop demo user if exists 'demo_user';\n",
	} {
		rep, err := Run(mpr, parse(t, script), Options{NewBackend: fileEngine})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := render(rep)
		if !strings.Contains(got, "demo_user") {
			t.Errorf("%s: demo user removal missing:\n%s", name, got)
		}
		if !strings.Contains(got, "changed: SecurityLevel") {
			t.Errorf("%s: SecurityLevel change missing:\n%s", name, got)
		}
		if strings.Contains(got, "changed: DemoUsers") {
			t.Errorf("%s: member list reported again as a unit path:\n%s", name, got)
		}
		if !strings.Contains(got, "Summary: 0 new, 1 modified, 1 removed") {
			t.Errorf("%s: summary does not count the unit as modified:\n%s", name, got)
		}
	}
}
