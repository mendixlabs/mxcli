// SPDX-License-Identifier: Apache-2.0

package backend

import (
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// PageBackend provides page, layout, and snippet operations.
type PageBackend interface {
	// Pages
	ListPages() ([]*pages.Page, error)
	GetPage(id model.ID) (*pages.Page, error)
	CreatePage(page *pages.Page) error
	UpdatePage(page *pages.Page) error
	DeletePage(id model.ID) error
	MovePage(page *pages.Page) error

	// Layouts
	ListLayouts() ([]*pages.Layout, error)
	GetLayout(id model.ID) (*pages.Layout, error)
	CreateLayout(layout *pages.Layout) error
	// UpdateLayout rewrites an existing layout's unit IN PLACE, keeping its unit
	// id and its row (so a foldered layout stays in its folder).
	//
	// CREATE OR REPLACE LAYOUT used to be a delete followed by a create, which
	// replaced the unit under a fresh GUID on every run — the .mxunit was
	// renamed each time and the tree never came back clean (ako/mxcli#600).
	// An update reaches canon.Reconcile, so an identical rewrite is elided.
	UpdateLayout(layout *pages.Layout) error
	DeleteLayout(id model.ID) error

	// PageLayoutName returns the qualified name of the layout a page renders
	// inside ("Atlas_Core.Atlas_Default"), or "" when the page has none.
	//
	// ListPages is deliberately shallow — it does not decode the layout call —
	// so this is the semantic read for "which layout is this page on", the
	// question both the bulk repoint and `mxcli new` have to answer.
	PageLayoutName(id model.ID) (string, error)

	// LayoutPlaceholders returns the placeholder names a layout declares, in
	// document order. A page binds to one as Module.Layout.<Name>, so these are
	// the only valid targets for a repoint — see PageMutator.BoundPlaceholders.
	LayoutPlaceholders(id model.ID) ([]string, error)

	// Snippets — no GetSnippet: snippets are resolved by qualified name via ListSnippets.
	ListSnippets() ([]*pages.Snippet, error)
	CreateSnippet(snippet *pages.Snippet) error
	UpdateSnippet(snippet *pages.Snippet) error
	DeleteSnippet(id model.ID) error
	MoveSnippet(snippet *pages.Snippet) error

	// Building blocks and page templates
	ListBuildingBlocks() ([]*pages.BuildingBlock, error)
	// CreateBuildingBlock / UpdateBuildingBlock write a Forms$BuildingBlock
	// (ako/mxcli#2579); Update keeps the stored unit's ID and goes through
	// canon.Reconcile like UpdateSnippet. DeleteBuildingBlock removes it.
	CreateBuildingBlock(bb *pages.BuildingBlock) error
	UpdateBuildingBlock(bb *pages.BuildingBlock) error
	DeleteBuildingBlock(id model.ID) error
	ListPageTemplates() ([]*pages.PageTemplate, error)
	// CreatePageTemplate / UpdatePageTemplate write a Forms$PageTemplate
	// (ako/mxcli#2579); Update keeps the unit ID so the write goes through
	// canon.Reconcile like UpdatePage. DeletePageTemplate removes it.
	CreatePageTemplate(pt *pages.PageTemplate) error
	UpdatePageTemplate(pt *pages.PageTemplate) error
	DeletePageTemplate(id model.ID) error
}
