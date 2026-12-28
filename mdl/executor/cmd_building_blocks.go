// SPDX-License-Identifier: Apache-2.0

// Package executor - Building block commands: SHOW/DESCRIBE, and CREATE/DROP
// (ako/mxcli#2579).
package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/doccomment"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// listBuildingBlocks handles SHOW BUILDING BLOCKS command.
func listBuildingBlocks(ctx *ExecContext, moduleName string) error {
	// Get hierarchy for module/folder resolution
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}

	// Get all building blocks
	blocks, err := ctx.Backend.ListBuildingBlocks()
	if err != nil {
		return mdlerrors.NewBackend("list building blocks", err)
	}

	// Collect rows
	type row struct {
		qualifiedName string
		module        string
		name          string
		displayName   string
		platform      string
		category      string
	}
	var rows []row

	for _, bb := range blocks {
		modID := h.FindModuleID(bb.ContainerID)
		modName := h.GetModuleName(modID)
		if moduleName == "" || modName == moduleName {
			qualifiedName := modName + "." + bb.Name
			rows = append(rows, row{qualifiedName, modName, bb.Name, bb.DisplayName, bb.Platform, bb.TemplateCategory})
		}
	}

	// Sort by qualified name
	sort.Slice(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].qualifiedName) < strings.ToLower(rows[j].qualifiedName)
	})

	result := &TableResult{
		Columns: []string{"Qualified Name", "Module", "Name", "Display Name", "Platform", "Category"},
		Summary: fmt.Sprintf("(%d building blocks)", len(rows)),
	}
	for _, r := range rows {
		result.Rows = append(result.Rows, []any{r.qualifiedName, r.module, r.name, r.displayName, r.platform, r.category})
	}
	return writeResult(ctx, result)
}

// describeBuildingBlock handles DESCRIBE BUILDING BLOCK: a `create or modify
// building block` statement that re-executes to the same block.
func describeBuildingBlock(ctx *ExecContext, name ast.QualifiedName) error {
	// Get hierarchy for module/folder resolution
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}

	// Find the building block
	allBlocks, err := ctx.Backend.ListBuildingBlocks()
	if err != nil {
		return mdlerrors.NewBackend("list building blocks", err)
	}

	var found *pages.BuildingBlock
	for _, bb := range allBlocks {
		modID := h.FindModuleID(bb.ContainerID)
		modName := h.GetModuleName(modID)
		if bb.Name == name.Name && (name.Module == "" || modName == name.Module) {
			found = bb
			break
		}
	}

	if found == nil {
		return mdlerrors.NewNotFound("building block", name.String())
	}

	// Get module name for the building block
	modID := h.FindModuleID(found.ContainerID)
	modName := h.GetModuleName(modID)

	// Output documentation if present
	if found.Documentation != "" {
		lines := strings.Split(doccomment.Escape(found.Documentation), "\n")
		fmt.Fprint(ctx.Output, "/**\n")
		for _, line := range lines {
			fmt.Fprintf(ctx.Output, " * %s\n", line)
		}
		fmt.Fprint(ctx.Output, " */\n")
	}

	// A re-executable statement (ako/mxcli#2579): the header keys are the
	// ones `create building block` takes. A value Studio Pro left empty is
	// left out, since the key would only state the default.
	fmt.Fprintf(ctx.Output, "create or modify building block %s.%s", modName, found.Name)
	if folderPath := h.BuildFolderPath(found.ContainerID); folderPath != "" {
		fmt.Fprintf(ctx.Output, " folder %s", mdlQuote(ctx, folderPath))
	}
	var props []string
	if found.DisplayName != "" {
		props = append(props, "DisplayName: "+mdlQuote(ctx, found.DisplayName))
	}
	if found.Platform != "" {
		props = append(props, "Platform: "+found.Platform)
	}
	if found.TemplateCategory != "" {
		props = append(props, "Category: "+mdlQuote(ctx, found.TemplateCategory))
	}
	if found.TemplateCategoryWeight != 0 {
		props = append(props, fmt.Sprintf("CategoryWeight: %d", found.TemplateCategoryWeight))
	}
	if len(props) > 0 {
		fmt.Fprintf(ctx.Output, " (%s)", strings.Join(props, ", "))
	}

	rawWidgets := getBuildingBlockWidgetsFromRaw(ctx, found.ID)
	if len(rawWidgets) > 0 {
		fmt.Fprint(ctx.Output, " {\n")
		describeWidgetBody(ctx, func(c *ExecContext) {
			for _, w := range rawWidgets {
				outputWidgetMDLV3(c, w, 1)
			}
		})
		fmt.Fprint(ctx.Output, "};")
	} else {
		fmt.Fprint(ctx.Output, " {\n};")
	}

	fmt.Fprint(ctx.Output, "\n")
	return nil
}

// getBuildingBlockWidgetsFromRaw extracts widgets from raw building block BSON.
// Building blocks store their widget tree as a top-level "Widgets" array (same
// shape as a Studio Pro snippet).
func getBuildingBlockWidgetsFromRaw(ctx *ExecContext, blockID model.ID) []rawWidget {
	// Get raw building block data
	rawData, err := ctx.Backend.GetRawUnit(blockID)
	if err != nil {
		return nil
	}

	// Handle both formats:
	// - Studio Pro uses "Widgets" (plural): a top-level array of widgets
	// - fallback "Widget" (singular): a single container whose "Widgets" field holds children
	var widgetsArray []any
	if wa := getBsonArrayElements(rawData["Widgets"]); wa != nil {
		widgetsArray = wa
	} else if widgetContainer, ok := rawData["Widget"].(map[string]any); ok {
		widgetsArray = getBsonArrayElements(widgetContainer["Widgets"])
	}
	if widgetsArray == nil {
		return nil
	}

	var result []rawWidget
	for _, w := range widgetsArray {
		if wMap, ok := w.(map[string]any); ok {
			result = append(result, parseRawWidget(ctx, wMap)...)
		}
	}
	return result
}

// buildingBlockPlatforms are Forms$BuildingBlock.Platform's members.
var buildingBlockPlatforms = map[string]string{"web": "Web", "native": "Native"}

// buildingBlockHeader reads the header keys of `create building block` onto bb.
// A key the statement leaves out keeps what bb already holds (the stored value
// on a rewrite, the default on a new block).
func buildingBlockHeader(s *ast.CreateBuildingBlockStmt, bb *pages.BuildingBlock) error {
	for key, val := range s.Properties {
		switch strings.ToLower(key) {
		case "displayname":
			str, ok := val.(string)
			if !ok {
				return mdlerrors.NewValidationf("building block %s: DisplayName takes a string, as in DisplayName: 'Card'", s.Name)
			}
			bb.DisplayName = str
		case "category":
			str, ok := val.(string)
			if !ok {
				return mdlerrors.NewValidationf("building block %s: Category takes a string, as in Category: 'Cards'", s.Name)
			}
			bb.TemplateCategory = str
		case "categoryweight":
			n, ok := buildingBlockInt(val)
			if !ok {
				return mdlerrors.NewValidationf("building block %s: CategoryWeight takes a whole number, as in CategoryWeight: 30", s.Name)
			}
			bb.TemplateCategoryWeight = n
		case "platform":
			p, ok := buildingBlockPlatforms[strings.ToLower(fmt.Sprint(val))]
			if !ok {
				return mdlerrors.NewValidationf("building block %s: Platform is Web or Native, not %v", s.Name, val)
			}
			bb.Platform = p
		default:
			return mdlerrors.NewValidationf("building block %s: unknown property %s — a building block takes DisplayName, Platform, Category and CategoryWeight", s.Name, key)
		}
	}
	return nil
}

func buildingBlockInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	}
	return 0, false
}

// findBuildingBlock is the stored block of that qualified name, or nil.
func findBuildingBlock(ctx *ExecContext, name ast.QualifiedName) (*pages.BuildingBlock, error) {
	blocks, err := ctx.Backend.ListBuildingBlocks()
	if err != nil {
		return nil, mdlerrors.NewBackend("list building blocks", err)
	}
	for _, bb := range blocks {
		if bb.Name == name.Name && getModuleName(ctx, getModuleID(ctx, bb.ContainerID)) == name.Module {
			return bb, nil
		}
	}
	return nil, nil
}

// execCreateBuildingBlock handles CREATE [OR MODIFY] BUILDING BLOCK
// (ako/mxcli#2579). The body is built by the snippet builder — a block is a
// snippet's widget tree without parameters — and written as a
// Forms$BuildingBlock. A rewrite keeps the stored unit's ID, so its element
// identity is carried and an unchanged re-run is elided.
func execCreateBuildingBlock(ctx *ExecContext, s *ast.CreateBuildingBlockStmt) error {
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}
	module, err := findOrCreateModule(ctx, s.Name.Module)
	if err != nil {
		return mdlerrors.NewBackend(fmt.Sprintf("find module %s", s.Name.Module), err)
	}
	existing, err := findBuildingBlock(ctx, s.Name)
	if err != nil {
		return err
	}
	if existing != nil && !s.IsModify {
		return mdlerrors.NewAlreadyExists("building block", s.Name.String())
	}

	bb := &pages.BuildingBlock{Name: s.Name.Name, Platform: "Web"}
	if existing != nil {
		bb.ID = existing.ID
		bb.ContainerID = existing.ContainerID
		bb.DisplayName = existing.DisplayName
		bb.Platform = existing.Platform
		bb.TemplateCategory = existing.TemplateCategory
		bb.TemplateCategoryWeight = existing.TemplateCategoryWeight
		bb.Excluded = existing.Excluded
		bb.Documentation = carriedDocumentation(s.DocumentationSet, s.Documentation, existing.Documentation)
	} else {
		bb.Documentation = s.Documentation
	}
	if err := buildingBlockHeader(s, bb); err != nil {
		return err
	}

	pb := &pageBuilder{
		ctx:              ctx,
		backend:          ctx.Backend,
		moduleID:         module.ID,
		moduleName:       s.Name.Module,
		widgetScope:      make(map[string]model.ID),
		paramScope:       make(map[string]model.ID),
		paramEntityNames: make(map[string]string),
		execCache:        ctx.Cache,
		fragments:        ctx.Fragments,
		themeRegistry:    ctx.GetThemeRegistry(),
		widgetBackend:    ctx.Backend,
		argCtx:           atDocumentRoot(),
		isDocumentWidget: widgetNameSet(s.Widgets),
	}
	if bb.Platform == "Native" {
		pb.themeRegistry = pb.themeRegistry.ForPlatform(true)
	}
	if existing != nil {
		// As for snippets: refuse a rewrite that would drop a stored widget
		// MDL cannot write, and carry each pluggable widget the statement
		// leaves as describe printed it byte for byte — a block's widgets are
		// often unconfigured templates whose empty data sources a rebuild
		// would not reproduce.
		if err := checkNoUnauthorableWidgetsDropped(ctx, "building block", s.Name, existing.ID, s.Widgets); err != nil {
			return err
		}
		pb.storedPluggables = loadPluggablePassthrough(ctx, existing.ID, func() error {
			return describeBuildingBlock(ctx, s.Name)
		})
	}
	built, err := pb.buildSnippetV3(&ast.CreateSnippetStmtV3{Name: s.Name, Folder: s.Folder, Widgets: s.Widgets})
	if err != nil {
		return mdlerrors.NewBackend("build building block", err)
	}
	bb.Widgets = built.Widgets
	bb.AuthoredDefaultTabs = built.AuthoredDefaultTabs
	if existing == nil || s.Folder != "" {
		bb.ContainerID = built.ContainerID
	}

	if existing != nil {
		if err := ctx.Backend.UpdateBuildingBlock(bb); err != nil {
			return mdlerrors.NewBackend("update building block", err)
		}
		invalidateHierarchy(ctx)
		ctx.ReportMutation("Replaced", "building block %s", s.Name.String())
		return nil
	}
	if err := ctx.Backend.CreateBuildingBlock(bb); err != nil {
		return mdlerrors.NewBackend("create building block", err)
	}
	invalidateHierarchy(ctx)
	fmt.Fprintf(ctx.Output, "Created building block %s\n", s.Name.String())
	return nil
}

// execDropBuildingBlock handles DROP BUILDING BLOCK.
func execDropBuildingBlock(ctx *ExecContext, s *ast.DropBuildingBlockStmt) error {
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}
	bb, err := findBuildingBlock(ctx, s.Name)
	if err != nil {
		return err
	}
	if bb == nil {
		return mdlerrors.NewNotFound("building block", s.Name.String())
	}
	if err := ctx.Backend.DeleteBuildingBlock(bb.ID); err != nil {
		return mdlerrors.NewBackend("delete building block", err)
	}
	invalidateHierarchy(ctx)
	fmt.Fprintf(ctx.Output, "Dropped building block %s\n", s.Name.String())
	return nil
}
