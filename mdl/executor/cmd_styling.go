// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"

	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ============================================================================
// SHOW DESIGN PROPERTIES
// ============================================================================

func execShowDesignProperties(ctx *ExecContext, s *ast.ShowDesignPropertiesStmt) error {

	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	if ctx.MprPath == "" {
		return mdlerrors.NewValidationf("project path unavailable — connected via mock backend without MprPath")
	}

	projectDir := filepath.Dir(ctx.MprPath)
	registry, err := loadThemeRegistry(projectDir)
	if err != nil {
		return mdlerrors.NewBackend("load theme registry", err)
	}

	if len(registry.WidgetProperties) == 0 {
		fmt.Fprintln(ctx.Output, "No design properties found. Check that themesource/*/web/design-properties.json exists in the project directory.")
		return nil
	}

	if s.WidgetType != "" {
		// Show properties for a specific widget type
		dpKey := resolveDesignPropsKey(s.WidgetType)
		props := registry.GetPropertiesForWidget(dpKey)
		if len(props) == 0 {
			fmt.Fprintf(ctx.Output, "No design properties found for widget type %s (%s)\n", s.WidgetType, dpKey)
			return nil
		}
		fmt.Fprintf(ctx.Output, "Design Properties for %s:\n\n", s.WidgetType)
		printDesignProperties(ctx, registry, dpKey)
	} else {
		// Show all widget types and their properties
		keys := make([]string, 0, len(registry.WidgetProperties))
		for k := range registry.WidgetProperties {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, key := range keys {
			props := registry.WidgetProperties[key]
			if len(props) == 0 {
				continue
			}
			fmt.Fprintf(ctx.Output, "=== %s ===\n", key)
			for _, p := range props {
				printOneProperty(ctx, p)
			}
			fmt.Fprintln(ctx.Output)
		}
	}

	return nil
}

// printDesignProperties prints properties for a widget type, showing inherited "Widget" props separately.
func printDesignProperties(ctx *ExecContext, registry *ThemeRegistry, dpKey string) {
	// Print inherited Widget properties
	if widgetProps, ok := registry.WidgetProperties["Widget"]; ok && len(widgetProps) > 0 {
		fmt.Fprintf(ctx.Output, "From: Widget (inherited)\n")
		for _, p := range widgetProps {
			printOneProperty(ctx, p)
		}
	}

	// Print type-specific properties
	if dpKey != "Widget" {
		if typeProps, ok := registry.WidgetProperties[dpKey]; ok && len(typeProps) > 0 {
			fmt.Fprintf(ctx.Output, "From: %s\n", dpKey)
			for _, p := range typeProps {
				printOneProperty(ctx, p)
			}
		}
	}
}

// printOneProperty prints a single design property in a readable format.
func printOneProperty(ctx *ExecContext, p ThemeProperty) {
	switch p.Type {
	case "Toggle":
		fmt.Fprintf(ctx.Output, "  %-24s Toggle      class: %s\n", p.Name, p.Class)
	case "Dropdown", "ColorPicker", "ToggleButtonGroup":
		options := make([]string, 0, len(p.Options))
		for _, o := range p.Options {
			options = append(options, o.Name)
		}
		// A multi-select property is authored and stored differently — a
		// compound, one entry per selection — so listing it identically to a
		// single-select one is how `'Hide on': 'Phone'` looked correct and
		// produced a document mxbuild refuses (CE6084, ako/mxcli#511).
		if p.MultiSelect {
			fmt.Fprintf(ctx.Output, "  %-24s %-11s [%s]  (multi-select: '%s': ['%s': on])\n",
				p.Name, p.Type, strings.Join(options, ", "), p.Name, firstOptionName(&p, ""))
			return
		}
		fmt.Fprintf(ctx.Output, "  %-24s %-11s [%s]\n", p.Name, p.Type, strings.Join(options, ", "))
	default:
		fmt.Fprintf(ctx.Output, "  %-24s %s\n", p.Name, p.Type)
	}
}

// ============================================================================
// DESCRIBE STYLING
// ============================================================================

func execDescribeStyling(ctx *ExecContext, s *ast.DescribeStylingStmt) error {

	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}

	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}

	var rawWidgets []rawWidget

	// ContainerType is stored uppercase ("PAGE"/"SNIPPET") by the visitor;
	// normalize so comparisons are case-insensitive.
	containerType := strings.ToLower(s.ContainerType)

	if containerType == "page" {
		// Find page
		allPages, err := ctx.Backend.ListPages()
		if err != nil {
			return mdlerrors.NewBackend("list pages", err)
		}

		var foundPage *pages.Page
		for _, p := range allPages {
			modID := h.FindModuleID(p.ContainerID)
			modName := h.GetModuleName(modID)
			if p.Name == s.ContainerName.Name && (s.ContainerName.Module == "" || modName == s.ContainerName.Module) {
				foundPage = p
				break
			}
		}
		if foundPage == nil {
			return mdlerrors.NewNotFound("page", s.ContainerName.String())
		}
		rawWidgets = getPageWidgetsFromRaw(ctx, foundPage.ID)
	} else if containerType == "snippet" {
		// Find snippet
		allSnippets, err := ctx.Backend.ListSnippets()
		if err != nil {
			return mdlerrors.NewBackend("list snippets", err)
		}

		var foundSnippet *pages.Snippet
		for _, sn := range allSnippets {
			modID := h.FindModuleID(sn.ContainerID)
			modName := h.GetModuleName(modID)
			if sn.Name == s.ContainerName.Name && (s.ContainerName.Module == "" || modName == s.ContainerName.Module) {
				foundSnippet = sn
				break
			}
		}
		if foundSnippet == nil {
			return mdlerrors.NewNotFound("snippet", s.ContainerName.String())
		}
		rawWidgets = getSnippetWidgetsFromRaw(ctx, foundSnippet.ID)
	}

	if len(rawWidgets) == 0 {
		fmt.Fprintf(ctx.Output, "No widgets found in %s %s\n", containerType, s.ContainerName.String())
		return nil
	}

	// Collect styled widgets
	styledWidgets := collectStyledWidgets(rawWidgets, s.WidgetName)

	if len(styledWidgets) == 0 {
		if s.WidgetName != "" {
			return mdlerrors.NewNotFoundMsg("widget", s.WidgetName, fmt.Sprintf("widget %q not found in %s %s", s.WidgetName, containerType, s.ContainerName.String()))
		}
		fmt.Fprintf(ctx.Output, "No styled widgets found in %s %s\n", containerType, s.ContainerName.String())
		return nil
	}

	// Output
	for i, w := range styledWidgets {
		if i > 0 {
			fmt.Fprintln(ctx.Output)
		}
		displayName := getWidgetDisplayName(w.Type)
		fmt.Fprintf(ctx.Output, "widget %s (%s)\n", w.Name, displayName)
		if w.Class != "" {
			fmt.Fprintf(ctx.Output, "  Class: '%s'\n", w.Class)
		}
		if w.Style != "" {
			fmt.Fprintf(ctx.Output, "  Style: '%s'\n", w.Style)
		}
		if len(w.DesignProperties) > 0 {
			// Reuse the DESCRIBE PAGE formatter so toggle/option/compound render
			// identically across both describe paths (compound = issue #668).
			fmt.Fprintf(ctx.Output, "  DesignProperties: (%s)\n", joinDesignPropertyEntries(ctx, w.DesignProperties))
		}
	}

	return nil
}

// collectStyledWidgets walks rawWidget tree and collects widgets that have styling.
// If widgetName is set, only returns the widget matching that name.
func collectStyledWidgets(widgets []rawWidget, widgetName string) []rawWidget {
	var result []rawWidget
	var walk func(ws []rawWidget)
	walk = func(ws []rawWidget) {
		for _, w := range ws {
			if widgetName != "" {
				// Looking for specific widget
				if w.Name == widgetName {
					result = append(result, w)
					return // Found it
				}
			} else {
				// Collect all widgets with any styling
				if w.Class != "" || w.Style != "" || len(w.DesignProperties) > 0 {
					result = append(result, w)
				}
			}
			// Walk children
			walk(w.Children)
			// Walk rows (for LayoutGrid)
			for _, row := range w.Rows {
				for _, col := range row.Columns {
					walk(col.Widgets)
				}
			}
			// Walk filter/controlbar widgets
			walk(w.FilterWidgets)
			walk(w.ControlBar)
		}
	}
	walk(widgets)
	return result
}

// ============================================================================
// ALTER STYLING
// ============================================================================

func execAlterStyling(ctx *ExecContext, s *ast.AlterStylingStmt) error {

	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}

	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}

	// ContainerType is stored uppercase ("PAGE"/"SNIPPET") by the visitor;
	// normalize so comparisons are case-insensitive.
	containerType := strings.ToLower(s.ContainerType)

	var unitID model.ID
	switch containerType {
	case "page":
		page, err := findPageByName(ctx, s.ContainerName, h)
		if err != nil {
			return err
		}
		unitID = page.ID
	case "snippet":
		snippet, _, err := findSnippetByName(ctx, s.ContainerName, h)
		if err != nil {
			return err
		}
		unitID = snippet.ID
	default:
		return mdlerrors.NewUnsupported("unsupported container type: " + s.ContainerType)
	}

	// Open the unit for mutation via the backend (mutator pattern). This works
	// uniformly on pages/snippets created in Studio Pro and by the MDL builder.
	mutator, err := ctx.Backend.OpenPageForMutation(unitID)
	if err != nil {
		return mdlerrors.NewBackend("open "+containerType+" for mutation", err)
	}

	if !mutator.FindWidget(s.WidgetName) {
		return mdlerrors.NewNotFoundMsg("widget", s.WidgetName,
			fmt.Sprintf("widget %q not found in %s %s", s.WidgetName, containerType, s.ContainerName.String()))
	}

	if err := applyStylingMutator(mutator, s, documentTheme(ctx, mutator)); err != nil {
		return mdlerrors.NewBackend("alter styling", err)
	}

	if err := mutator.Save(); err != nil {
		return mdlerrors.NewBackend("save "+containerType, err)
	}

	fmt.Fprintf(ctx.Output, "Updated styling on widget %q in %s %s\n", s.WidgetName, containerType, s.ContainerName.String())
	return nil
}

// applyStylingMutator applies the ALTER STYLING assignments through the page
// mutator. CLEAR DESIGN PROPERTIES is applied first, then each assignment in order.
func applyStylingMutator(mutator backend.PageMutator, s *ast.AlterStylingStmt, theme *ThemeRegistry) error {
	// A multi-select design property is stored as a compound — one entry per
	// selected option — and a StylingAssignment carries a single flat value, so
	// ALTER STYLING cannot express it at all. Writing the flat value produced a
	// document mxbuild refuses with CE6084; refusing here names the form that
	// works instead (ako/mxcli#511).
	for _, a := range s.Assignments {
		if a.IsCSS || a.Property == "" {
			continue
		}
		if multi := multiSelectPropertyNamed(theme, a.Property); multi != nil {
			return mdlerrors.NewUnsupported(fmt.Sprintf(
				"design property %q takes a SET of options, and `alter styling` writes one value — "+
					"mxbuild refuses that with CE6084. Set it inline instead: "+
					"`DesignProperties: ('%s': ('%s': on))` on the widget, in CREATE PAGE or an "+
					"ALTER PAGE REPLACE.",
				a.Property, a.Property, firstOptionName(multi, a.Value)))
		}
		if sp := spacingPropertyNamed(theme, a.Property); sp != nil {
			return mdlerrors.NewUnsupported(fmt.Sprintf(
				"%s. `alter styling` writes one value, so set it inline instead: "+
					"`DesignProperties: (%s)` on the widget, in CREATE PAGE or an ALTER PAGE REPLACE.",
				spacingFlatValueMessage(sp, a.Value), spacingCompoundSpelling(sp, a.Value)))
		}
	}
	return applyStylingMutatorInner(mutator, s)
}

func applyStylingMutatorInner(mutator backend.PageMutator, s *ast.AlterStylingStmt) error {
	if s.ClearDesignProps {
		if err := mutator.ClearDesignProperties(s.WidgetName); err != nil {
			return err
		}
	}

	for _, a := range s.Assignments {
		// CLASS/STYLE keywords set the widget's CSS appearance — not a design
		// property (a quoted key named 'Class'/'Style' is a design property).
		if a.IsCSS {
			if err := mutator.SetWidgetProperty(s.WidgetName, a.Property, a.Value); err != nil {
				return err
			}
			continue
		}

		switch {
		case a.IsToggle && a.ToggleOn:
			if err := mutator.SetDesignProperty(s.WidgetName, a.Property, "toggle", ""); err != nil {
				return err
			}
		case a.IsToggle && !a.ToggleOn:
			if err := mutator.RemoveDesignProperty(s.WidgetName, a.Property); err != nil {
				return err
			}
		default:
			// A single-selection design property (Dropdown or ToggleButtonGroup)
			// is stored as Forms$OptionDesignPropertyValue — verified against
			// Studio Pro-authored widgets. (The SDK's "custom" classification for
			// ToggleButtonGroup is incorrect and triggers CE6084.)
			if err := mutator.SetDesignProperty(s.WidgetName, a.Property, "option", a.Value); err != nil {
				return err
			}
		}
	}

	return nil
}

// findPageByName looks up a page by qualified name.
func findPageByName(ctx *ExecContext, name ast.QualifiedName, h *ContainerHierarchy) (*pages.Page, error) {
	// Only the pages of this name in this module are decoded, from the header
	// listing: listing every page decoded the whole project for each ALTER
	// PAGE, grant or styling statement (ako/mxcli#2753; describe does the
	// same, #1850, #2160).
	matching, err := pagesWhereHeader(ctx.Backend, func(hd types.DocumentHeader) bool {
		return hd.Name == name.Name && (name.Module == "" || h.GetModuleName(h.FindModuleID(hd.ContainerID)) == name.Module)
	})
	if err != nil {
		return nil, mdlerrors.NewBackend("list pages", err)
	}
	// A live page wins over an excluded twin of the same name (#1469).
	for _, p := range liveFirst(matching, pageExcluded) {
		return p, nil
	}
	return nil, mdlerrors.NewNotFound("page", name.String())
}

// findSnippetByName looks up a snippet by qualified name, decoding only the
// snippets of that name (ako/mxcli#2753).
func findSnippetByName(ctx *ExecContext, name ast.QualifiedName, h *ContainerHierarchy) (*pages.Snippet, model.ID, error) {
	matching, err := snippetsWhereHeader(ctx.Backend, func(hd types.DocumentHeader) bool {
		return hd.Name == name.Name && (name.Module == "" || h.GetModuleName(h.FindModuleID(hd.ContainerID)) == name.Module)
	})
	if err != nil {
		return nil, "", mdlerrors.NewBackend("list snippets", err)
	}
	for _, s := range matching {
		return s, h.FindModuleID(s.ContainerID), nil
	}
	return nil, "", mdlerrors.NewNotFound("snippet", name.String())
}
