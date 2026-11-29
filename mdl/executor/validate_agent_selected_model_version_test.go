// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#2294: the syntax phase errored for every Agent Editor version, so
// check -p and exec refused a create agent on a 1.x project that the project
// phase accepted. Measured from the packages' own extension code: AE018 (an
// agent with a Model and no selectedModel) first appears in 1.3.0, and the
// startup import reads selectedModel from 2.2. With a project the syntax phase
// now gives the same verdict as the project phase; without one it is unchanged.
func TestValidateAgentSelectedModel_FollowsTheProjectsAgentEditor(t *testing.T) {
	prog := parseMDL(t, `
create agent M.WithModel (UsageType: Task, Model: M.Model);
create agent M.NoModel (UsageType: Task);
`)
	none := linter.Severity(-1)
	for _, tc := range []struct {
		version   string // "" = no project, or no version recorded
		withModel linter.Severity
		noModel   linter.Severity
	}{
		{"", linter.SeverityError, linter.SeverityWarning},      // control: unchanged without a project
		{"1.1.0", none, none},                                   // neither AE018 nor the import reads it
		{"1.2.0", none, none},                                   //
		{"1.3.0", linter.SeverityError, none},                   // AE018 only
		{"2.1.0", linter.SeverityError, none},                   //
		{"2.2.1", linter.SeverityError, linter.SeverityWarning}, // AE018 and the import refusal
		{"2.6.0", linter.SeverityError, linter.SeverityWarning}, //
	} {
		v := tc.version
		got := map[string]linter.Severity{"M.WithModel": none, "M.NoModel": none}
		for _, viol := range ValidateAgentSelectedModel(prog, func() string { return v }) {
			got[viol.Location.DocumentName] = viol.Severity
		}
		if got["M.WithModel"] != tc.withModel || got["M.NoModel"] != tc.noModel {
			t.Errorf("Agent Editor %q: with Model %v, no Model %v; want %v, %v",
				v, got["M.WithModel"], got["M.NoModel"], tc.withModel, tc.noModel)
		}
	}
}

// The project phase used one threshold, 2.2, and so stayed silent on 1.3–2.1,
// where Studio Pro reports AE018 for an agent with a Model.
func TestLeftUnset_AE018FromAgentEditor13(t *testing.T) {
	withModel := `create or modify agent M.Stored ( UsageType: Task, Model: M.Model, SystemPrompt: 'x', UserPrompt: 'y' );`
	assertLeftUnset(t, leftUnsetWarnings(t, "1.3.0", false, "mdl 1;\n"+withModel),
		"ERROR statement 1: MDL-AGENT02: agent M.Stored")
	// No Model: AE018 does not apply, and 1.3 does not read selectedModel at import.
	assertLeftUnset(t, leftUnsetWarnings(t, "1.3.0", false, "mdl 1;\n"+newAgent))
	// Before 1.3: nothing.
	assertLeftUnset(t, leftUnsetWarnings(t, "1.2.0", false, "mdl 1;\n"+withModel))
}
