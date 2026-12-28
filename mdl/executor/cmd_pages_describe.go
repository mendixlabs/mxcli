// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"go.mongodb.org/mongo-driver/v2/bson"
	"strconv"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/doccomment"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ============================================================================
// Describe Page
// ============================================================================

// describePage handles DESCRIBE PAGE command - outputs MDL V3 syntax.
func describePage(ctx *ExecContext, name ast.QualifiedName) error {
	// Get hierarchy for module/folder resolution
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}

	// Find the page: only the pages of this name in this module are decoded
	// (#1850; and not its namesakes in other modules, #2160).
	allPages, err := pagesWhereHeader(ctx.Backend, func(hd types.DocumentHeader) bool {
		return hd.Name == name.Name && (name.Module == "" || h.GetModuleName(h.FindModuleID(hd.ContainerID)) == name.Module)
	})
	if err != nil {
		return mdlerrors.NewBackend("list pages", err)
	}

	// Describe the live page, not an excluded twin of the same name (#914) —
	// or, under the catalog's source build, the pinned document (#1185).
	foundPage, _ := pickDescribed(ctx, allPages,
		func(p *pages.Page) model.ID { return p.ID },
		func(p *pages.Page) bool {
			return p.Name == name.Name && (name.Module == "" || h.GetModuleName(h.FindModuleID(p.ContainerID)) == name.Module)
		},
		func(p *pages.Page) bool { return p.Excluded },
	)

	if foundPage == nil {
		return mdlerrors.NewNotFound("page", name.String())
	}

	// Get module name for the page
	modID := h.FindModuleID(foundPage.ContainerID)
	modName := h.GetModuleName(modID)

	// Output documentation if present
	if foundPage.Documentation != "" {
		lines := strings.Split(doccomment.Escape(foundPage.Documentation), "\n")
		fmt.Fprint(ctx.Output, "/**\n")
		for _, line := range lines {
			fmt.Fprintf(ctx.Output, " * %s\n", line)
		}
		fmt.Fprint(ctx.Output, " */\n")
	}

	// Pre-warm the project default language before any (possibly parallel) widget
	// text extraction, so the getter is a race-free cached read (issue #702).
	lang := describeDefaultLanguage(ctx)

	// Get title in the project default language (falls back to en_US, then any).
	title := pickTextTranslation(foundPage.Title, lang)

	// Get layout from raw data
	layoutName := ""
	rawData, _ := ctx.Backend.GetRawUnit(foundPage.ID)
	if rawData != nil {
		if formCall, ok := rawData["FormCall"].(map[string]any); ok {
			if layoutID := extractBinaryID(formCall["Layout"]); layoutID != "" {
				layoutName = resolveLayoutName(ctx, model.ID(layoutID))
			} else if formName, ok := formCall["Form"].(string); ok && formName != "" {
				layoutName = formName
			}
		}
	}

	popupLayout := layoutTypeByName(ctx, layoutName) == pages.LayoutTypeModalPopup

	// @excluded annotation
	if foundPage.Excluded {
		fmt.Fprintln(ctx.Output, "@excluded")
	}

	// V3 syntax: CREATE PAGE Module.Page (Title: '...', Layout: ..., Params: ( ))
	header := fmt.Sprintf("create or modify page %s.%s", modName, foundPage.Name)
	// The folder is a clause after the name (R9); `Folder:` is its alias.
	if folderPath := h.BuildFolderPath(foundPage.ContainerID); folderPath != "" {
		header += " folder " + mdlQuote(ctx, folderPath)
	}
	props := []string{}
	if title != "" {
		props = append(props, fmt.Sprintf("Title: %s", mdlQuote(ctx, title)))
	}
	if layoutName != "" {
		props = append(props, fmt.Sprintf("Layout: %s", layoutName))
	}
	if foundPage.URL != "" {
		props = append(props, fmt.Sprintf("Url: %s", mdlQuote(ctx, foundPage.URL)))
	}
	if rawData != nil {
		props = append(props, popupDimensionProps(rawData, popupLayout)...)
		if r, ok := rawData["PopupResizable"].(bool); ok && r {
			props = append(props, "PopupResizable: true")
		}
		if a, _ := rawData["PopupCloseAction"].(string); a != "" {
			props = append(props, fmt.Sprintf("PopupCloseAction: %s", a))
		}
		// Page CSS class / inline style from Forms$Appearance (issue #714) — emit
		// only when set so the CREATE PAGE header round-trips.
		if ap, ok := rawData["Appearance"].(map[string]any); ok {
			if cls, _ := ap["Class"].(string); cls != "" {
				props = append(props, fmt.Sprintf("Class: %s", mdlQuote(ctx, cls)))
			}
			if st, _ := ap["Style"].(string); st != "" {
				props = append(props, fmt.Sprintf("Style: %s", mdlQuote(ctx, st)))
			}
			// The page's own design properties; unprinted, a rewrite dropped
			// them (ako/mxcli#1678).
			if dps := extractDesignProperties(ap); len(dps) > 0 {
				props = append(props, formatDesignPropertiesMDL(ctx, dps))
			}
		}
	}
	if len(foundPage.Parameters) > 0 {
		params := []string{}
		for _, p := range foundPage.Parameters {
			typeName := pageParamTypeMDL(p)
			decl := fmt.Sprintf("$%s: %s", p.Name, typeName)
			// An 11.5+ parameter the page can be opened without (#1640).
			if !p.IsRequired {
				decl += " optional"
			}
			params = append(params, decl)
		}
		props = append(props, fmt.Sprintf("Params: ( %s )", strings.Join(params, ", ")))
	}
	// Output page variables from raw BSON
	if v := documentVariablesMDL(ctx, rawData); v != "" {
		props = append(props, v)
	}

	// Output widgets from raw page data, grouped by layout placeholder. A single
	// Main placeholder renders as bare widgets (backward-compatible); a page that
	// binds widgets to more than one placeholder emits explicit `placeholder
	// <Name> { … }` blocks so it round-trips (issue #532).
	// From the document read above for the layout: reading it again decoded
	// the whole page a second time for every describe.
	groups := pageWidgetGroupsFromRawData(ctx, rawData)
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
			// A widget-less page still needs an (empty) body block: the CREATE PAGE
			// grammar requires `{ }`, so omitting it made DESCRIBE output fail to
			// re-parse through `mxcli check` (#626).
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
	fmt.Fprint(ctx.Output, "};")

	// Add GRANT VIEW if roles are assigned
	if len(foundPage.AllowedRoles) > 0 {
		roles := make([]string, len(foundPage.AllowedRoles))
		for i, r := range foundPage.AllowedRoles {
			roles[i] = string(r)
		}
		fmt.Fprintf(ctx.Output, "\n\ngrant view on page %s.%s to %s;",
			modName, foundPage.Name, strings.Join(roles, ", "))
	}

	fmt.Fprint(ctx.Output, "\n")
	return nil
}

// formatParametersV3 formats parameter expressions for MDL V3 ContentParams clause.
// Returns format like: {1} = FirstName, {2} = $ParamName.Attribute
// Parameter references keep their $ prefix, entity paths are shown without prefix.
func formatParametersV3(params []string) []string {
	result := make([]string, len(params))
	for i, p := range params {
		// Keep the parameter as-is - extraction already formats correctly:
		// - Entity paths: Module.Entity.Attribute (no $ prefix)
		// - Parameter refs: $ParamName.Attribute (with $ prefix)
		result[i] = fmt.Sprintf("{%d} = %s", i+1, p)
	}
	return result
}

// describeSnippet handles DESCRIBE SNIPPET command - outputs MDL V3 syntax.
func describeSnippet(ctx *ExecContext, name ast.QualifiedName) error {
	// Get hierarchy for module/folder resolution
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}

	// Find the snippet: only the snippets of this name are decoded (#1850).
	allSnippets, err := snippetsNamed(ctx.Backend, name.Name)
	if err != nil {
		return mdlerrors.NewBackend("list snippets", err)
	}

	var foundSnippet *pages.Snippet
	for _, s := range allSnippets {
		modID := h.FindModuleID(s.ContainerID)
		modName := h.GetModuleName(modID)
		if s.Name == name.Name && (name.Module == "" || modName == name.Module) {
			foundSnippet = s
			break
		}
	}

	if foundSnippet == nil {
		return mdlerrors.NewNotFound("snippet", name.String())
	}

	// Get module name for the snippet
	modID := h.FindModuleID(foundSnippet.ContainerID)
	modName := h.GetModuleName(modID)

	// Output documentation if present
	if foundSnippet.Documentation != "" {
		lines := strings.Split(doccomment.Escape(foundSnippet.Documentation), "\n")
		fmt.Fprint(ctx.Output, "/**\n")
		for _, line := range lines {
			fmt.Fprintf(ctx.Output, " * %s\n", line)
		}
		fmt.Fprint(ctx.Output, " */\n")
	}

	// Get raw data to check for parameters
	rawData, _ := ctx.Backend.GetRawUnit(foundSnippet.ID)
	var params []map[string]any
	if rawData != nil {
		params = getBsonArrayMaps(rawData["Parameters"])
	}

	// Output CREATE SNIPPET statement (V3 syntax)
	fmt.Fprintf(ctx.Output, "create or modify snippet %s.%s", modName, foundSnippet.Name)
	// The folder is a clause after the name (R9); `Folder:` is its alias.
	if folderPath := h.BuildFolderPath(foundSnippet.ContainerID); folderPath != "" {
		fmt.Fprintf(ctx.Output, " folder %s", mdlQuote(ctx, folderPath))
	}
	snippetProps := []string{}
	if len(params) > 0 {
		paramParts := []string{}
		for _, p := range params {
			paramName, _ := p["Name"].(string)
			paramParts = append(paramParts, fmt.Sprintf("$%s: %s", paramName, snippetParamTypeMDL(p["ParameterType"])))
		}
		snippetProps = append(snippetProps, fmt.Sprintf("Params: ( %s )", strings.Join(paramParts, ", ")))
	}
	// A snippet's own variables, as a page's: leaving them out made the
	// describe → create or modify round trip drop them (ako/mxcli#3059).
	if v := documentVariablesMDL(ctx, rawData); v != "" {
		snippetProps = append(snippetProps, v)
	}
	if len(snippetProps) > 0 {
		fmt.Fprintf(ctx.Output, " (%s)", strings.Join(snippetProps, ", "))
	}

	// Output widgets from raw snippet data
	rawWidgets := getSnippetWidgetsFromRaw(ctx, foundSnippet.ID)
	if len(rawWidgets) > 0 {
		fmt.Fprint(ctx.Output, " {\n")
		describeWidgetBody(ctx, func(c *ExecContext) {
			for _, w := range rawWidgets {
				outputWidgetMDLV3(c, w, 1)
			}
		})
		fmt.Fprint(ctx.Output, "};")
	} else {
		// A widget-less snippet still needs an (empty) body block to re-parse (#626).
		fmt.Fprint(ctx.Output, " {\n};")
	}

	fmt.Fprint(ctx.Output, "\n")
	return nil
}

// documentVariablesMDL renders a page's or snippet's stored Variables list as
// its `Variables: ( … )` clause, or "" when it has none.
func documentVariablesMDL(ctx *ExecContext, rawData map[string]any) string {
	if rawData == nil {
		return ""
	}
	vars := getBsonArrayMaps(rawData["Variables"])
	if len(vars) == 0 {
		return ""
	}
	varParts := []string{}
	for _, v := range vars {
		varName, _ := v["Name"].(string)
		defaultVal, _ := v["DefaultValue"].(string)
		varTypeName := "Unknown"
		if vt, ok := v["VariableType"].(map[string]any); ok {
			if vtType, ok := vt["$Type"].(string); ok {
				// An enumeration carries the name it points at, so it has to
				// be read alongside the $Type or DESCRIBE loses the type again
				// at the far end of the round trip (#977).
				enumQN, _ := vt["Enumeration"].(string)
				varTypeName = pageVariableMDLType(vtType, enumQN)
			}
		}
		varParts = append(varParts, pageVariableMDL(ctx, varName, varTypeName, defaultVal))
	}
	return fmt.Sprintf("Variables: ( %s )", strings.Join(varParts, ", "))
}

// describeLayout handles DESCRIBE LAYOUT command - outputs MDL-style representation.
func describeLayout(ctx *ExecContext, name ast.QualifiedName) error {
	// Get hierarchy for module/folder resolution
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}

	// Find the layout
	allLayouts, err := ctx.Backend.ListLayouts()
	if err != nil {
		return mdlerrors.NewBackend("list layouts", err)
	}

	var foundLayout *pages.Layout
	for _, l := range allLayouts {
		modID := h.FindModuleID(l.ContainerID)
		modName := h.GetModuleName(modID)
		if l.Name == name.Name && (name.Module == "" || modName == name.Module) {
			foundLayout = l
			break
		}
	}

	if foundLayout == nil {
		return mdlerrors.NewNotFound("layout", name.String())
	}

	// Get module name for the layout
	modID := h.FindModuleID(foundLayout.ContainerID)
	modName := h.GetModuleName(modID)

	// Output documentation if present
	if foundLayout.Documentation != "" {
		lines := strings.Split(doccomment.Escape(foundLayout.Documentation), "\n")
		fmt.Fprint(ctx.Output, "/**\n")
		for _, line := range lines {
			fmt.Fprintf(ctx.Output, " * %s\n", line)
		}
		fmt.Fprint(ctx.Output, " */\n")
	}

	// Output layout type comment.
	//
	// No fallback. Every Studio Pro layout stores a LayoutType — measured on
	// all 22 Atlas ships, across six values that split by platform (web:
	// Responsive / Phone / Tablet / ModalPopup, native: Default / Popup) — so
	// an empty one means the read failed, and defaulting it to "Responsive"
	// reported that failure as a fact.
	layoutTypeStr := string(foundLayout.LayoutType)
	if layoutTypeStr == "" {
		layoutTypeStr = "(not read)"
	}

	// Re-executable MDL, not a comment dump: `create layout` exists now, so a
	// describe that only narrated the tree would be the one document type whose
	// output cannot be fed back in.
	rawData, _ := ctx.Backend.GetRawUnit(foundLayout.ID)
	header := layoutHeaderMDL(ctx, layoutTypeStr, foundLayout.Class, layoutOuterName(rawData))
	// The folder, so describe → exec files the layout where it is
	// (ako/mxcli#2460).
	if h, err := getHierarchy(ctx); err == nil && h != nil {
		if folderPath := h.BuildFolderPath(foundLayout.ContainerID); folderPath != "" {
			header += ",\n  folder: " + mdlQuote(ctx, folderPath)
		}
	}
	if native := nativeLayoutContent(rawData); native != nil {
		if on, _ := native["ShowBottomBar"].(bool); on {
			header += ",\n  showbottombar: true"
		}
	}
	fmt.Fprintf(ctx.Output, "create or modify layout %s.%s (\n%s\n) {\n",
		modName, mdlIdent(foundLayout.Name), header)

	// Through describeWidgetBody like a page's body, so a widget MDL cannot
	// author is known to the rewrite guard (mendixlabs/mxcli#1622).
	describeWidgetBody(ctx, func(c *ExecContext) {
		outputLayoutBodyMDL(c, rawData)
		outputNativeLayoutPartsMDL(c, rawData)
	})

	fmt.Fprint(ctx.Output, "};\n\n")
	return nil
}

// layoutHeaderMDL renders a layout's header properties. `Layout:` names the
// layout this one is built on, in the spelling a page header uses for the same
// reference (mendixlabs/mxcli#1411).
func layoutHeaderMDL(ctx *ExecContext, layoutType, class, outer string) string {
	header := fmt.Sprintf("  layouttype: %s", mdlQuote(ctx, layoutType))
	if class != "" {
		header += fmt.Sprintf(",\n  class: %s", mdlQuote(ctx, class))
	}
	if outer != "" {
		header += fmt.Sprintf(",\n  Layout: %s", outer)
	}
	return header
}

// nativeLayoutContent returns a native layout's Forms$NativeLayoutContent, or
// nil for a web layout.
func nativeLayoutContent(rawData map[string]any) map[string]any {
	content, _ := rawData["Content"].(map[string]any)
	if t, _ := content["$Type"].(string); t != "Forms$NativeLayoutContent" {
		return nil
	}
	return content
}

// outputNativeLayoutPartsMDL writes what a native layout keeps beside its
// content tree: the placeholder on the header's right as `region header`, and
// the sidebar — Sidebar plus SidebarWidgets — as `region sidebar`. A copy that
// left them out lost a page's header and side menu with nothing printed.
func outputNativeLayoutPartsMDL(ctx *ExecContext, rawData map[string]any) {
	content := nativeLayoutContent(rawData)
	if content == nil {
		return
	}
	if ph, ok := content["RightHeaderPlaceholder"].(map[string]any); ok {
		fmt.Fprint(ctx.Output, "  region header {\n")
		for _, w := range parseRawWidget(ctx, ph) {
			outputWidgetMDLV3(ctx, w, 2)
		}
		fmt.Fprint(ctx.Output, "  }\n")
	}
	if on, _ := content["Sidebar"].(bool); !on {
		return
	}
	var widgets []rawWidget
	for _, w := range getBsonArrayElements(content["SidebarWidgets"]) {
		if wMap, ok := w.(map[string]any); ok {
			widgets = append(widgets, parseRawWidget(ctx, wMap)...)
		}
	}
	if len(widgets) == 0 {
		fmt.Fprint(ctx.Output, "  region sidebar\n")
		return
	}
	fmt.Fprint(ctx.Output, "  region sidebar {\n")
	for _, w := range widgets {
		outputWidgetMDLV3(ctx, w, 2)
	}
	fmt.Fprint(ctx.Output, "  }\n")
}

// layoutCallOf returns the call a layout built on another layout stores under
// Content.LayoutCall, or nil for a layout with a content tree of its own (whose
// LayoutCall is stored as null).
func layoutCallOf(rawData map[string]any) map[string]any {
	content, ok := rawData["Content"].(map[string]any)
	if !ok {
		return nil
	}
	call, _ := content["LayoutCall"].(map[string]any)
	return call
}

// layoutOuterName is the qualified name of the layout a layout is built on.
func layoutOuterName(rawData map[string]any) string {
	return extractString(layoutCallOf(rawData)["Form"])
}

// outputLayoutBodyMDL writes a layout's body: its own content tree, or — for a
// layout built on another one — one `placeholder X { … }` block per argument.
//
// The blocks are written even for a single Main argument, unlike a page's
// body: there a bare widget can only mean "fill Main", but in a layout a bare
// `placeholder Main` reads as a declaration in a tree of its own, which is the
// one thing a nested layout does not have. An empty argument is kept too, so
// the rebuilt call has the arguments the stored one had.
func outputLayoutBodyMDL(ctx *ExecContext, rawData map[string]any) {
	call := layoutCallOf(rawData)
	if call == nil {
		for _, w := range layoutWidgetsFromRawData(ctx, rawData) {
			outputWidgetMDLV3(ctx, w, 1)
		}
		return
	}
	for _, g := range layoutCallWidgetGroups(ctx, call) {
		fmt.Fprintf(ctx.Output, "  placeholder %s {\n", mdlIdent(g.Placeholder))
		for _, w := range g.Widgets {
			outputWidgetMDLV3(ctx, w, 2)
		}
		fmt.Fprint(ctx.Output, "  }\n")
	}
}

// getLayoutWidgetsFromRaw extracts widgets from raw layout BSON.
func getLayoutWidgetsFromRaw(ctx *ExecContext, layoutID model.ID) []rawWidget {
	// Get raw layout data
	rawData, err := ctx.Backend.GetRawUnit(layoutID)
	if err != nil {
		return nil
	}
	return layoutWidgetsFromRawData(ctx, rawData)
}

// layoutWidgetsFromRawData is getLayoutWidgetsFromRaw over a document already in hand.
func layoutWidgetsFromRawData(ctx *ExecContext, rawData map[string]any) []rawWidget {

	// A Forms$Layout has no Widget key. Its tree hangs off Content — a
	// Forms$WebLayoutContent (or Forms$NativeLayoutContent for the native
	// layouts) — whose Widgets array holds the root, normally a ScrollContainer.
	//
	// Reading rawData["Widget"] therefore never matched, and the miss was
	// silent: the type assertion failed, nil came back, and DESCRIBE LAYOUT
	// printed a header with no widget structure at all for an 84-element
	// document. Nothing distinguished that from a genuinely empty layout.
	content, ok := rawData["Content"].(map[string]any)
	if !ok {
		return nil
	}

	var out []rawWidget
	for _, w := range getBsonArrayElements(content["Widgets"]) {
		if wMap, ok := w.(map[string]any); ok {
			out = append(out, parseRawWidget(ctx, wMap)...)
		}
	}
	return out
}

// getSnippetWidgetsFromRaw extracts widgets from raw snippet BSON.
func getSnippetWidgetsFromRaw(ctx *ExecContext, snippetID model.ID) []rawWidget {
	// Get raw snippet data
	rawData, err := ctx.Backend.GetRawUnit(snippetID)
	if err != nil {
		return nil
	}
	return snippetWidgetsFromRawData(ctx, rawData)
}

// snippetWidgetsFromRawData is getSnippetWidgetsFromRaw over a document already in hand.
func snippetWidgetsFromRawData(ctx *ExecContext, rawData map[string]any) []rawWidget {
	// Handle both snippet formats:
	// - Studio Pro uses "Widgets" (plural): a top-level array of widgets
	// - mxcli uses "Widget" (singular): a single container whose "Widgets" field holds children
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

// extractEntityQualifiedName extracts the entity qualified name from a parameter type.
func extractEntityQualifiedName(paramType any) string {
	if paramType == nil {
		return "Unknown"
	}
	ptMap, ok := paramType.(map[string]any)
	if !ok {
		return "Unknown"
	}

	// Check for EntityType or ObjectType (snippet parameters use DataTypes$ObjectType)
	if entityType, ok := ptMap["$Type"].(string); ok {
		if entityType == "Pages$EntityType" || entityType == "Forms$EntityType" || entityType == "DataTypes$ObjectType" {
			if entityRef, ok := ptMap["Entity"].(string); ok && entityRef != "" {
				return entityRef
			}
		}
	}
	return "Unknown"
}

// snippetParamTypeMDL renders a snippet parameter's stored ParameterType as the
// MDL type that produces it — an entity's qualified name, or a primitive keyword.
//
// It used to be extractEntityQualifiedName alone, which answers "Unknown" for
// anything that is not an entity: a primitive-typed parameter described as
// `$Label: Unknown`, MDL that re-executes as a reference to an entity called
// Unknown (mendixlabs/mxcli#1028).
func snippetParamTypeMDL(paramType any) string {
	ptMap, ok := paramType.(map[string]any)
	if !ok {
		return "Unknown"
	}
	bsonType, _ := ptMap["$Type"].(string)
	switch bsonType {
	case "", "Pages$EntityType", "Forms$EntityType", "DataTypes$ObjectType":
		return extractEntityQualifiedName(paramType)
	case "DataTypes$EnumerationType":
		// The enumeration is named beside the $Type; without it describe
		// printed the raw `DataTypes$EnumerationType`, which does not re-parse.
		enumQN, _ := ptMap["Enumeration"].(string)
		return pageVariableMDLType(bsonType, enumQN)
	}
	return primitiveParamTypeMDL(bsonType)
}

// getBsonArrayMaps extracts []map[string]interface{} from BSON array types.
func getBsonArrayMaps(v any) []map[string]any {
	if v == nil {
		return nil
	}
	switch arr := v.(type) {
	case []any:
		var result []map[string]any
		for _, item := range arr {
			if m, ok := item.(map[string]any); ok {
				result = append(result, m)
			}
		}
		return result
	case bson.A:
		var result []map[string]any
		for _, item := range arr {
			if m, ok := item.(map[string]any); ok {
				result = append(result, m)
			}
		}
		return result
	default:
		return nil
	}
}

// popupDimensionProps renders a page's pop-up width and height for the CREATE
// PAGE header (issues #661, #713). On a pop-up layout they are always printed,
// 0 included: 0 is Studio Pro's auto-size, and leaving it out made a page set
// to auto-size read the same as one never looked at (mendixlabs/mxcli#1713).
// Elsewhere the dimensions do nothing, so only a non-default value is printed.
func popupDimensionProps(rawData map[string]any, popupLayout bool) []string {
	var props []string
	if w := toInt(rawData["PopupWidth"]); w != 0 || popupLayout {
		props = append(props, fmt.Sprintf("PopupWidth: %d", w))
	}
	if h := toInt(rawData["PopupHeight"]); h != 0 || popupLayout {
		props = append(props, fmt.Sprintf("PopupHeight: %d", h))
	}
	return props
}

// layoutTypeByName returns the type of the layout with this qualified name,
// or "" when it cannot be read. A page stores its layout as FormCall.Form, a
// qualified name, so the layout is found by name rather than by ID.
func layoutTypeByName(ctx *ExecContext, qualifiedName string) pages.LayoutType {
	if qualifiedName == "" {
		return ""
	}
	layouts, err := layoutHeaders(ctx.Backend)
	if err != nil {
		return ""
	}
	h, err := getHierarchy(ctx)
	if err != nil {
		return ""
	}
	for _, l := range layouts {
		if h.GetQualifiedName(l.ContainerID, l.Name) != qualifiedName {
			continue
		}
		if layout, err := ctx.Backend.GetLayout(l.ID); err == nil && layout != nil {
			return layout.LayoutType
		}
		return ""
	}
	return ""
}

// resolveLayoutName resolves a layout ID to its qualified name.
func resolveLayoutName(ctx *ExecContext, layoutID model.ID) string {
	layouts, err := layoutHeaders(ctx.Backend)
	if err != nil {
		return string(layoutID)
	}

	h, err := getHierarchy(ctx)
	if err != nil {
		return string(layoutID)
	}

	for _, l := range layouts {
		if l.ID == layoutID {
			return h.GetQualifiedName(l.ContainerID, l.Name)
		}
	}
	return string(layoutID)
}

// rawSortColumn represents a sort column for describe output.
type rawSortColumn struct {
	Attribute string // Qualified name or simple identifier
	// Associations holds one qualified association name per hop, when the sort
	// navigates to another entity (mendixlabs/mxcli#1152).
	Associations []string
	Order        string // "ASC" or "DESC"
}

// rawDataSource represents a data source for describe output.
type rawDataSource struct {
	Type            string          // "microflow", "nanoflow", "parameter", "database", "selection", "association"
	Reference       string          // Qualified name, parameter name, selection-source widget name, or association path
	XPathConstraint string          // XPath constraint (WHERE clause)
	SortColumns     []rawSortColumn // Multiple sort columns
	// SearchAttributes are a List View search bar's attributes
	// (Forms$ListViewSearch.SearchRefs). Short names, matching how sort columns
	// are rendered, since both re-parse against the source's own entity.
	SearchAttributes []string
	ContextVariable  string // association source: context variable name (empty → $currentObject)
	// Destination is the entity an association source's last hop arrives at, as
	// stored (EntityRef.Steps[last].DestinationEntity). Reference is the
	// association there, so this is the entity the source puts in scope. A
	// parameter source sets it to the parameter's entity (EntityRef.Entity),
	// Reference being the parameter's name. Empty when the model does not
	// store it.
	Destination string
	// EntitySteps is set on a database source reached over associations from a
	// context object: a Forms$ListViewXPathSource whose EntityRef is an
	// IndirectEntityRef. Each hop keeps its stored DestinationEntity, which may
	// be a specialization of the association's own end and so cannot be
	// re-derived (ako/mxcli#721 L5). ContextVariable names the start object.
	EntitySteps []rawEntityStep
	// Args carries a flow datasource's argument bindings, in stored order. A
	// microflow used as a datasource needs an argument for every parameter,
	// exactly as a call action does (#835) — describing it without them yields
	// MDL that rebuilds into CE1571 (mxcli-formula1 §57.2).
	Args []rawDataSourceArg
	// FormValidations is a microflow source's MicroflowSettings setting, "" when
	// not stored (ako/mxcli#1729).
	FormValidations string
	// Unsupported carries the stored $Type of a datasource that has no MDL
	// spelling. Set instead of guessing a Type: describe reports it as a
	// comment, so the binding is visible in the output without producing a
	// statement that cannot be re-executed (#941).
	Unsupported string
}

// rawEntityStep is one DomainModels$EntityRefStep: the association crossed and
// the entity it arrives at.
type rawEntityStep struct {
	Association       string
	DestinationEntity string
}

// rawDataSourceArg is one argument bound to a flow datasource's parameter.
// Name is the bare parameter name; storage qualifies it with the flow it
// belongs to, which MDL does not repeat.
type rawDataSourceArg struct {
	Name  string
	Value string
}

// associationSourceDestination returns the entity the last hop of an association
// source arrives at, as stored — "" when there is no hop or none is stored.
// associationSourcePath keeps only the association of a single hop, so this
// reads the same steps for the entity.
func associationSourceDestination(ds map[string]any) string {
	entityRef, ok := ds["EntityRef"].(map[string]any)
	if !ok || entityRef == nil {
		return ""
	}
	steps := getBsonArrayElements(entityRef["Steps"])
	if len(steps) == 0 {
		return ""
	}
	last, ok := steps[len(steps)-1].(map[string]any)
	if !ok {
		return ""
	}
	return extractString(last["DestinationEntity"])
}

// associationSourcePath reconstructs the association navigation of a
// Forms$AssociationSource (EntityRef = IndirectEntityRef of association steps)
// into its path ("Module.Assoc" or "Module.Assoc/…") plus the context variable
// ("currentObject" when the source has no page- or snippet-parameter SourceVariable).
func associationSourcePath(ds map[string]any) (path, contextVar string) {
	entityRef, ok := ds["EntityRef"].(map[string]any)
	if !ok || entityRef == nil {
		return "", ""
	}
	steps := getBsonArrayElements(entityRef["Steps"])
	assocs := make([]string, 0, len(steps))
	full := make([]string, 0, 2*len(steps))
	allDest := true
	for _, s := range steps {
		sm, ok := s.(map[string]any)
		if !ok {
			return "", ""
		}
		assoc := extractString(sm["Association"])
		if assoc == "" {
			return "", ""
		}
		assocs = append(assocs, assoc)
		dest := extractString(sm["DestinationEntity"])
		if dest == "" {
			allDest = false
		}
		full = append(full, assoc, dest)
	}
	if len(assocs) == 0 {
		return "", ""
	}
	contextVar = "currentObject"
	// Inside a snippet the variable is a snippet parameter, in its own slot;
	// reading PageParameter alone printed `$currentObject/…` and executing that
	// dropped the binding (ako/mxcli#721 L3).
	if pp, sp := sourceParameterNames(ds); pp != "" {
		contextVar = pp
	} else if sp != "" {
		contextVar = sp
	}
	// More than one hop prints every stored destination: associations alone
	// leave each hop's entity to be re-derived, which re-executes to a
	// different step whenever Studio Pro stored a specialization of an end
	// (mendixlabs/mxcli#1467). A single hop keeps its short spelling.
	if len(assocs) > 1 && allDest {
		return strings.Join(full, "/"), contextVar
	}
	return strings.Join(assocs, "/"), contextVar
}

// rawDataGridColumn represents a DataGrid2 column for describe output.
type rawDataGridColumn struct {
	Name              string // Widget name (generated if not stored)
	Attribute         string
	Caption           string
	CaptionParams     []string    // Parameters for template placeholders in caption
	ShowContentAs     string      // "attribute", "customContent", or "dynamicText"
	ContentWidgets    []rawWidget // Widgets in the column's `content` slot (custom content)
	FilterWidgets     []rawWidget // Widgets in the column's `filter` slot (text/number/date/dropdown filter)
	DynamicText       string      // Template text for dynamicText mode
	DynamicTextParams []string    // Parameters for dynamicText template
	Alignment         string      // "left", "center", or "right" (empty = default "left")
	WrapText          string      // "true" or "false" (empty = default "false")
	Sortable          string      // "true" or "false"
	Resizable         string      // "true" or "false"
	Draggable         string      // "true" or "false"
	Hidable           string      // "yes", "hidden", or "no"
	ColumnWidth       string      // "autoFill", "autoFit", or "manual"
	Size              string      // e.g. "200" (default "1")
	Visible           string      // expression, e.g. "true"
	DynamicCellClass  string      // expression
	Tooltip           string      // text
	TooltipParams     []string    // parameters of the tooltip's placeholders (ako/mxcli#3153)
	// ExtraProps are the column settings MDL has no keyword for (minWidth,
	// allowEventPropagation, …) that differ from their defaults, printed under
	// the key the widget declares. OmittedProps names those that could not be.
	ExtraProps   []rawExplicitProp
	OmittedProps []string
}

// rawWidget represents a widget from raw BSON data for MDL output.
// rawTableCell is one legacy table cell: its 1-based ALTER PAGE address and
// the names (or types, when unnamed) of the widgets directly inside it.
type rawTableCell struct {
	Row, Column int
	Widgets     []string
}

// rawTable is a Forms$Table read for describe: its column weights, and its
// rows with their cells in the order the builder places them back.
type rawTable struct {
	WidthUnit    string
	ColumnWidths []int
	Rows         []rawTableRow
}

type rawTableRow struct {
	// Appearance holds the row's Class / Style / DynamicClasses /
	// DesignProperties and its visibility, as a layout grid row's does.
	Appearance rawWidget
	Cells      []rawTableCellMDL
}

type rawTableCellMDL struct {
	Row, Column      int // 1-based, the ALTER PAGE address
	RowSpan, ColSpan int
	IsHeader         bool
	Appearance       rawWidget
	Widgets          []rawWidget
}

type rawWidget struct {
	Type    string
	Name    string
	Content string
	// ContentIsAssociation says Content is the association a pluggable widget
	// binds (a combo box or drop-down filter in association mode), printed
	// `Association:` rather than `Attribute:` (ako/mxcli#2709).
	ContentIsAssociation bool
	// SnippetParams is a snippet call's argument list, `P = $v, …`, printed as
	// `Params: ( … )` (ako/mxcli#826).
	SnippetParams string
	Caption       string
	Tooltip       string // an action button's Tooltip (mendixlabs/mxcli#1307)
	RenderMode    string
	// NativeTextStyle is a dynamic text's style on a native page (Text,
	// Heading1–6), the native counterpart of RenderMode (ako/mxcli#1677).
	NativeTextStyle string
	Action          string
	ButtonStyle     string
	// Icon is the qualified name an icon-collection or image icon points at.
	// Empty for no icon and for a glyph icon, which carries a numeric Code
	// instead. IconType keeps the storage $Type so the emitter can tell the
	// three apart — only Forms$IconCollectionIcon is authorable, and the two
	// named variants are spelled identically, so a reader that keeps the name
	// without the kind cannot avoid converting one into the other
	// (mendixlabs/mxcli#1059). Same split as types.NavMenuItem's.
	Icon           string // e.g. Atlas_Core.Atlas_Filled.pencil
	IconType       string // storage $Type, "" when the widget carries no icon
	IconCode       int    // Forms$GlyphIcon's Code — the only identity a glyph icon has
	Selection      string // For Gallery selection mode (Single, Multi, None)
	Class          string // CSS class from Appearance
	Style          string // Inline CSS style from Appearance
	DynamicClasses string // Dynamic-classes expression from Appearance
	TabIndex       int    // Forms$ widget TabIndex; 0 is Studio Pro's default
	Parameters     []string
	Children       []rawWidget
	FilterWidgets  []rawWidget // For Gallery filter widgets
	ControlBar     []rawWidget // For DataGrid2 CONTROLBAR widgets
	// LegacyGrid holds a legacy Forms$DataGrid's named columns, search fields
	// and control-bar buttons, printed as comments (mendixlabs/mxcli#1459).
	LegacyGrid *rawLegacyGrid
	Rows       []rawWidgetRow
	DataSource *rawDataSource
	// NamedDataSources holds a pluggable widget's datasources keyed by the
	// schema property each was stored under, and is set INSTEAD of DataSource
	// when the widget has more than one configured. Collapsing them to the one
	// generic clause would describe two bindings as one, so a rewrite would fan
	// a single source across both mappings or drop the second outright.
	NamedDataSources []rawNamedDataSource
	DataGridColumns  []rawDataGridColumn // For DataGrid2 widgets
	// Input widget properties
	Editable      string // "Always", "Never", "Conditional"
	ReadOnlyStyle string // "Inherit", "Control", "Text"
	ShowLabel     bool   // Whether label is shown (from LabelTemplate visibility)
	LabelPosition string // a check box's: "Default", "BeforeControl", "AfterControl"
	// RenderVertical is a radio button group stored RenderHorizontal false
	// (ako/mxcli#2106).
	RenderVertical bool
	Placeholder    string // Placeholder hint text (from PlaceholderTemplate)
	// IsPassword is Forms$TextBox.IsPasswordBox. Security-relevant: a text box
	// that round-trips without it renders the value in plaintext (ako/mxcli#550).
	IsPassword bool
	// AutoFocus is Forms$TextBox.AutoFocus (ako/mxcli#2519).
	AutoFocus bool
	// KeyboardType is a text box's Forms$TextBox.KeyboardType (ako/mxcli#1209).
	KeyboardType string
	// NumberOfLines and Autocomplete are a text area's; nil when not stored
	// (ako/mxcli#977).
	NumberOfLines *int64
	Autocomplete  *bool // a text box's too (ako/mxcli#2710)
	// AriaRequired is an attribute input's "Aria required"; AutocompletePurpose
	// a text box's, "" when not stored (ako/mxcli#2710).
	AriaRequired        bool
	AutocompletePurpose string
	// UnsayableOutputMappings counts the output mappings (Mendix 11.5) of a
	// button's flow call that describe could not print as `returns ( … )`
	// (ako/mxcli#977).
	UnsayableOutputMappings int
	// ValidationExpression / ValidationMessage are the two fields of
	// Forms$WidgetValidation, the per-widget validation Studio Pro stores on
	// input widgets.
	ValidationExpression string
	ValidationMessage    string
	// SubmitBehaviour / SubmitOnInputDelay are a text box's or text area's
	// stored submit settings; empty / nil when absent. LayoutGridWidth is a
	// layout grid's Width. Printed only when not Studio Pro's default
	// (ako/mxcli-ledger FINDINGS #170).
	SubmitBehaviour    string
	SubmitOnInputDelay *int
	LayoutGridWidth    string
	// TableCells are a legacy Forms$Table's cells, which MDL cannot create
	// but ALTER PAGE can address as `table1 cell(row, col)`; describe lists
	// them so the address is discoverable (mendixlabs/mxcli#1453).
	TableCells []rawTableCell
	// Table is a classic Forms$Table as MDL can write it again (ako/mxcli#2622);
	// nil when the stored grid is not one the builder can rebuild, in which
	// case describe falls back to the commented TableCells listing.
	Table *rawTable
	// Formatting is the widget's Forms$FormattingInfo as MDL properties
	// (DateFormat, CustomDateFormat, DecimalPrecision, GroupDigits), only the
	// non-default ones (ako/mxcli#968).
	Formatting []string
	// FileManagerProps are a file manager's own properties as MDL, only the
	// ones that differ from the Model SDK's defaults (mendixlabs/mxcli#151).
	FileManagerProps []string
	OnChange         string // MDL rendering of the OnChangeAction client action
	OnEnter          string // an input's OnEnterAction ("On enter", focus in), "" for the empty NoAction (ako/mxcli#1743)
	OnLeave          string // an input's OnLeaveAction ("On leave", focus out), likewise
	OnEnterKeyPress  string // a text box's OnEnterKeyPressAction, "" for the empty NoAction (ako/mxcli#1743)
	OnClick          string // MDL rendering of a pluggable widget's onClick action (e.g. DataGrid2)
	OnClickTrigger   string // Gallery's onClickTrigger when not the default "single" (#842)
	// Filter widget properties
	FilterAttributes []string // Attributes to filter on
	FilterExpression string   // Default filter expression (contains, startsWith, etc.)
	// Paging properties (DataGrid2)
	PageSize          string // e.g. "20", "50"
	Pagination        string // "buttons", "virtualScrolling", "loadMore"
	PagingPosition    string // "bottom", "top", "both"
	ShowPagingButtons string // "always", "auto"
	// Gallery column properties
	DesktopColumns string // e.g. "9", "4"
	TabletColumns  string // e.g. "4", "2"
	PhoneColumns   string // e.g. "2", "1"
	// ComboBox association mode properties
	CaptionAttribute string // Display attribute for association-mode ComboBox
	// CaptionExpression is an association-mode ComboBox caption of type
	// Expression; emitted under its storage keys, which the explicit-property
	// pass writes back (#664).
	CaptionExpression string
	// GroupBox properties
	Collapsible string // "No", "YesInitiallyExpanded", "YesInitiallyCollapsed"
	HeaderMode  string // "Div", "H1"-"H6"
	// TabPage property (only set on synthetic rawWidget wrappers emitted by
	// TabControl parsing — preserves the original tab page name/caption so
	// DESCRIBE output shows which tab each nested widget belongs to).
	TabCaption string
	// The tab page's badge (mendixlabs/mxcli#1644): set when one is stored,
	// with its template text and parameters. See tabpage_badge.go.
	TabBadgeSet    bool
	TabBadge       string
	TabBadgeParams []string
	// A tab container's stored behaviour, each empty when unset or default:
	// the default tab's name (only when not the first tab page), the active-tab
	// attribute and the MDL of the on-active-tab-change action. See
	// tabcontainer_behavior.go.
	TabDefault         string
	TabActiveAttribute string
	TabActiveChange    string
	// Scroll-container region properties, set only on the synthetic wrappers
	// the region walk emits (the slot name goes in Name). Same shape as
	// TabCaption: a nameless container whose identity DESCRIBE has to put back.
	RegionSize     int
	RegionSizeMode string
	// RegionToggleMode is a scroll container region's ToggleMode — how a
	// sidebar toggle opens it. None (the default) is not printed.
	RegionToggleMode string
	// ScrollLayoutMode is a scroll container's LayoutMode, Headline (the
	// default, not printed) or Sidebar (ako/mxcli#1703).
	ScrollLayoutMode string
	// NavigationProfile is a Forms$NavigationTree's profile, which the document
	// keeps one level down in MenuSource rather than on the tree.
	NavigationProfile string
	// Menu is the menu document a menu widget renders instead of a profile — a
	// Forms$MenuDocumentSource in the same MenuSource slot (ako/mxcli#573).
	Menu string
	// MenuOrientation is a Forms$SimpleMenuBar's Orientation.
	MenuOrientation string
	// Specialization is the entity a List View template renders. Set only on the
	// synthetic wrappers parseListViewContent emits for Forms$ListViewTemplate,
	// which is the same shape as TabCaption above: a container with no name, whose
	// identity is a single field DESCRIBE has to put back.
	Specialization string
	// Conditional visibility/editability
	VisibleIf string // Expression from ConditionalVisibilitySettings
	// "Visible: based on attribute value": the attribute's short name and the
	// values that SHOW the widget, as MDL spells them (`empty` for "(empty)").
	VisibleAttr   string
	VisibleValues []string
	// "Visible for module roles": qualified role names, independent of the
	// expression/attribute condition (mendixlabs/mxcli#1460).
	VisibleRoles []string
	EditableIf   string // Expression from ConditionalEditabilitySettings
	// "Editable: based on attribute value", as VisibleAttr/VisibleValues are
	// for visibility: the values that make the widget EDITABLE (ako/mxcli#2111).
	EditableAttr   string
	EditableValues []string
	// Design properties from Appearance
	DesignProperties []rawDesignProp
	// Explicit widget properties (for generic PLUGGABLEWIDGET output)
	ExplicitProperties []rawExplicitProp
	// NamedActions holds the widget's action slots that MDL addresses by the
	// widget's own property key — every slot but the click and change ones,
	// which have MDL names and are carried in OnClick/OnChange (#956).
	NamedActions []rawNamedAction
	// Object-list child blocks (for generic PLUGGABLEWIDGET output): chart series,
	// lines, scale colors, etc. Reconstructed from the widget's WidgetObject lists.
	ObjectLists []rawObjectList

	// ChildSlots are the widget's reconstructed child slots — fixed properties
	// holding widgets, as opposed to ObjectLists' repeated items.
	ChildSlots []rawChildSlot

	// OmittedContainers names container-shaped properties present in the stored
	// document that DESCRIBE could not reproduce. Emitted as a comment so a
	// describe -> exec round trip cannot silently delete a widget's body.
	// See unreconstructedContainers.
	OmittedContainers []string

	// HiddenContent is a combo box's custom content: widgets MDL cannot author
	// (MDL-WIDGET26), named in a comment so the author can see they are there
	// (ako/mxcli#1563). See comboBoxHiddenContent.
	HiddenContent []rawHiddenContent

	// ReferenceSelector (no writer, MDL-WIDGET38; read only to make the binding
	// visible): the association path, the display attribute, and the source of
	// the selectable objects - an XPath constraint or a microflow.
	SelectorAssociation string
	SelectorDisplayAttr string
	SelectorXPath       string
	SelectorMicroflow   string

	// OmittedProps names properties whose stored value differs from the default
	// and that DESCRIBE has no spelling for (an attribute reached over
	// associations, …). Emitted as a comment, like OmittedContainers, so a
	// describe -> exec round trip cannot reset them without saying so.
	OmittedProps []string
	// Data container context: entity qualified name provided by this container
	EntityContext string
	// Full widget ID (e.g. "com.mendix.widget.custom.switch.Switch")
	WidgetID string
	// DataView-only: LabelWidth read from BSON (-1 = not set, 0..12 = explicit)
	LabelWidth int
	// DataView-only: ShowFooter read from BSON. Round-tripping it matters only when
	// the footer block would not imply the same value (#813).
	ShowFooter bool
	// NoEntityMessage is a data view's "no entity" message, default language
	// (ako/mxcli#2133).
	NoEntityMessage string
	// Pluggable Image widget properties
	ImageUrl        string // Image URL (from textTemplate)
	AlternativeText string // Alt text (from textTemplate)
	// The `{N}` bindings of the two templates above, each under its own
	// `<Name>Params` companion (#575). Without them a bound image described back
	// as a bare `ImageUrl: '{1}'`, which re-executes into CE0720 — the round trip
	// silently unbinding what it was asked to copy.
	ImageUrlParams        []string
	AlternativeTextParams []string
	ImageWidth            string // Width in pixels/percentage
	ImageHeight           string // Height in pixels/percentage
	WidthUnit             string // "auto", "pixels", "percentage"
	HeightUnit            string // "auto", "pixels", "percentage", "viewport"
	DisplayAs             string // "fullImage", "thumbnail"
	Responsive            string // "true", "false"
	ImageType             string // "image", "imageUrl", "icon"
	// ImageObject is the image collection entry the widget shows, as the
	// three-part qualified name Module.Collection.Image. Empty when the source
	// is not an image collection, or when none is selected. Without it a
	// describe -> exec copy loses the image (mxcli-formula1 FINDINGS §142).
	ImageObject string
	// ImageFromObject is set when the Image widget's `imageObject` is bound to
	// the object in context rather than a collection entry — an EntityRef on
	// the value — and is described as `Image: $currentObject` (#1476).
	ImageFromObject bool
	// DefaultImage is a DYNAMIC image's fallback, shown when the bound object
	// carries none — Forms$ImageViewer.DefaultImage, a by-name reference to
	// Images$Image, so the same three-part Module.Collection.Image name as
	// ImageObject but a different property, which is why it is not that field.
	DefaultImage string
	IconSize     string // the Image widget's iconSize, in pixels; "14" is the default
	OnClickType  string // "action", "enlarge"
	// IsBackgroundImage is the Image widget's isBackgroundImage, "true" when it
	// is a background with widgets in its content slot (ako/mxcli#3143).
	IsBackgroundImage string
}

// rawExplicitProp represents a non-default property extracted from a CustomWidget.
// rawNamedAction is one named action slot read back off a stored widget: the
// widget's own property key, and the action rendered as MDL.
type rawNamedAction struct {
	Key string
	MDL string
}

// rawNamedDataSource is one of a widget's datasources together with the schema
// property key it belongs to. Key is empty when the widget's PropertyTypes did
// not resolve it, and the emitter then falls back to the unnamed spelling
// rather than dropping the binding.
type rawNamedDataSource struct {
	Key        string
	DataSource *rawDataSource
}

type rawExplicitProp struct {
	Key   string
	Value string // attribute short name or primitive value
	IsRef bool   // true if this is an attribute reference, false for primitive
	// ValueType is the property's DECLARED type from the widget package
	// ("String", "Boolean", "Integer", "Enumeration", ...), and is what decides
	// whether the emitted value is quoted. The value's own shape cannot: a
	// String property holding "30" or "true" still has to come back quoted.
	// Empty when the widget's schema is not in the document (ledger #104).
	ValueType string
	// Params holds a text-template property's `{N}` bindings, emitted as the
	// `<Key>Params` companion. The generic extractor read AttributeRef and
	// PrimitiveValue only, so EVERY text-template property of every widget
	// without a dedicated extractor — a TreeNode's headerCaption, a Timeline's
	// title/description — was dropped from DESCRIBE whether it was bound or
	// literal (ako/mxcli#575).
	Params []string
}

// rawDesignProp represents a parsed design property from BSON.
type rawDesignProp struct {
	Key       string          // Design property key, e.g., "Spacing top"
	ValueType string          // "toggle", "option", or "compound"
	Option    string          // For "option" type: the selected option value
	Nested    []rawDesignProp // For "compound" type: sub-properties (e.g. Spacing → margin-top/bottom)
}

type rawWidgetRow struct {
	Columns []rawWidgetColumn
	// Appearance holds only Class, Style, DynamicClasses and DesignProperties —
	// a row is not a widget, but its Forms$Appearance is a widget's — and the
	// row's visibility (VisibleIf / VisibleAttr / VisibleValues, #1461).
	Appearance            rawWidget
	VerticalAlignment     string // "" or "None" is the default
	HorizontalAlignment   string
	SpacingBetweenColumns bool
}

type rawWidgetColumn struct {
	Width             int
	TabletWidth       int
	PhoneWidth        int
	Widgets           []rawWidget
	Appearance        rawWidget // Class, Style, DynamicClasses, DesignProperties
	VerticalAlignment string
}

// toBsonArray converts various BSON array types to []interface{}.
func toBsonArray(v any) []any {
	switch arr := v.(type) {
	case []any:
		return arr
	case bson.A:
		// bson.A is already []interface{} under the hood
		return []any(arr)
	default:
		return nil
	}
}

// getBsonArrayElements extracts array elements from BSON array format.
// BSON arrays have format [typeIndicator, item1, item2, ...] where typeIndicator is a number.
func getBsonArrayElements(v any) []any {
	arr := toBsonArray(v)
	if len(arr) == 0 {
		return nil
	}
	// Check if first element is a type indicator (integer)
	if _, ok := arr[0].(int32); ok {
		return arr[1:]
	}
	if _, ok := arr[0].(int); ok {
		return arr[1:]
	}
	// No type indicator, return as-is
	return arr
}

// getPageWidgetsFromRaw extracts widgets from raw page BSON.
func getPageWidgetsFromRaw(ctx *ExecContext, pageID model.ID) []rawWidget {
	// Get raw page data
	rawData, err := ctx.Backend.GetRawUnit(pageID)
	if err != nil {
		return nil
	}

	// Parse FormCall.Arguments to get widgets
	formCall, ok := rawData["FormCall"].(map[string]any)
	if !ok {
		return nil
	}

	// Handle both []interface{} and bson.A types
	args := getBsonArrayElements(formCall["Arguments"])
	if args == nil {
		return nil
	}

	var widgets []rawWidget
	for _, arg := range args {
		argMap, ok := arg.(map[string]any)
		if !ok {
			continue
		}
		argWidgets := getBsonArrayElements(argMap["Widgets"])
		for _, w := range argWidgets {
			if wMap, ok := w.(map[string]any); ok {
				parsed := parseRawWidget(ctx, wMap)
				for _, pw := range parsed {
					// Unwrap the conditionalVisibilityWidget wrapper that
					// mxcli (and Studio Pro) adds as a layout placeholder
					// container. Without this, DESCRIBE PAGE shows a phantom
					// CONTAINER wrapping all widgets.
					if isConditionalVisibilityWrapper(pw) {
						widgets = append(widgets, pw.Children...)
					} else {
						widgets = append(widgets, pw)
					}
				}
			}
		}
	}
	return widgets
}

// pageWidgetGroup is one layout placeholder's widgets (issue #532).
type pageWidgetGroup struct {
	Placeholder string // placeholder name (e.g. "Main", "Topbar")
	Widgets     []rawWidget
}

// getPageWidgetGroupsFromRaw returns the page's widgets grouped by layout
// placeholder (one group per FormCallArgument), preserving order. Used by
// DESCRIBE to emit `placeholder <Name> { … }` blocks for multi-placeholder
// pages (issue #532) instead of flattening everything into Main.
func getPageWidgetGroupsFromRaw(ctx *ExecContext, pageID model.ID) []pageWidgetGroup {
	rawData, err := ctx.Backend.GetRawUnit(pageID)
	if err != nil {
		return nil
	}
	return pageWidgetGroupsFromRawData(ctx, rawData)
}

// pageWidgetGroupsFromRawData is getPageWidgetGroupsFromRaw over a document
// already in hand — diff-local's, read from a git revision rather than the
// opened project.
func pageWidgetGroupsFromRawData(ctx *ExecContext, rawData map[string]any) []pageWidgetGroup {
	formCall, ok := rawData["FormCall"].(map[string]any)
	if !ok {
		return nil
	}
	return layoutCallWidgetGroups(ctx, formCall)
}

// layoutCallWidgetGroups groups a Forms$LayoutCall's widgets by the placeholder
// each argument fills. A page's call hangs off FormCall, a nested layout's off
// Content.LayoutCall (mendixlabs/mxcli#1411); the call itself is the same.
func layoutCallWidgetGroups(ctx *ExecContext, formCall map[string]any) []pageWidgetGroup {
	layoutName := extractString(formCall["Form"]) // e.g. "Atlas_Core.Atlas_SideBar"
	args := getBsonArrayElements(formCall["Arguments"])
	if args == nil {
		return nil
	}

	var groups []pageWidgetGroup
	for _, arg := range args {
		argMap, ok := arg.(map[string]any)
		if !ok {
			continue
		}
		// Parameter is a BY_NAME ref "<Layout>.<Placeholder>"; strip the layout
		// prefix (fall back to the last dot-segment) to get the placeholder name.
		ph := extractString(argMap["Parameter"])
		if layoutName != "" && strings.HasPrefix(ph, layoutName+".") {
			ph = ph[len(layoutName)+1:]
		} else if i := strings.LastIndex(ph, "."); i >= 0 {
			ph = ph[i+1:]
		}
		var widgets []rawWidget
		for _, w := range getBsonArrayElements(argMap["Widgets"]) {
			wMap, ok := w.(map[string]any)
			if !ok {
				continue
			}
			for _, pw := range parseRawWidget(ctx, wMap) {
				if isConditionalVisibilityWrapper(pw) {
					widgets = append(widgets, pw.Children...)
				} else {
					widgets = append(widgets, pw)
				}
			}
		}
		groups = append(groups, pageWidgetGroup{Placeholder: ph, Widgets: widgets})
	}
	return groups
}

// isConditionalVisibilityWrapper returns true if the widget is a DivContainer
// named "conditionalVisibilityWidget*" — the transparent wrapper that layouts
// use to hold placeholder content. We unwrap it so DESCRIBE output is clean
// and round-trippable without phantom CONTAINER nesting.
func isConditionalVisibilityWrapper(w rawWidget) bool {
	if w.Type != "Forms$DivContainer" && w.Type != "Pages$DivContainer" {
		return false
	}
	return strings.HasPrefix(w.Name, "conditionalVisibilityWidget") &&
		w.Class == "" && w.Style == "" && len(w.DesignProperties) == 0
}

// extractBinaryID extracts a UUID string from a BSON binary or string value.
// GUIDs use little-endian byte order for the first three groups:
// - First 4 bytes (group 1): little-endian
// - Next 2 bytes (group 2): little-endian
// - Next 2 bytes (group 3): little-endian
// - Last 8 bytes: big-endian
func extractBinaryID(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case []byte:
		return formatGUID(val)
	case bson.Binary:
		return formatGUID(val.Data)
	default:
		return ""
	}
}

// formatGUID converts a 16-byte GUID to its string representation with proper byte ordering.
func formatGUID(data []byte) string {
	if len(data) != 16 {
		return string(data)
	}
	// Reverse first 4 bytes (group 1)
	g1 := []byte{data[3], data[2], data[1], data[0]}
	// Reverse next 2 bytes (group 2)
	g2 := []byte{data[5], data[4]}
	// Reverse next 2 bytes (group 3)
	g3 := []byte{data[7], data[6]}
	// Last 8 bytes stay in order
	return fmt.Sprintf("%x-%x-%x-%x-%x",
		g1, g2, g3, data[8:10], data[10:16])
}

// wrapStringLiteralExpression wraps a string value in single quotes for Mendix expression format.
// If the value already looks like an expression (starts with $ for variable, or contains operators),
// it is returned as-is.
func wrapStringLiteralExpression(value string) string {
	// If it's already quoted, return as-is
	if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") {
		return value
	}
	// If it's a variable reference, return as-is
	if strings.HasPrefix(value, "$") {
		return value
	}
	// If it looks like a number, return as-is
	if _, err := strconv.ParseFloat(value, 64); err == nil {
		return value
	}
	// If it's a boolean, return as-is
	if value == "true" || value == "false" {
		return value
	}
	// Otherwise wrap in single quotes as a string literal
	return "'" + value + "'"
}

// pageParamTypeMDL returns the MDL type string for a page parameter.
// Primitive params return "String", "Integer", etc.; entity params return the qualified name.
func pageParamTypeMDL(p *pages.PageParameter) string {
	if p.TypeName == "DataTypes$EnumerationType" {
		return pageVariableMDLType(p.TypeName, p.EnumerationName)
	}
	if p.TypeName != "" {
		return primitiveParamTypeMDL(p.TypeName)
	}
	if p.EntityName != "" {
		return p.EntityName
	}
	return string(p.EntityID)
}

// primitiveParamTypeMDL maps a parameter's primitive BSON $Type back to the MDL
// keyword that produces it, so `describe` re-emits something `exec` accepts.
// An unrecognised $Type is returned as-is rather than guessed at — it will not
// re-parse, which is the visible symptom a silent "String" would hide.
//
// Long has no entry: storage has no DataTypes$LongType (see pageParamBSONType),
// so `Long` and `Integer` are one stored type and describe says Integer.
func primitiveParamTypeMDL(bsonType string) string {
	switch bsonType {
	case "DataTypes$StringType":
		return "String"
	case "DataTypes$IntegerType":
		return "Integer"
	case "DataTypes$DecimalType":
		return "Decimal"
	case "DataTypes$BooleanType":
		return "Boolean"
	case "DataTypes$DateTimeType":
		return "DateTime"
	default:
		return bsonType
	}
}

// pageVariableMDL writes one page variable, its default as the bare
// expression it stores (R5). A default with no bare spelling — a string, the
// empty default, text that would read back differently — is written in a
// string whose content is the expression (MDL-DEPR086's form), as before.
func pageVariableMDL(ctx *ExecContext, name, typeName, defaultVal string) string {
	if visitor.VariableDefaultReadsBack(defaultVal) {
		return fmt.Sprintf("$%s: %s = %s", name, typeName, defaultVal)
	}
	return fmt.Sprintf("$%s: %s = %s", name, typeName, mdlQuote(ctx, defaultVal))
}
