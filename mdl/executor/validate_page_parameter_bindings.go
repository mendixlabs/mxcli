// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// MDL-PAGE22 — a page or snippet binding that names a parameter the binding
// cannot take. Check-gap sweep 13, measured on MxBuild 11.18.0:
//
//   - A data view or list view whose DataSource is `$S`, a String parameter, or
//     a name that is no parameter at all (f254). exec refuses the page ("failed
//     to build datasource: parameter not found: $S"), because only an object
//     parameter can be a data source; check passed it, so the script failed only
//     when run. `$currentObject` on a data view inside a data container is the
//     container's object, and clean (ako/mxcli#3316).
//   - A text-template parameter (`ContentParams: ({1} = $currentObject)`, or
//     `{1} = $I` naming an object parameter) that is an object rather than a
//     value (f250). exec stores the variable as an attribute of the context
//     entity, and mxbuild reports CE1613 "The selected attribute
//     'Module.Entity.$currentObject' no longer exists.". `{1} = Name`,
//     `{1} = $currentObject/Name` and `{1} = $I/Name` are clean.
const pageParameterBindingRule = "MDL-PAGE22"

func ValidatePageParameterBindings(prog *ast.Program) []linter.Violation {
	if prog == nil {
		return nil
	}
	var out []linter.Violation
	judge := func(kind string, doc ast.QualifiedName, params []ast.PageParameter, widgets []*ast.WidgetV3) {
		objects := map[string]bool{}    // lower-cased object parameter names
		declared := map[string]string{} // lower-cased name -> how the parameter is typed
		for _, p := range params {
			key := strings.ToLower(strings.TrimPrefix(p.Name, "$"))
			if pageParameterEntity(doc.Module, p) != "" {
				objects[key] = true
				continue
			}
			switch {
			case p.Type.Kind == ast.TypeListOf:
				declared[key] = "a list"
			default:
				if n := primitiveTypeName(p.Type.Kind); n != "" {
					declared[key] = "a " + n
				}
			}
		}
		report := func(w *ast.WidgetV3, msg, fix string) {
			out = append(out, linter.Violation{
				RuleID:     pageParameterBindingRule,
				Severity:   linter.SeverityError,
				Message:    fmt.Sprintf("%s %s: widget %s: %s", kind, doc, w.Name, msg),
				Suggestion: fix,
				Location:   linter.Location{Module: doc.Module, DocumentType: kind, DocumentName: doc.Name},
			})
		}
		var walk func(ws []*ast.WidgetV3, inContainer bool)
		walk = func(ws []*ast.WidgetV3, inContainer bool) {
			for _, w := range ws {
				if w == nil {
					continue
				}
				if ds := w.GetDataSource(); ds != nil && ds.Type == "parameter" {
					name := strings.TrimPrefix(strings.TrimSpace(ds.Reference), "$")
					key := strings.ToLower(name)
					// A data view inside a data container takes the
					// container's object (ako/mxcli#3316).
					enclosing := key == "currentobject" && inContainer && strings.EqualFold(w.Type, "dataview")
					if name != "" && !objects[key] && !enclosing {
						what := "no parameter of the " + kind
						if d, ok := declared[key]; ok {
							what = d + " parameter"
						}
						fix := "Use an object parameter of the entity the widget shows, or a database or microflow source."
						if strings.EqualFold(name, "currentObject") {
							fix = "`DataSource: $currentObject` is the object of the data container around a data view " +
								"(a list view, a data view, a gallery); there is none around this widget."
						}
						report(w, fmt.Sprintf("DataSource: $%s is %s, and only an object parameter can be a data source — "+
							"exec refuses the %s (\"parameter not found: $%s\")", name, what, kind, name), fix)
					}
				}
				keys := make([]string, 0, len(w.Properties))
				for k := range w.Properties {
					if strings.HasSuffix(k, "Params") {
						keys = append(keys, k)
					}
				}
				sort.Strings(keys)
				for _, k := range keys {
					ps, ok := w.Properties[k].([]ast.ParamAssignmentV3)
					if !ok {
						continue
					}
					for _, p := range ps {
						v, ok := p.Value.(string)
						if !ok {
							continue
						}
						v = strings.TrimSpace(v)
						if !strings.HasPrefix(v, "$") || strings.ContainsAny(v, "/.() ") {
							continue
						}
						name := v[1:]
						if !strings.EqualFold(name, "currentObject") && !objects[strings.ToLower(name)] {
							continue
						}
						report(w, fmt.Sprintf("`%s` {%d} = %s is an object, not a value — exec stores it as an attribute "+
							"named %s, and mxbuild reports CE1613 \"The selected attribute '….%s' no longer exists.\"",
							k, p.Index, v, v, v),
							fmt.Sprintf("Bind an attribute of the object: {%d} = %s/Name.", p.Index, v))
					}
				}
				walk(w.Children, inContainer || w.GetDataSource() != nil)
			}
		}
		walk(widgets, false)
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreatePageStmtV3:
			judge("page", s.Name, s.Parameters, s.Widgets)
		case *ast.CreateSnippetStmtV3:
			judge("snippet", s.Name, s.Parameters, s.Widgets)
		case *ast.CreateBuildingBlockStmt:
			// No parameters: exec refuses any `DataSource: $Name` in one
			// (ako/mxcli#3291).
			judge("building block", s.Name, nil, s.Widgets)
		case *ast.CreatePageTemplateStmt:
			judge("page template", s.Name, nil, pageTemplateWidgets(s))
		}
	}
	return out
}
