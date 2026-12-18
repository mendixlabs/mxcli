// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#3160. A nanoflow calling a JavaScript action that is excluded from
// the project passed check --references, and mx check reported CE1613 "The
// selected JavaScript action 'MyModule.JS_Ping' no longer exists." An excluded
// document is not there for the build; the reference set listed it anyway.
// The same holds for a Java action.
func TestValidate3160_CallToExcludedCodeActionIsReported(t *testing.T) {
	mod := mkModule("MyModule")
	mb := templateCallBackend()
	mb.IsConnectedFunc = func() bool { return true }
	mb.ListModulesFunc = func() ([]*model.Module, error) { return []*model.Module{mod}, nil }
	var jsExcluded, javaExcluded bool
	mb.ListJavaScriptActionsFunc = func() ([]*types.JavaScriptAction, error) {
		return []*types.JavaScriptAction{{Name: "JS_Ping", ContainerID: mod.ID, Excluded: jsExcluded}}, nil
	}
	mb.ListJavaActionsFunc = func() ([]*types.JavaAction, error) {
		return []*types.JavaAction{{Name: "JA_Ping", ContainerID: mod.ID, Excluded: javaExcluded}}, nil
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
	errs := func(call string) string {
		body := parsedFlowBody(t, "create microflow MyModule.MF ()\nbegin\n  "+call+"\nend;")
		return strings.Join(validateFlowBodyReferences(ctx, body, newScriptContext()), "\n")
	}
	jsCall := `$R = call javascript action MyModule.JS_Ping();`
	javaCall := `$R = call java action MyModule.JA_Ping();`
	// Control: live actions are not reported as excluded.
	if got := errs(jsCall) + errs(javaCall); strings.Contains(got, "excluded") {
		t.Fatalf("live actions reported as excluded: %s", got)
	}
	jsExcluded, javaExcluded = true, true
	if got := errs(jsCall); !strings.Contains(got, "MyModule.JS_Ping") || !strings.Contains(got, "excluded") {
		t.Errorf("excluded JavaScript action: got %q, want an error naming it as excluded", got)
	}
	if got := errs(javaCall); !strings.Contains(got, "MyModule.JA_Ping") || !strings.Contains(got, "excluded") {
		t.Errorf("excluded Java action: got %q, want an error naming it as excluded", got)
	}
}
