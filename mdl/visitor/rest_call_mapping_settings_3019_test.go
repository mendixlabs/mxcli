// SPDX-License-Identifier: Apache-2.0

package visitor

import "testing"

// ako/mxcli#3019: `returns mapping` takes the import mapping call's Commit and
// Parameter in the settings list, with `import from mapping`'s values.
func TestRestCallMappingSettings(t *testing.T) {
	prog, errs := Build(restCallFlow("$R = call rest service get 'https://x' (Timeout: 30, commit: no, Parameter: $Fb) returns mapping M.IMM as M.Helper"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	rc := restCallOf(t, prog)
	if rc.Result.Commit != "No" || rc.Result.Parameter != "Fb" {
		t.Errorf("Commit = %q, Parameter = %q; want No, Fb", rc.Result.Commit, rc.Result.Parameter)
	}

	// Control: left out, both stay unset (the writer's default).
	prog, errs = Build(restCallFlow("$R = call rest service get 'https://x' (Timeout: 30) returns mapping M.IMM as M.Helper"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if rc := restCallOf(t, prog); rc.Result.Commit != "" || rc.Result.Parameter != "" {
		t.Errorf("unset: Commit = %q, Parameter = %q", rc.Result.Commit, rc.Result.Parameter)
	}
}

func TestRestCallMappingSettingsRefused(t *testing.T) {
	for name, stmt := range map[string]string{
		"commit value":           "$R = call rest service get 'https://x' (Commit: Maybe) returns mapping M.IMM as M.Helper",
		"parameter not variable": "$R = call rest service get 'https://x' (Parameter: 'x') returns mapping M.IMM as M.Helper",
		"commit without mapping": "$R = call rest service get 'https://x' (Commit: No) returns String",
		"parameter on nothing":   "call rest service get 'https://x' (Parameter: $Fb) returns nothing",
	} {
		if _, errs := Build(restCallFlow(stmt)); len(errs) == 0 {
			t.Errorf("%s: %s: no error", name, stmt)
		}
	}
}
