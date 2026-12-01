// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#2674: `alter consumed odata service … set (MetadataUrl: …)` reads like
// the way to refresh a changed contract, but it only stores the new URL — the
// cached $metadata and the external entities stay as they were. A user who
// expected a refresh got none, and the next thing they tried (dropping the client)
// deleted every external entity. ALTER now says so, and names the statements that
// do refresh.

func alterODataClientOutput(t *testing.T, mdl string) string {
	t.Helper()
	mod := mkModule("MyModule")
	svc := &model.ConsumedODataService{
		BaseElement: model.BaseElement{ID: nextID("cos")},
		ContainerID: mod.ID,
		Name:        "Api",
		MetadataUrl: "https://old.example.com/odata/$metadata",
	}
	h := mkHierarchy(mod)
	withContainer(h, svc.ContainerID, mod.ID)
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListConsumedODataServicesFunc: func() ([]*model.ConsumedODataService, error) {
			return []*model.ConsumedODataService{svc}, nil
		},
		UpdateConsumedODataServiceFunc: func(*model.ConsumedODataService) error { return nil },
	}
	ctx, out := newMockCtx(t, withBackend(mb), withHierarchy(h))
	prog := parseMDL(t, mdl)
	assertNoError(t, alterODataClient(ctx, prog.Statements[0].(*ast.AlterODataClientStmt)))
	return out.String()
}

func TestAlterODataClient_MetadataUrlSaysItDoesNotRefresh(t *testing.T) {
	got := alterODataClientOutput(t,
		`alter consumed odata service MyModule.Api set (MetadataUrl: 'https://new.example.com/odata/$metadata');`)
	for _, want := range []string{
		"Altered OData client: MyModule.Api",
		"not re-read",
		"describe consumed odata service MyModule.Api",
		"create or modify consumed odata service MyModule.Api",
		"create or modify external entities from MyModule.Api",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

// Control: an ALTER that does not touch the contract URL prints no hint.
func TestAlterODataClient_OtherKeysPrintNoRefreshHint(t *testing.T) {
	got := alterODataClientOutput(t, `alter consumed odata service MyModule.Api set (Timeout: 120);`)
	if !strings.Contains(got, "Altered OData client: MyModule.Api") {
		t.Fatalf("alter did not report its write:\n%s", got)
	}
	if strings.Contains(got, "re-read") || strings.Contains(got, "external entities") {
		t.Errorf("a Timeout change printed the refresh hint:\n%s", got)
	}
}
