// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#2677: "A page that opens itself … cannot be created after a `drop
// page`: Error: failed to build page: failed to build widget: failed to resolve
// page: page not found: M.Driver". The page is built before it is created, and
// its show page action looked itself up among the stored pages. Measured on
// dae7f09: a plain `create page` of such a page fails the same way, with no drop
// at all; only a rewrite in place worked, because the old page was still listed.
const pageShowsItself2677 = `create or modify page M.Driver (Title: 'Driver', Layout: M.Default) {
  actionbutton btnPeer (Caption: 'Peer', action: show page M.Driver)
}`

func runPageShowsItself(t *testing.T, stored []*pages.Page) (created, updated *pages.Page) {
	t.Helper()
	return runPageShowsItselfIn(t, mkModule("M"), stored)
}

// After `drop page M.Driver` (or before it ever existed) no page of that name
// is stored: the page must still resolve its own name.
func TestPageThatShowsItselfCanBeCreated_2677(t *testing.T) {
	created, _ := runPageShowsItself(t, nil)
	if created == nil {
		t.Fatal("page not created")
	}
	if created.Name != "Driver" || created.ID == "" {
		t.Errorf("created = %q (%q)", created.Name, created.ID)
	}
}

// Control: the in-place rewrite, which worked before, keeps the stored ID.
func TestPageThatShowsItselfRewriteInPlace_2677(t *testing.T) {
	mod := mkModule("M")
	old := &pages.Page{BaseElement: model.BaseElement{ID: nextID("page"), TypeName: "Forms$Page"},
		ContainerID: mod.ID, Name: "Driver"}
	_, updated := runPageShowsItselfIn(t, mod, []*pages.Page{old})
	if updated == nil || updated.ID != old.ID {
		t.Fatalf("updated = %+v, want the stored page %q rewritten", updated, old.ID)
	}
}

func runPageShowsItselfIn(t *testing.T, mod *model.Module, stored []*pages.Page) (created, updated *pages.Page) {
	t.Helper()
	h := mkHierarchy(mod)
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListPagesFunc:   func() ([]*pages.Page, error) { return stored, nil },
		ListLayoutsFunc: func() ([]*pages.Layout, error) {
			return []*pages.Layout{{BaseElement: model.BaseElement{ID: nextID("layout")}, ContainerID: mod.ID, Name: "Default"}}, nil
		},
		CreatePageFunc: func(p *pages.Page) error { created = p; return nil },
		UpdatePageFunc: func(p *pages.Page) error { updated = p; return nil },
		ProjectVersionFunc: func() *types.ProjectVersion {
			return &types.ProjectVersion{MajorVersion: 11, MinorVersion: 14, ProductVersion: "11.14.0"}
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
	prog, errs := visitor.Build(pageShowsItself2677)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	assertNoError(t, execCreatePageV3(ctx, prog.Statements[0].(*ast.CreatePageStmtV3)))
	return created, updated
}

// The same page in the script that #2677 reports: created, dropped, created
// again. Each create's reference to itself resolves in that statement, so
// neither the project-aware check nor MDL-PAGE01 may call it a forward
// reference. Before the fix --references refused it: "statement 1: page
// M.Driver references page M.Driver before it is created".
const pageShowsItselfDropCreate2677 = `create page M.Driver (title: 'Driver', layout: Atlas_Core.Atlas_Default) {
  actionbutton btnPeer (caption: 'Peer', action: show page M.Driver)
}
drop page M.Driver;
create page M.Driver (title: 'Driver', layout: Atlas_Core.Atlas_Default) {
  actionbutton btnPeer (caption: 'Peer', action: show page M.Driver)
}`

func TestValidateSelfPageRefIsNotForward_2677(t *testing.T) {
	prog, errs := visitor.Build(pageShowsItselfDropCreate2677)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	if got := validateForwardPageRefs(forwardRefCtx(t), prog); len(got) != 0 {
		t.Errorf("--references: %v", got)
	}
	if got := ValidateScriptPageOrder(prog); len(got) != 0 {
		t.Errorf("MDL-PAGE01: %+v", got)
	}
}

// Control: a reference to ANOTHER page created later is still reported.
func TestValidateForwardRefToOtherPageStillReported_2677(t *testing.T) {
	prog, errs := visitor.Build(`create page M.Driver (title: 'Driver', layout: Atlas_Core.Atlas_Default) {
  actionbutton btnTeam (caption: 'Team', action: show page M.Team)
}
create page M.Team (title: 'Team', layout: Atlas_Core.Atlas_Default) {
  actionbutton btnDriver (caption: 'Driver', action: show page M.Driver)
}`)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	if got := validateForwardPageRefs(forwardRefCtx(t), prog); len(got) != 1 {
		t.Errorf("--references: want 1 forward reference (M.Team), got %v", got)
	}
	if got := ValidateScriptPageOrder(prog); len(got) != 1 {
		t.Errorf("MDL-PAGE01: want 1 forward reference (M.Team), got %+v", got)
	}
}
