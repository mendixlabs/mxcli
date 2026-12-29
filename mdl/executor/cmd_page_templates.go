// SPDX-License-Identifier: Apache-2.0

// Package executor - Page template commands: LIST/DESCRIBE and CREATE/DROP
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

// listPageTemplates handles LIST PAGE TEMPLATES [IN module].
func listPageTemplates(ctx *ExecContext, moduleName string) error {
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}
	templates, err := ctx.Backend.ListPageTemplates()
	if err != nil {
		return mdlerrors.NewBackend("list page templates", err)
	}

	type row struct {
		qualifiedName, module, name, displayName, templateType, category, layout string
	}
	var rows []row
	for _, pt := range templates {
		modName := h.GetModuleName(h.FindModuleID(pt.ContainerID))
		if moduleName == "" || modName == moduleName {
			rows = append(rows, row{modName + "." + pt.Name, modName, pt.Name, pt.DisplayName,
				string(pt.TemplateType), pt.TemplateCategory, pt.LayoutName})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].qualifiedName) < strings.ToLower(rows[j].qualifiedName)
	})

	result := &TableResult{
		Columns: []string{"Qualified Name", "Module", "Name", "Display Name", "Type", "Category", "Layout"},
		Summary: fmt.Sprintf("(%d page templates)", len(rows)),
	}
	for _, r := range rows {
		result.Rows = append(result.Rows, []any{r.qualifiedName, r.module, r.name, r.displayName, r.templateType, r.category, r.layout})
	}
	return writeResult(ctx, result)
}

// findPageTemplate is the stored template of that qualified name, or nil.
func findPageTemplate(ctx *ExecContext, name ast.QualifiedName) (*pages.PageTemplate, error) {
	templates, err := ctx.Backend.ListPageTemplates()
	if err != nil {
		return nil, mdlerrors.NewBackend("list page templates", err)
	}
	h, err := getHierarchy(ctx)
	if err != nil {
		return nil, mdlerrors.NewBackend("build hierarchy", err)
	}
	for _, pt := range templates {
		if pt.Name == name.Name && (name.Module == "" || h.GetModuleName(h.FindModuleID(pt.ContainerID)) == name.Module) {
			return pt, nil
		}
	}
	return nil, nil
}

// describePageTemplate handles DESCRIBE PAGE TEMPLATE: a `create or modify
// page template` statement that re-executes to the same template.
func describePageTemplate(ctx *ExecContext, name ast.QualifiedName) error {
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}
	found, err := findPageTemplate(ctx, name)
	if err != nil {
		return err
	}
	if found == nil {
		return mdlerrors.NewNotFound("page template", name.String())
	}
	modName := h.GetModuleName(h.FindModuleID(found.ContainerID))

	if found.Documentation != "" {
		fmt.Fprint(ctx.Output, "/**\n")
		for _, line := range strings.Split(doccomment.Escape(found.Documentation), "\n") {
			fmt.Fprintf(ctx.Output, " * %s\n", line)
		}
		fmt.Fprint(ctx.Output, " */\n")
	}

	header := fmt.Sprintf("create or modify page template %s.%s", modName, found.Name)
	if folderPath := h.BuildFolderPath(found.ContainerID); folderPath != "" {
		header += " folder " + mdlQuote(ctx, folderPath)
	}
	rawData, _ := ctx.Backend.GetRawUnit(found.ID)
	layoutCall, _ := rawData["LayoutCall"].(map[string]any)

	// The header keys `create page template` takes. Layout and TemplateType
	// are always printed — they decide what the template is; a value Studio
	// Pro left empty is otherwise left out, since the key would only state the
	// default.
	var props []string
	layoutName := found.LayoutName
	if layoutName == "" && layoutCall != nil {
		layoutName = extractString(layoutCall["Form"])
	}
	if layoutName != "" {
		props = append(props, "Layout: "+layoutName)
	}
	props = append(props, "TemplateType: "+string(found.TemplateType))
	if found.DisplayName != "" {
		props = append(props, "DisplayName: "+mdlQuote(ctx, found.DisplayName))
	}
	if found.TemplateCategory != "" {
		props = append(props, "Category: "+mdlQuote(ctx, found.TemplateCategory))
	}
	if found.TemplateCategoryWeight != 0 {
		props = append(props, fmt.Sprintf("CategoryWeight: %d", found.TemplateCategoryWeight))
	}
	if ap, ok := rawData["Appearance"].(map[string]any); ok {
		if cls, _ := ap["Class"].(string); cls != "" {
			props = append(props, "Class: "+mdlQuote(ctx, cls))
		}
		if st, _ := ap["Style"].(string); st != "" {
			props = append(props, "Style: "+mdlQuote(ctx, st))
		}
		if dps := extractDesignProperties(ap); len(dps) > 0 {
			props = append(props, formatDesignPropertiesMDL(ctx, dps))
		}
	}

	// The body is a page body: a single Main placeholder prints bare widgets,
	// several print `placeholder <Name> { … }` blocks (as describePage).
	var groups []pageWidgetGroup
	if layoutCall != nil {
		groups = layoutCallWidgetGroups(ctx, layoutCall)
	}
	var nonEmpty []pageWidgetGroup
	for _, g := range groups {
		if len(g.Widgets) > 0 {
			nonEmpty = append(nonEmpty, g)
		}
	}
	formatWidgetProps(ctx.Output, "", header, props, " {\n")
	describeWidgetBody(ctx, func(c *ExecContext) {
		switch {
		case len(nonEmpty) == 0:
		case len(nonEmpty) == 1 && nonEmpty[0].Placeholder == "Main":
			for _, w := range nonEmpty[0].Widgets {
				outputWidgetMDLV3(c, w, 1)
			}
		default:
			for _, g := range nonEmpty {
				fmt.Fprintf(c.Output, "  placeholder %s {\n", mdlIdent(g.Placeholder))
				for _, w := range g.Widgets {
					outputWidgetMDLV3(c, w, 2)
				}
				fmt.Fprint(c.Output, "  }\n")
			}
		}
	})
	fmt.Fprint(ctx.Output, "};\n")
	return nil
}

// pageTemplateTypes are the TemplateType spellings, by lower-case key.
var pageTemplateTypes = map[string]pages.PageTemplateType{
	"regular":          pages.PageTemplateTypeRegular,
	"edit":             pages.PageTemplateTypeEdit,
	"select":           pages.PageTemplateTypeSelect,
	"overview":         pages.PageTemplateTypeOverview,
	"usertask":         pages.PageTemplateTypeUserTask,
	"workflowoverview": pages.PageTemplateTypeWorkflowOverview,
}

// pageTemplateHeader reads the header keys of `create page template` onto pt,
// and returns the page-shaped keys (Layout, Class, Style, DesignProperties)
// the page builder takes. A key the statement leaves out keeps what pt
// already holds (the stored value on a rewrite, the default on a new one).
func pageTemplateHeader(s *ast.CreatePageTemplateStmt, pt *pages.PageTemplate, page *ast.CreatePageStmtV3) error {
	str := func(key string, val any, example string) (string, error) {
		v, ok := val.(string)
		if !ok {
			return "", mdlerrors.NewValidationf("page template %s: %s takes a string, as in %s", s.Name, key, example)
		}
		return v, nil
	}
	for key, val := range s.Properties {
		var err error
		switch strings.ToLower(key) {
		case "layout":
			page.Layout = fmt.Sprint(val)
		case "displayname":
			pt.DisplayName, err = str("DisplayName", val, "DisplayName: 'Edit form'")
		case "category":
			pt.TemplateCategory, err = str("Category", val, "Category: 'Forms'")
		case "categoryweight":
			n, ok := buildingBlockInt(val)
			if !ok {
				return mdlerrors.NewValidationf("page template %s: CategoryWeight takes a whole number, as in CategoryWeight: 50", s.Name)
			}
			pt.TemplateCategoryWeight = n
		case "templatetype":
			t, ok := pageTemplateTypes[strings.ToLower(fmt.Sprint(val))]
			if !ok {
				return mdlerrors.NewValidationf("page template %s: TemplateType is Regular, Edit, Select, Overview, UserTask or WorkflowOverview, not %v", s.Name, val)
			}
			pt.TemplateType = t
		case "class":
			page.Class, err = str("Class", val, "Class: 'page-edit'")
		case "style":
			page.Style, err = str("Style", val, "Style: 'padding: 8px'")
		case "designproperties":
			dps, ok := val.([]ast.DesignPropertyEntryV3)
			if !ok {
				return mdlerrors.NewValidationf("page template %s: DesignProperties takes a list, as in DesignProperties: ['Spacing top': 'Large']", s.Name)
			}
			page.DesignProperties = dps
		default:
			return mdlerrors.NewValidationf("page template %s: unknown property %s — a page template takes Layout, TemplateType, DisplayName, Category, CategoryWeight, Class, Style and DesignProperties", s.Name, key)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// execCreatePageTemplate handles CREATE [OR MODIFY] PAGE TEMPLATE
// (ako/mxcli#2579). The body is built by the page builder — a template is a
// page's layout call without parameters — and written as a Forms$PageTemplate.
// A rewrite keeps the stored unit's ID, so its element identity is carried
// and an unchanged re-run is elided.
func execCreatePageTemplate(ctx *ExecContext, s *ast.CreatePageTemplateStmt) error {
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}
	module, err := findOrCreateModule(ctx, s.Name.Module)
	if err != nil {
		return mdlerrors.NewBackend(fmt.Sprintf("find module %s", s.Name.Module), err)
	}
	existing, err := findPageTemplate(ctx, s.Name)
	if err != nil {
		return err
	}
	if existing != nil && !s.IsModify {
		return mdlerrors.NewAlreadyExists("page template", s.Name.String())
	}

	pt := &pages.PageTemplate{Name: s.Name.Name, TemplateType: pages.PageTemplateTypeRegular}
	page := &ast.CreatePageStmtV3{Name: s.Name, Folder: s.Folder, Widgets: s.Widgets, Placeholders: s.Placeholders}
	if existing != nil {
		pt.ID = existing.ID
		pt.ContainerID = existing.ContainerID
		pt.DisplayName = existing.DisplayName
		pt.TemplateCategory = existing.TemplateCategory
		pt.TemplateCategoryWeight = existing.TemplateCategoryWeight
		pt.TemplateType = existing.TemplateType
		pt.Excluded = existing.Excluded
		pt.Documentation = carriedDocumentation(s.DocumentationSet, s.Documentation, existing.Documentation)
		page.Layout = existing.LayoutName
	} else {
		pt.Documentation = s.Documentation
	}
	if err := pageTemplateHeader(s, pt, page); err != nil {
		return err
	}
	if page.Layout == "" {
		return mdlerrors.NewValidationf("page template %s has no Layout: — a page template calls a layout, e.g. `Layout: Atlas_Core.Atlas_Default`", s.Name)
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
		isDocumentWidget: widgetNameSet(allPageWidgets(page)),
		selfPageID:       pt.ID,
	}
	if existing != nil {
		// As for pages: refuse a rewrite that would drop a stored widget MDL
		// cannot write, and carry each pluggable widget the statement leaves
		// as describe printed it byte for byte.
		if err := checkNoUnauthorableWidgetsDropped(ctx, "page template", s.Name, existing.ID, allPageWidgets(page)); err != nil {
			return err
		}
		pb.storedPluggables = loadPluggablePassthrough(ctx, existing.ID, func() error {
			return describePageTemplate(ctx, s.Name)
		})
	}
	built, err := pb.buildPageV3(page)
	if err != nil {
		return mdlerrors.NewBackend("build page template", err)
	}
	pt.LayoutCall = built.LayoutCall
	if existing != nil && pt.LayoutCall != nil {
		pt.LayoutCall.Arguments = keepStoredEmptyArguments(ctx, existing.ID, pt.LayoutCall.Arguments)
	}
	pt.LayoutName = page.Layout
	pt.Class, pt.Style, pt.DesignProperties = built.Class, built.Style, built.DesignProperties
	pt.AuthoredDefaultTabs = built.AuthoredDefaultTabs
	if existing == nil || s.Folder != "" {
		pt.ContainerID = built.ContainerID
	}

	if existing != nil {
		if err := ctx.Backend.UpdatePageTemplate(pt); err != nil {
			return mdlerrors.NewBackend("update page template", err)
		}
		invalidateHierarchy(ctx)
		ctx.ReportMutation("Replaced", "page template %s", s.Name.String())
		return nil
	}
	if err := ctx.Backend.CreatePageTemplate(pt); err != nil {
		return mdlerrors.NewBackend("create page template", err)
	}
	invalidateHierarchy(ctx)
	fmt.Fprintf(ctx.Output, "Created page template %s\n", s.Name.String())
	return nil
}

// keepStoredEmptyArguments drops a built placeholder argument that holds no
// widget and that the stored template has no argument for. The page builder
// always writes Main, as Studio Pro does for a page; a template can store no
// argument at all (Atlas_Web_Content.Tablet_Blank), and writing an empty Main
// there rewrote an unchanged template.
func keepStoredEmptyArguments(ctx *ExecContext, id model.ID, args []*pages.LayoutCallArgument) []*pages.LayoutCallArgument {
	raw, err := ctx.Backend.GetRawUnit(id)
	if err != nil || raw == nil {
		return args
	}
	call, _ := raw["LayoutCall"].(map[string]any)
	if call == nil {
		return args
	}
	stored := map[string]bool{}
	for _, a := range getBsonArrayElements(call["Arguments"]) {
		if m, ok := a.(map[string]any); ok {
			stored[extractString(m["Parameter"])] = true
		}
	}
	out := args[:0:0]
	for _, a := range args {
		if len(a.Widgets) == 0 && !stored[string(a.ParameterID)] {
			continue
		}
		out = append(out, a)
	}
	return out
}

// execDropPageTemplate handles DROP PAGE TEMPLATE.
func execDropPageTemplate(ctx *ExecContext, s *ast.DropPageTemplateStmt) error {
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}
	pt, err := findPageTemplate(ctx, s.Name)
	if err != nil {
		return err
	}
	if pt == nil {
		return mdlerrors.NewNotFound("page template", s.Name.String())
	}
	if err := ctx.Backend.DeletePageTemplate(pt.ID); err != nil {
		return mdlerrors.NewBackend("delete page template", err)
	}
	invalidateHierarchy(ctx)
	fmt.Fprintf(ctx.Output, "Dropped page template %s\n", s.Name.String())
	return nil
}
