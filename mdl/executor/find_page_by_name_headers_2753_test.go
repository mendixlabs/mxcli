// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#2753 (upstream mendixlabs/mxcli#2010): findPageByName — how ALTER
// PAGE, page styling and grants find a page — listed and decoded every page of
// the project for each statement; findSnippetByName every snippet. The header
// listing (#1850, #2160) decodes only the pages of the name asked for.

// headerBackend serves headers and counts what is decoded.
type headerBackend struct {
	*mock.MockBackend
	pageList, snippetList []string // names, one document each, in module A unless prefixed "B."
	fullListings          int
	decoded               map[model.ID]int
	excluded              map[model.ID]bool
}

func (b *headerBackend) headers(names []string, prefix string) []types.DocumentHeader {
	var out []types.DocumentHeader
	for i, n := range names {
		container := model.ID("modA")
		if len(n) > 2 && n[:2] == "B." {
			container, n = "modB", n[2:]
		}
		id := model.ID(prefix + string(rune('a'+i)))
		out = append(out, types.DocumentHeader{ID: id, ContainerID: container, Name: n, Excluded: b.excluded[id]})
	}
	return out
}
func (b *headerBackend) ListPageHeaders() ([]types.DocumentHeader, error) {
	return b.headers(b.pageList, "p"), nil
}
func (b *headerBackend) ListSnippetHeaders() ([]types.DocumentHeader, error) {
	return b.headers(b.snippetList, "s"), nil
}
func (b *headerBackend) GetSnippet(id model.ID) (*pages.Snippet, error) {
	b.decoded[id]++
	for _, h := range b.headers(b.snippetList, "s") {
		if h.ID == id {
			s := &pages.Snippet{Name: h.Name}
			s.ID, s.ContainerID = h.ID, h.ContainerID
			return s, nil
		}
	}
	return nil, nil
}

func newHeaderBackend(t *testing.T) (*ExecContext, *headerBackend) {
	b := &headerBackend{decoded: map[model.ID]int{}, excluded: map[model.ID]bool{},
		pageList:    []string{"Home", "Orders", "Orders", "B.Orders", "Other"},
		snippetList: []string{"Header", "B.Header", "Footer"},
	}
	b.MockBackend = &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListPagesFunc: func() ([]*pages.Page, error) {
			b.fullListings++
			return nil, nil
		},
		ListSnippetsFunc: func() ([]*pages.Snippet, error) {
			b.fullListings++
			return nil, nil
		},
		GetPageFunc: func(id model.ID) (*pages.Page, error) {
			b.decoded[id]++
			for _, h := range b.headers(b.pageList, "p") {
				if h.ID == id {
					p := &pages.Page{Name: h.Name}
					p.ID, p.ContainerID, p.Excluded = h.ID, h.ContainerID, h.Excluded
					return p, nil
				}
			}
			return nil, nil
		},
	}
	a, bm := mkModule("A"), mkModule("B")
	a.ID, bm.ID = "modA", "modB"
	ctx, _ := newMockCtx(t, withHierarchy(mkHierarchy(a, bm)))
	ctx.Backend = b
	return ctx, b
}

func TestFindPageByName_DecodesOnlyThePagesOfTheName_2753(t *testing.T) {
	ctx, b := newHeaderBackend(t)
	b.excluded["pb"] = true // the first A.Orders is excluded; its live twin wins (#1469)
	h, _ := getHierarchy(ctx)
	p, err := findPageByName(ctx, ast.QualifiedName{Module: "A", Name: "Orders"}, h)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "pc" {
		t.Errorf("found %s, want the live A.Orders (pc)", p.ID)
	}
	if b.fullListings != 0 {
		t.Errorf("listed every page %d time(s)", b.fullListings)
	}
	for id := range b.decoded {
		if id != "pb" && id != "pc" {
			t.Errorf("decoded %s, which is not A.Orders", id)
		}
	}
	if p, err := findPageByName(ctx, ast.QualifiedName{Module: "B", Name: "Orders"}, h); err != nil || p.ID != "pd" {
		t.Errorf("B.Orders: %v %v", p, err)
	}
	if _, err := findPageByName(ctx, ast.QualifiedName{Module: "A", Name: "Nope"}, h); err == nil {
		t.Error("a page that does not exist was found")
	}
}

func TestFindSnippetByName_DecodesOnlyTheSnippetsOfTheName_2753(t *testing.T) {
	ctx, b := newHeaderBackend(t)
	h, _ := getHierarchy(ctx)
	s, modID, err := findSnippetByName(ctx, ast.QualifiedName{Module: "B", Name: "Header"}, h)
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "sb" || modID != "modB" {
		t.Errorf("found %s in %s, want sb in modB", s.ID, modID)
	}
	if b.fullListings != 0 {
		t.Errorf("listed every snippet %d time(s)", b.fullListings)
	}
	for id := range b.decoded {
		if id != "sa" && id != "sb" {
			t.Errorf("decoded %s, which is not named Header", id)
		}
	}
	if _, _, err := findSnippetByName(ctx, ast.QualifiedName{Module: "A", Name: "Nope"}, h); err == nil {
		t.Error("a snippet that does not exist was found")
	}
}
