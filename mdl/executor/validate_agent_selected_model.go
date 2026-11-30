// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
)

// agentSelectedModelRule flags an agent created without a selected model
// (ako/mxcli#2031).
//
// Agent Editor 2.2+ imports an agent only with one: AgentFromModel_Validate
// requires SelectedModelID, and AgentFromModel_CreateUpdateAgent retrieves the
// deployed model where Model = SelectedModelID (measured in AgentEditorCommons
// 2.2.1 and 2.6.0; 1.1.0 does not read it). The refusal comes at startup, from
// ASU_AgentEditor, and it stops the import of every agent document, not just
// this one. An agent that names a Model is also Studio Pro's AE018 ("Model
// version is required for an agent"), so then it is an error and refuses exec
// (ako/mxcli#2289); with no Model at all it stays a warning. A create or modify
// is left to validateAgentDocumentsLeftUnset, which can see whether there is a
// stored selected model to keep (#2089).
const agentSelectedModelRule = "MDL-AGENT02"

// agentSelectedModelMissing is the rule's message, shared by the static and
// the project check. hasModel picks the error wording.
func agentSelectedModelMissing(verb string, name string, hasModel bool) string {
	msg := fmt.Sprintf("agent %s %s no SelectedModel: Agent Editor 2.2+ refuses to import it at startup "+
		"(\"Model with name  is referenced but could not be found\"), and that stops the import of every agent", name, verb)
	if hasModel {
		msg += "; Studio Pro reports AE018 \"Model version is required for an agent\""
	}
	return msg
}

// agentSelectedModelVerdict is MDL-AGENT02's severity for an agent with no
// selected model, given the project's AgentEditorCommons version ("" when
// there is no project or it records none: judged as the current releases).
// ok is false when that version has nothing to say. Measured from the
// packages' extension code and startup flows (ako/mxcli#2294):
//
//   - before 1.3: neither AE018 nor the import reads selectedModel;
//   - 1.3 to 2.1: AE018 ("Model version is required for an agent") for an
//     agent with a Model — the extension's `model && !selectedModel`;
//   - 2.2 and later: AE018, and the startup import refuses any agent without
//     one, which stops the import of every agent.
//
// Both phases ask this, so check -p, exec and the project phase agree.
func agentSelectedModelVerdict(commonsVersion string, hasModel bool) (sev linter.Severity, ok bool) {
	ae018, importReads := true, true
	if commonsVersion != "" {
		ae018 = compareVersion(commonsVersion, "1.3.0") >= 0
		importReads = compareVersion(commonsVersion, "2.2.0") >= 0
	}
	switch {
	case hasModel && ae018:
		return linter.SeverityError, true
	case importReads:
		return linter.SeverityWarning, true
	}
	return 0, false
}

// ValidateAgentSelectedModel flags a create agent with no SelectedModel: an
// error when it names a Model, a warning when it does not, as far as the
// project's Agent Editor version cares (agentSelectedModelVerdict).
// commonsVersion reports that version; it is asked only when an agent needs
// it, and nil means no project.
func ValidateAgentSelectedModel(prog *ast.Program, commonsVersion func() string) []linter.Violation {
	var out []linter.Violation
	version, asked := "", false
	for _, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateAgentStmt)
		if !ok || s.CreateOrModify || (s.SelectedModel != nil && *s.SelectedModel != "") {
			continue
		}
		if !asked && commonsVersion != nil {
			version, asked = commonsVersion(), true
		}
		sev, report := agentSelectedModelVerdict(version, s.Model != nil)
		if !report {
			continue
		}
		out = append(out, linter.Violation{
			RuleID:   agentSelectedModelRule,
			Severity: sev,
			Message:  agentSelectedModelMissing("has", s.Name.String(), s.Model != nil),
			Location: linter.Location{DocumentType: "agent", DocumentName: s.Name.String()},
			Suggestion: "Add SelectedModel: '<model id>', the id of a model the Model document's resource offers " +
				"(e.g. 'eu.anthropic.claude-sonnet-5'). With the app running, MxGenAIConnector.MxCloudDeployedModel " +
				"lists them. Agent Editor before 1.3 ignores it.",
		})
	}
	return out
}

// agentEditorCommonsVersion is the Marketplace version of the project's
// AgentEditorCommons, or "" when there is none or it records no version.
func agentEditorCommonsVersion(b interface {
	ListModules() ([]*model.Module, error)
}) string {
	if b == nil {
		return ""
	}
	modules, err := b.ListModules()
	if err != nil {
		return ""
	}
	for _, m := range modules {
		if m.Name == "AgentEditorCommons" {
			return m.AppStoreVersion
		}
	}
	return ""
}
