// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3019 (mendixlabs/mxcli#2113): a REST call's `returns mapping` has
// the import mapping's Commit (and input object) setting, the same
// Microflows$ImportMappingCall the import activity stores. MDL had no spelling
// for it, describe did not print it, and the writer stored the constant
// YesWithoutEvents — so any edit of a microflow whose Studio Pro-authored
// REST call commits No reset it to YesWithoutEvents without a message.
package executor

import (
	"strings"
	"testing"
)

func rest3019Flow(name, settings, result string) string {
	return "create or modify microflow MyFirstModule." + name +
		" ($Url: String, $Coll: MyFirstModule.ChunkCollection)\nbegin\n" +
		"  $R = call rest service get '{1}' with ({1} = $Url) (\n" + settings + "    Timeout: 30,\n  ) returns mapping " +
		result + " on error without rollback begin\n    return;\n  end error;\nend;\n"
}

func TestRestCallMappingCommitRoundTrip(t *testing.T) {
	exec, out := openPedAppFixture(t)
	src := "mdl 1;\n" + imm1681Prelude +
		rest3019Flow("MF_RestNo", "    Commit: No,\n", "MyFirstModule.IMM_NoParam as MyFirstModule.ChunkCollection") +
		rest3019Flow("MF_RestParam", "    Commit: Yes,\n    Parameter: $Coll,\n", "MyFirstModule.IMM_Embed as MyFirstModule.ChunkCollection") +
		rest3019Flow("MF_RestDefault", "", "MyFirstModule.IMM_NoParam as MyFirstModule.ChunkCollection")
	if err := agreeExec(t, exec, src); err != nil {
		t.Fatalf("exec: %v", err)
	}
	for _, tc := range []struct{ flow, commit, param, want string }{
		{"MF_RestNo", "No", "", "Commit: No,"},
		{"MF_RestParam", "Yes", "Coll", "Commit: Yes,"},
		{"MF_RestDefault", "YesWithoutEvents", "", ""},
	} {
		imc, _ := storedImportCall(t, exec, tc.flow)
		if got := afGet(imc, "Commit"); got != tc.commit {
			t.Errorf("%s: Commit = %v, want %s", tc.flow, got, tc.commit)
		}
		if got := afGet(imc, "ParameterVariableName"); got != tc.param {
			t.Errorf("%s: ParameterVariableName = %v, want %q", tc.flow, got, tc.param)
		}

		out.Reset()
		if err := afRun(t, exec, "describe microflow MyFirstModule."+tc.flow+";"); err != nil {
			t.Fatal(err)
		}
		described := out.String()
		if tc.want != "" && !strings.Contains(described, tc.want) {
			t.Fatalf("%s: describe does not print %q:\n%s", tc.flow, tc.want, described)
		}
		if tc.want == "" && strings.Contains(described, "Commit:") {
			t.Errorf("%s: describe prints the default commit:\n%s", tc.flow, described)
		}
		if tc.param != "" && !strings.Contains(described, "Parameter: $"+tc.param+",") {
			t.Errorf("%s: describe does not print the parameter:\n%s", tc.flow, described)
		}

		// The reported loss: the description, edited elsewhere, keeps the commit.
		edited := strings.Replace(described, "Timeout: 30", "Timeout: 31", 1)
		out.Reset()
		if err := agreeExec(t, exec, edited); err != nil {
			t.Fatalf("%s: re-exec of the edited description: %v", tc.flow, err)
		}
		imc, _ = storedImportCall(t, exec, tc.flow)
		if got := afGet(imc, "Commit"); got != tc.commit {
			t.Errorf("%s: editing the timeout reset Commit to %v, want %s", tc.flow, got, tc.commit)
		}
	}
}

// The settings that mxbuild refuses (CE0244 / CE0246), and the settings on a
// result that is not a mapping, are refused rather than written.
func TestRestCallMappingSettingsRefused(t *testing.T) {
	exec, _ := openPedAppFixture(t)
	if err := agreeExec(t, exec, "mdl 1;\n"+imm1681Prelude); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, src, want string }{
		{"missing parameter", rest3019Flow("MF_A", "", "MyFirstModule.IMM_Embed as MyFirstModule.ChunkCollection"), "CE0244"},
		{"unexpected parameter", rest3019Flow("MF_B", "    Parameter: $Coll,\n", "MyFirstModule.IMM_NoParam as MyFirstModule.ChunkCollection"), "CE0246"},
	} {
		err := agreeExec(t, exec, "mdl 1;\n"+tc.src)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one naming %s", tc.name, err, tc.want)
		}
	}
}
