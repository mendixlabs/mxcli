// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/backend/pagemutator"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// A SNIPPETCALL that ALTER PAGE inserts or replaces, leaving out a parameter
// the insertion point's data context does not supply, passed `check` and was
// refused by exec — which rolled the whole script back (ako/mxcli#2880,
// mendixlabs/mxcli#2058). CREATE PAGE's check already asked the question; ALTER's
// scope is in the stored document, so check asks it there, with the entity
// exec builds against (alterEntityContext).
func alterSnippetCtx(t *testing.T) *ExecContext {
	t.Helper()
	mod := mkModule("MyModule")
	pg := mkPage(mod.ID, "P_Scopes")
	snp := mkSnippet(mod.ID, "SNP_Two")
	snp.Parameters = []*pages.SnippetParameter{
		{Name: "Customer", EntityName: "MyModule.Customer"},
		{Name: "Upload", EntityName: "MyModule.UploadContext"},
	}
	mb := &mock.MockBackend{
		IsConnectedFunc:  func() bool { return true },
		ListModulesFunc:  func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListFoldersFunc:  func() ([]*types.FolderInfo, error) { return nil, nil },
		ListPagesFunc:    func() ([]*pages.Page, error) { return []*pages.Page{pg}, nil },
		ListSnippetsFunc: func() ([]*pages.Snippet, error) { return []*pages.Snippet{snp}, nil },
		OpenPageForMutationFunc: func(unitID model.ID) (backend.PageMutator, error) {
			return pagemutator.New(storedScopesPage(), unitID, &countingDeps{}), nil
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
	return ctx
}

func TestAlterSnippetCallParams_2880(t *testing.T) {
	ctx := alterSnippetCtx(t)
	refused := []struct{ name, src, want string }{
		{"replace in a data view of the other entity",
			`alter page MyModule.P_Scopes { replace tbEntity with { snippetcall sc (Snippet: MyModule.SNP_Two) } }`,
			"requires parameter $Upload"},
		{"insert after, same data view",
			`alter page MyModule.P_Scopes { insert after tbEntity { snippetcall sc (Snippet: MyModule.SNP_Two) } }`,
			"requires parameter $Upload"},
		{"insert into the data view",
			`alter page MyModule.P_Scopes { insert into dvEntity { snippetcall sc (Snippet: MyModule.SNP_Two) } }`,
			"requires parameter $Upload"},
		{"outside every data container",
			`alter page MyModule.P_Scopes { replace tbTop with { snippetcall sc (Snippet: MyModule.SNP_Two) } }`,
			"requires parameter $Customer"},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			errs := checkAlterUnscoped(t, ctx, c.src)
			var all []string
			for _, e := range errs {
				all = append(all, e.Error())
			}
			joined := strings.Join(all, "\n")
			if !strings.Contains(joined, c.want) || !strings.Contains(joined, "MyModule.P_Scopes") {
				t.Fatalf("want an error naming %q on MyModule.P_Scopes, got: %v", c.want, all)
			}
		})
	}

	accepted := []struct{ name, src string }{
		{"the missing parameter passed",
			`alter page MyModule.P_Scopes { replace tbEntity with { snippetcall sc (Snippet: MyModule.SNP_Two, Params: (Upload = $Something)) } }`},
		// A flow source the project lacks resolves to no entity: unknown, so
		// check stays quiet rather than guess (it can only be quieter than exec).
		{"data view sourced by a missing flow",
			`alter page MyModule.P_Scopes { replace tbFlow with { snippetcall sc (Snippet: MyModule.SNP_Two, Params: (Upload = $Something)) } }`},
		{"a snippet the project lacks",
			`alter page MyModule.P_Scopes { replace tbEntity with { snippetcall sc (Snippet: MyModule.SNP_Missing) } }`},
	}
	for _, c := range accepted {
		t.Run(c.name, func(t *testing.T) {
			for _, e := range checkAlterUnscoped(t, ctx, c.src) {
				if strings.Contains(e.Error(), "requires parameter") {
					t.Fatalf("unexpected: %v", e)
				}
			}
		})
	}
}
