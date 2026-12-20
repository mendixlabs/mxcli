// SPDX-License-Identifier: Apache-2.0

package marketplace

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	modelsdk "github.com/mendixlabs/mxcli"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/widgets/mpk"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// maxDependencyExamples caps the referenced names listed per missing module.
const maxDependencyExamples = 3

// MissingModule is a module an installed module refers to by name that the
// project does not contain.
type MissingModule struct {
	Name     string
	Count    int      // distinct documents referenced in it
	Examples []string // the first few of those names, sorted
}

// MissingDependencies is what an installed module needs that the project lacks.
type MissingDependencies struct {
	Modules []MissingModule
	Widgets []string // pluggable widget IDs with no package in widgets/
}

// Empty reports whether nothing is missing.
func (m MissingDependencies) Empty() bool { return len(m.Modules) == 0 && len(m.Widgets) == 0 }

// FindMissingDependencies reports the modules and pluggable widgets that
// moduleName refers to and the project at mprPath does not have.
//
// A marketplace module's dependencies are declared nowhere a tool can read:
// the marketplace API's content and version records carry none, and the
// package's package.xml and manifest.json list only its files (measured on
// Conversational UI 7.5.0 and PgVector Knowledge Base 7.1.0). What the module
// does carry is its references — by qualified name to other modules, by widget
// ID to pluggable widgets — and a reference into a module the project lacks is
// exactly what mxbuild later reports as CE1613 / CE0462 (ako/mxcli#1409). So
// install reads them from the model it has just written.
func FindMissingDependencies(mprPath, moduleName string) (MissingDependencies, error) {
	reader, err := modelsdk.Open(mprPath)
	if err != nil {
		return MissingDependencies{}, fmt.Errorf("open %s: %w", mprPath, err)
	}
	defer reader.Disconnect()

	mods, err := reader.ListModules()
	if err != nil {
		return MissingDependencies{}, fmt.Errorf("list modules: %w", err)
	}
	present := make(map[string]bool, len(mods))
	for _, m := range mods {
		present[m.Name] = true
	}

	units, err := reader.ListUnits()
	if err != nil {
		return MissingDependencies{}, fmt.Errorf("list units: %w", err)
	}
	inModule, err := unitsOfModule(reader, units, moduleName)
	if err != nil {
		return MissingDependencies{}, err
	}
	var docs []bson.D
	for _, unitID := range inModule {
		raw, err := reader.GetRawUnitBytes(model.ID(unitID))
		if err != nil || len(raw) == 0 {
			continue
		}
		var doc bson.D
		if bson.Unmarshal(raw, &doc) == nil {
			docs = append(docs, doc)
		}
	}

	// The widgets folder has just been written by the install: drop any
	// listing cached before it.
	mpk.ClearCache()
	projectDir := filepath.Dir(mprPath)
	haveWidget := func(id string) bool {
		p, err := mpk.FindMPK(projectDir, id)
		return err == nil && p != ""
	}
	return scanDependencies(docs, moduleName, present, haveWidget), nil
}

// qualifiedRef matches a whole string value that is a by-name model reference:
// `Module.Document` or deeper (`Module.Entity.Attribute`). The module part
// starts with an upper-case letter, which keeps out versions (`7.5.0`), Java
// packages and widget IDs (`com.mendix…`); matching the whole value keeps out
// expressions and captions that merely mention a name.
var qualifiedRef = regexp.MustCompile(`^[A-Z][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)+$`)

// scanDependencies is the pure part of FindMissingDependencies: it walks the
// module's documents and collects references the project cannot resolve.
// present holds the project's module names; haveWidget may be nil, which
// skips the widget check.
func scanDependencies(docs []bson.D, moduleName string, present map[string]bool, haveWidget func(string) bool) MissingDependencies {
	refs := map[string]map[string]bool{} // missing module -> referenced names
	widgetIDs := map[string]bool{}

	var walk func(key string, v any)
	walk = func(key string, v any) {
		switch t := v.(type) {
		case bson.D:
			for _, e := range t {
				walk(e.Key, e.Value)
			}
		case bson.A:
			for _, e := range t {
				walk(key, e)
			}
		case string:
			if key == "WidgetId" {
				if t != "" {
					widgetIDs[t] = true
				}
				return
			}
			if !qualifiedRef.MatchString(t) {
				return
			}
			mod := t[:strings.IndexByte(t, '.')]
			if mod == moduleName || mod == "System" || present[mod] {
				return
			}
			// A parameter or attribute (`Module.Doc.Member`) counts as its
			// document, so the report names what to look for.
			doc := t
			if parts := strings.SplitN(t, ".", 3); len(parts) == 3 {
				doc = parts[0] + "." + parts[1]
			}
			if refs[mod] == nil {
				refs[mod] = map[string]bool{}
			}
			refs[mod][doc] = true
		}
	}
	for _, d := range docs {
		walk("", d)
	}

	var out MissingDependencies
	for mod, names := range refs {
		list := make([]string, 0, len(names))
		for n := range names {
			list = append(list, n)
		}
		sort.Strings(list)
		mm := MissingModule{Name: mod, Count: len(list), Examples: list}
		if len(mm.Examples) > maxDependencyExamples {
			mm.Examples = mm.Examples[:maxDependencyExamples]
		}
		out.Modules = append(out.Modules, mm)
	}
	sort.Slice(out.Modules, func(i, j int) bool { return out.Modules[i].Name < out.Modules[j].Name })

	if haveWidget != nil {
		for id := range widgetIDs {
			if !haveWidget(id) {
				out.Widgets = append(out.Widgets, id)
			}
		}
		sort.Strings(out.Widgets)
	}
	return out
}
