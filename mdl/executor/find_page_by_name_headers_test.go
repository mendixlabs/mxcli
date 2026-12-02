// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ALTER PAGE (and the other by-name page commands) found their page by listing
// every page of the project, which on the modelsdk backend decodes each one:
// a measurable share of each statement's time on a large project. A backend that lists page
// headers lets findPageByName decode only the pages of that name.

// headerBackend is a mock backend that also lists page headers, as the
// modelsdk backend does.
type headerBackend struct {
	*mock.MockBackend
	headers []types.DocumentHeader
}

func (h headerBackend) ListPageHeaders() ([]types.DocumentHeader, error) { return h.headers, nil }

// manyPages is n pages in each of two modules, plus the Portal twins in
// MyModule: an excluded one first in list order, then the live one.
func manyPages(t *testing.T, n int) (*ExecContext, *ContainerHierarchy, *int, *int) {
	t.Helper()
	mod, other := mkModule("MyModule"), mkModule("OtherModule")
	byID := map[model.ID]*pages.Page{}
	var all []*pages.Page
	add := func(p *pages.Page, id string, excluded bool) {
		p.ID, p.Excluded = model.ID(id), excluded
		byID[p.ID] = p
		all = append(all, p)
	}
	for i := 0; i < n; i++ {
		add(mkPage(mod.ID, fmt.Sprintf("Page%d", i)), fmt.Sprintf("my-%d", i), false)
		add(mkPage(other.ID, fmt.Sprintf("Page%d", i)), fmt.Sprintf("other-%d", i), false)
	}
	add(mkPage(mod.ID, "Portal"), "pg-excluded", true)
	add(mkPage(mod.ID, "Portal"), "pg-live", false)
	add(mkPage(other.ID, "Portal"), "pg-other-module", false)

	var listed, decoded int
	var headers []types.DocumentHeader
	for _, p := range all {
		headers = append(headers, types.DocumentHeader{ID: p.ID, ContainerID: p.ContainerID, Name: p.Name, Excluded: p.Excluded})
	}
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod, other}, nil },
		ListPagesFunc:   func() ([]*pages.Page, error) { listed++; return all, nil },
		GetPageFunc: func(id model.ID) (*pages.Page, error) {
			decoded++
			return byID[id], nil
		},
	}
	hb := &headerBackend{MockBackend: mb, headers: headers}
	ctx, _ := newMockCtx(t)
	ctx.Backend = hb
	return ctx, mkHierarchy(mod, other), &listed, &decoded
}

func TestFindPageByName_DecodesOnlyThePagesOfThatNameWhenHeadersAreListed(t *testing.T) {
	ctx, h, listed, decoded := manyPages(t, 300)
	pg, err := findPageByName(ctx, ast.QualifiedName{Module: "MyModule", Name: "Portal"}, h)
	if err != nil {
		t.Fatal(err)
	}
	if pg.ID != "pg-live" {
		t.Errorf("resolved %q, want the live page %q (the excluded twin comes first in list order)", pg.ID, "pg-live")
	}
	if *listed != 0 {
		t.Errorf("ListPages was called %d time(s); a backend with headers should not need it", *listed)
	}
	if *decoded > 2 {
		t.Errorf("%d pages were decoded to find one by name, want only the namesakes in that module (2)", *decoded)
	}
}

func TestFindPageByName_WithAHeaderListingStillRefusesAnUnknownPageAndSeesTheModule(t *testing.T) {
	ctx, h, _, _ := manyPages(t, 20)
	if _, err := findPageByName(ctx, ast.QualifiedName{Module: "MyModule", Name: "NoSuchPage"}, h); err == nil {
		t.Error("a page that does not exist was found")
	}
	pg, err := findPageByName(ctx, ast.QualifiedName{Module: "OtherModule", Name: "Portal"}, h)
	if err != nil {
		t.Fatal(err)
	}
	if pg.ID != "pg-other-module" {
		t.Errorf("resolved %q, want the page of OtherModule", pg.ID)
	}
	// Without a module the first live namesake wins, as before.
	pg, err = findPageByName(ctx, ast.QualifiedName{Name: "Portal"}, h)
	if err != nil {
		t.Fatal(err)
	}
	if pg.Excluded {
		t.Errorf("resolved the excluded page %q without a module", pg.ID)
	}
}
