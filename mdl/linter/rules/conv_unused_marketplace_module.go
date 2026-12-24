// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// UnusedMarketplaceModuleRule reports a Marketplace module the app never uses
// (ako/mxcli#2954): nothing in the app's own modules, its navigation or its
// settings refers to any of its documents, and no Marketplace module the app
// does use refers to it either. User feedback on generated apps found modules
// installed and then never called, or rebuilt by hand next to the module.
//
// A module counts as used when:
//   - a document outside the Marketplace modules refers to one of its documents
//     (a call, a layout, a snippet, a generalization, an after-startup setting,
//     a navigation entry — every reference the catalog records);
//   - a Marketplace module that is used refers to it, so a module's own
//     dependencies (NanoflowCommons under WorkflowCommons) are not reported;
//   - a widget in the app's own modules carries a CSS class the module's
//     themesource styles define. That is how Atlas_Web_Content is used: its
//     page templates and building blocks leave class names on the pages, not
//     references;
//   - a pluggable widget on a page of the app's modules, or of a Marketplace
//     module the app uses, is one the module declares design properties for
//     in its own themesource design-properties.json. That is how Data Widgets
//     is used (ako/mxcli#3299): a Data grid 2 references none of its documents
//     and carries none of its classes, but its styling and design properties
//     come from the module, and removing the module breaks every grid.
//
// Not reported: a module with no documents (a widget package or an empty
// probe has nothing to call). Not seen: Java code in javasource/ calling a
// module's Java, and styles used through a design property rather than a class
// name; the message says to check those before removing the module.
type UnusedMarketplaceModuleRule struct {
	// projectDir overrides where themesource/ is read from (tests).
	projectDir string
}

// NewUnusedMarketplaceModuleRule creates the rule.
func NewUnusedMarketplaceModuleRule() *UnusedMarketplaceModuleRule {
	return &UnusedMarketplaceModuleRule{}
}

func (r *UnusedMarketplaceModuleRule) ID() string                       { return "CONV029" }
func (r *UnusedMarketplaceModuleRule) Name() string                     { return "UnusedMarketplaceModule" }
func (r *UnusedMarketplaceModuleRule) Category() string                 { return "quality" }
func (r *UnusedMarketplaceModuleRule) DefaultSeverity() linter.Severity { return linter.SeverityInfo }
func (r *UnusedMarketplaceModuleRule) Description() string {
	return "A Marketplace module nothing in the app uses: no reference from the app's modules, navigation or settings, none from a Marketplace module the app uses, and none of its CSS classes or of the pluggable widgets it styles on the app's pages"
}

// RequiredCatalogMode asks for the refs and widgets tables.
func (r *UnusedMarketplaceModuleRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogFull
}

func (r *UnusedMarketplaceModuleRule) Check(ctx *linter.LintContext) []linter.Violation {
	if !ctx.HasRefsTable() {
		return nil // the catalog-mode safety net reports a missing refs table
	}
	market, err := marketplaceModuleDocs(ctx)
	if err != nil || len(market) == 0 {
		return nil
	}
	edges, err := moduleReferenceEdges(ctx, market)
	if err != nil {
		return nil
	}
	used := usedMarketplaceModules(market, edges)

	var classes, pluggables map[string]bool
	dir := r.projectDir
	if dir == "" {
		dir = ctx.ProjectDir()
	}
	var out []linter.Violation
	names := make([]string, 0, len(market))
	for m := range market {
		names = append(names, m)
	}
	sort.Strings(names)
	for _, m := range names {
		if used[m] || market[m] == 0 || ctx.IsExcluded(m) {
			continue
		}
		if styled := themeWidgetIDs(dir, m); len(styled) > 0 {
			if pluggables == nil {
				pluggables = appPluggableWidgets(ctx, market, used)
			}
			if usesAny(pluggables, styled) {
				continue
			}
		}
		defined := themeClasses(dir, m)
		if len(defined) > 0 {
			if classes == nil {
				classes = appWidgetClasses(ctx, market)
			}
			if usesAny(classes, defined) {
				continue
			}
		}
		out = append(out, linter.Violation{
			RuleID:   r.ID(),
			Severity: r.DefaultSeverity(),
			Message: fmt.Sprintf("Marketplace module %s is installed but nothing in the app uses it: none of its %d documents is referenced from the app's modules, navigation, settings or a Marketplace module the app uses, and the app's pages carry none of its CSS classes and none of the pluggable widgets it styles.",
				m, market[m]),
			Location: linter.Location{Module: m, DocumentType: "module", DocumentName: m},
			Suggestion: fmt.Sprintf("Use the module through its public API (its USE_ME folder, example pages and exposed microflows: `show folders in %s`) instead of rebuilding what it does, or remove it. "+
				"Before removing, check that no Java code in javasource/ and no design property uses it; neither is visible to this rule.", m),
		})
	}
	return out
}

// marketplaceModuleDocs maps each Marketplace module to its document count.
func marketplaceModuleDocs(ctx *linter.LintContext) (map[string]int, error) {
	rows, err := ctx.Query(`SELECT m.Name, (SELECT COUNT(*) FROM objects o WHERE o.ModuleName = m.Name)
		FROM modules m WHERE COALESCE(m.Source, '') != '' AND m.Name NOT IN ('System', 'MxTest')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var name string
		var n int
		if err := rows.Scan(&name, &n); err != nil {
			return nil, err
		}
		out[name] = n
	}
	return out, rows.Err()
}

// moduleReferenceEdges returns, for each Marketplace module, the modules whose
// documents refer to it. A source outside every module (navigation, project
// settings) is recorded as "".
func moduleReferenceEdges(ctx *linter.LintContext, market map[string]int) (map[string]map[string]bool, error) {
	rows, err := ctx.Query(`SELECT SourceName, TargetName FROM refs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	edges := map[string]map[string]bool{}
	for rows.Next() {
		var src, tgt string
		if err := rows.Scan(&src, &tgt); err != nil {
			return nil, err
		}
		tm := moduleOfName(tgt)
		if _, ok := market[tm]; !ok {
			continue
		}
		sm := moduleOfName(src)
		if sm == tm {
			continue
		}
		if edges[tm] == nil {
			edges[tm] = map[string]bool{}
		}
		edges[tm][sm] = true
	}
	return edges, rows.Err()
}

// usedMarketplaceModules is the fixpoint: a Marketplace module is used when a
// non-Marketplace source refers to it, or a used Marketplace module does.
func usedMarketplaceModules(market map[string]int, edges map[string]map[string]bool) map[string]bool {
	used := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for m := range market {
			if used[m] {
				continue
			}
			for src := range edges[m] {
				if _, isMarket := market[src]; !isMarket || used[src] {
					used[m] = true
					changed = true
					break
				}
			}
		}
	}
	return used
}

func moduleOfName(qn string) string {
	if i := strings.IndexByte(qn, '.'); i > 0 {
		return qn[:i]
	}
	return ""
}

// cssClassDef matches a class selector in SCSS: `.name` not preceded by a
// character that makes it part of a number, file name or interpolation.
var cssClassDef = regexp.MustCompile(`(?:^|[\s,>+~(:{}&])\.([a-zA-Z_][\w-]*)`)

// themeClasses returns the CSS classes a module's themesource styles define,
// or nil when it ships none.
func themeClasses(projectDir, module string) map[string]bool {
	if projectDir == "" {
		return nil
	}
	root := filepath.Join(projectDir, "themesource", strings.ToLower(module))
	out := map[string]bool{}
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".scss") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, line := range strings.Split(string(data), "\n") {
			if i := strings.Index(line, "//"); i >= 0 {
				line = line[:i]
			}
			for _, m := range cssClassDef.FindAllStringSubmatch(line, -1) {
				out[m[1]] = true
			}
		}
		return nil
	})
	if len(out) == 0 {
		return nil
	}
	return out
}

// themeWidgetIDs returns the widget IDs a module's themesource
// design-properties.json files declare properties for, lowercased, or nil.
func themeWidgetIDs(projectDir, module string) map[string]bool {
	if projectDir == "" {
		return nil
	}
	root := filepath.Join(projectDir, "themesource", strings.ToLower(module))
	out := map[string]bool{}
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "design-properties.json" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var props map[string]json.RawMessage
		if json.Unmarshal(data, &props) != nil {
			return nil
		}
		for id := range props {
			// Only a pluggable widget's ID is qualified; "Button" or
			// "DivContainer" keys style built-in widgets every theme has.
			if strings.Contains(id, ".") {
				out[strings.ToLower(id)] = true
			}
		}
		return nil
	})
	if len(out) == 0 {
		return nil
	}
	return out
}

// appPluggableWidgets is the lowercased widget ID of every pluggable widget on
// a page, snippet or layout of a non-Marketplace module or a used one.
func appPluggableWidgets(ctx *linter.LintContext, market map[string]int, used map[string]bool) map[string]bool {
	out := map[string]bool{}
	rows, err := ctx.Query(`SELECT DISTINCT COALESCE(WidgetType, ''), COALESCE(ModuleName, '') FROM widgets
		WHERE WidgetType NOT LIKE '%$%'`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var widgetType, module string
		if rows.Scan(&widgetType, &module) != nil {
			continue
		}
		if _, isMarket := market[module]; isMarket && !used[module] {
			continue
		}
		out[strings.ToLower(widgetType)] = true
	}
	return out
}

// appWidgetClasses is every class token on a widget in a non-Marketplace
// module, static or in a dynamic-classes expression.
func appWidgetClasses(ctx *linter.LintContext, market map[string]int) map[string]bool {
	out := map[string]bool{}
	rows, err := ctx.Query(`SELECT COALESCE(Class, ''), COALESCE(DynamicClasses, ''), COALESCE(ModuleName, '') FROM widgets`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var class, dynamic, module string
		if rows.Scan(&class, &dynamic, &module) != nil {
			continue
		}
		if _, isMarket := market[module]; isMarket {
			continue
		}
		for _, tok := range strings.FieldsFunc(class+" "+dynamic, func(r rune) bool {
			return r == ' ' || r == '\t' || r == '\n' || r == '\'' || r == '"' || r == '+'
		}) {
			out[tok] = true
		}
	}
	return out
}

func usesAny(used, defined map[string]bool) bool {
	for c := range defined {
		if used[c] {
			return true
		}
	}
	return false
}
