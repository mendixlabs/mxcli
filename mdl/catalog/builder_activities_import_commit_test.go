// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3281 (upstream mendixlabs/mxcli#2247): an import mapping activity
// and a REST call that applies an import mapping carry a Commit setting, but
// activities_for() left CommitType empty and WithEvents 0 for them, so a rule
// could not report an import that commits without events — the activity's
// default. A REST call without a mapping has no commit and stays empty.
func TestActivityImportMappingCommit(t *testing.T) {
	importAct := func(id, commit string) *microflows.ActionActivity {
		return loopAction(id, &microflows.ImportXmlAction{
			XmlDocumentVariable: "Json",
			ResultHandling:      &microflows.ResultHandlingMapping{Commit: commit, ResultVariable: "Sale"},
		})
	}
	mf := &microflows.Microflow{ContainerID: loopTestModule, Name: "Act_Import",
		ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{
			// Empty: nothing stored, which Mendix reads as its default.
			importAct("import-default", ""),
			importAct("import-without", "YesWithoutEvents"),
			importAct("import-with", "Yes"),
			importAct("import-no", "No"),
			loopAction("rest-with", &microflows.RestCallAction{
				ResultHandling: &microflows.ResultHandlingMapping{Commit: "Yes", ResultVariable: "Sale"},
			}),
			loopAction("rest-string", &microflows.RestCallAction{
				ResultHandling: &microflows.ResultHandlingString{VariableName: "Body"},
			}),
		}},
	}
	mf.ID = "mf-import"

	cat := buildFlowsForTest(t, []*microflows.Microflow{mf}, nil, nil)

	res, err := cat.Query(`SELECT Id, CommitType, WithEvents
		FROM activities WHERE ActivityType = 'ActionActivity'`)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	got := map[string][]any{}
	for _, r := range res.Rows {
		got[r[0].(string)] = r[1:]
	}
	want := map[string][]any{
		"import-default": {"YesWithoutEvents", int64(0)},
		"import-without": {"YesWithoutEvents", int64(0)},
		"import-with":    {"Yes", int64(1)},
		"import-no":      {"No", int64(0)},
		"rest-with":      {"Yes", int64(1)},
		"rest-string":    {"", int64(0)},
	}
	cols := []string{"CommitType", "WithEvents"}
	for id, w := range want {
		g, ok := got[id]
		if !ok {
			t.Errorf("no row for %s", id)
			continue
		}
		for i := range w {
			if g[i] != w[i] {
				t.Errorf("%s.%s = %#v, want %#v", id, cols[i], g[i], w[i])
			}
		}
	}
}
