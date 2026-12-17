// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3150 — the authoring language was published to the writers only
// when something first resolved the default language. A page does so for its
// title; a snippet has none, so its texts before the first dynamic text (which
// resolves it) were stored as en_US in an nl_NL app. Every statement on a
// connected project now resolves it before it runs.
func TestExecute_PublishesAuthoringLanguageBeforeTheStatement_3150(t *testing.T) {
	model.SetAuthoringLanguage("")
	t.Cleanup(func() { model.SetAuthoringLanguage("") })

	e := New(&bytes.Buffer{})
	e.backend = &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		GetProjectSettingsFunc: func() (*model.ProjectSettings, error) {
			return &model.ProjectSettings{Language: &model.LanguageSettings{DefaultLanguageCode: "nl_NL"}}, nil
		},
	}
	e.cache = &executorCache{} // as CONNECT leaves it
	_ = e.Execute(&ast.HelpStmt{})
	if got := model.AuthoringLanguage(); got != "nl_NL" {
		t.Errorf("authoring language after a statement = %q, want nl_NL", got)
	}
}
