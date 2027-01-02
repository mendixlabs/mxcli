// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// topLevelCurrentObjectRule is MDL-BUTTON03: $currentObject passed as an
// argument where no data container surrounds the widget.
const topLevelCurrentObjectRule = "MDL-BUTTON03"

// ValidateTopLevelCurrentObject refuses $currentObject as an argument of a
// snippet call or of a button's microflow or nanoflow call where no data view,
// list or grid surrounds the widget (ako/mxcli#3400). $currentObject is the
// object of the nearest data container; with none there is no object. Measured
// on MxBuild 11.18.0, one project per case:
//
//	page, top level:    snippetcall … (Ord = $currentObject)        CE1571 "No argument has been selected for parameter 'Ord' …"
//	snippet, top level: the same                                   CE1571
//	page, top level:    call microflow Tx.One(Ord = $currentObject) CE0117 "Error(s) in expression."
//	page, top level:    call nanoflow Tx.NOne(Ord = $currentObject) CE0117
//
// and clean: the page parameter by name (`Ord = $Ord`), $currentObject inside
// a data view for both the snippet call and the button, and a gallery's own
// on-click call passing $currentObject. A control bar
// is MDL-BUTTON01's and a show page MDL-PAGEARG01's, so neither is judged here;
// below a pluggable or custom widget the context is not known and nothing is.
// A list widget's own on-click action (a gallery's, a data grid's) runs on the
// clicked item and is not judged either.
func ValidateTopLevelCurrentObject(prog *ast.Program) []linter.Violation {
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		label, widgets, ok := documentWidgets(stmt)
		if !ok {
			continue
		}
		params := documentEntityParameters(stmt)
		var walk func(ws []*ast.WidgetV3)
		walk = func(ws []*ast.WidgetV3) {
			for _, w := range ws {
				if w == nil {
					continue
				}
				// A gallery's or grid's own on-click action runs on the clicked
				// item, so $currentObject there is that item: only a widget
				// without its own data source is judged.
				if !isObjectContextContainer(w) && w.GetDataSource() == nil && !isPluggableWidgetType(w.Type) {
					out = append(out, topLevelCurrentObjectArgs(w, label, params)...)
				}
				switch t := strings.ToLower(w.Type); {
				case isObjectContextContainer(w), w.GetDataSource() != nil:
					continue // its children have an object
				case isPluggableWidgetType(t), t == "controlbar":
					continue
				}
				walk(w.Children)
			}
		}
		walk(widgets)
	}
	return out
}

func topLevelCurrentObjectArgs(w *ast.WidgetV3, label string, params []string) []linter.Violation {
	var out []linter.Violation
	fix := "Pass an object by name — a parameter of the page or snippet — or put the widget inside a data view whose object it should pass."
	if len(params) > 0 {
		names := make([]string, len(params))
		for i, p := range params {
			names[i] = "$" + strings.TrimPrefix(p, "$")
		}
		fix = "Pass the parameter by name (" + strings.Join(names, ", ") + "), or put the widget inside a data view whose object it should pass."
	}
	if strings.EqualFold(w.Type, "snippetcall") {
		for _, p := range w.GetSnippetParams() {
			if strings.EqualFold(strings.TrimSpace(p.Variable), "$currentObject") {
				name := strings.TrimPrefix(p.ParamName, "$")
				out = append(out, linter.Violation{
					RuleID:   topLevelCurrentObjectRule,
					Severity: linter.SeverityError,
					Message: fmt.Sprintf("%s: snippet call `%s` passes $currentObject to parameter %s, but no data view, list or grid "+
						"surrounds it, so there is no current object — mxbuild reports CE1571 \"No argument has been selected for parameter '%s' …\"",
						label, w.Name, name, name),
					Suggestion: fix,
				})
			}
		}
	}
	for a := w.GetAction(); a != nil; a = a.ThenAction {
		if a.Type != "microflow" && a.Type != "nanoflow" {
			continue
		}
		for _, arg := range a.Args {
			if s, ok := arg.Value.(string); ok && strings.EqualFold(strings.TrimSpace(s), "$currentObject") {
				out = append(out, linter.Violation{
					RuleID:   topLevelCurrentObjectRule,
					Severity: linter.SeverityError,
					Message: fmt.Sprintf("%s: `%s` passes $currentObject to parameter %s of its %s call %s, but no data view, list or grid "+
						"surrounds it, so there is no current object — mxbuild reports CE0117 \"Error(s) in expression.\"",
						label, w.Name, arg.Name, a.Type, a.Target),
					Suggestion: fix,
				})
			}
		}
	}
	return out
}

func isPluggableWidgetType(t string) bool {
	t = strings.ToLower(t)
	return t == "pluggablewidget" || t == "customwidget"
}
