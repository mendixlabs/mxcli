// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ValidatePageUndefinedVariables is MDL098 for pages and snippets: a widget
// expression or a database source's XPath reads `$name`, and nothing in the
// document defines it (ako/mxcli#3398, ako/mxcli#3401). Measured on MxBuild
// 11.18.0, one project per case:
//
//	container (dynamicclasses: $Nope)                          CE0117 "Error(s) in expression."
//	container (visible: $Nope)                                 CE0117
//	list view, data grid, gallery: database … where [Nr = $Nope]   CE0161 "Error(s) in XPath constraint."
//	the same list view in a snippet                            CE0161
//
// and clean: a page or snippet parameter in either place, `$Ord/Nr` in a
// `where`, a data container's name two containers down, `$currentObject` in a
// nested list's `where`, and a `'[%CurrentDateTime%]'` token.
//
// A name counts as defined when the document has a parameter or a variable of
// that name, when ANY widget of the document has it (where the name is in scope
// is MDL-BUTTON02's question, not this one's), or when it is one of Mendix's
// implicit names. $currentUser is refused in both places on 11.18.0 but is
// left alone here: this rule is for a name defined nowhere.
func ValidatePageUndefinedVariables(prog *ast.Program) []linter.Violation {
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		label, widgets, ok := documentWidgets(stmt)
		if !ok {
			continue
		}
		defined := map[string]bool{}
		var params []ast.PageParameter
		var vars []ast.PageVariable
		switch s := stmt.(type) {
		case *ast.CreatePageStmtV3:
			params, vars = s.Parameters, s.Variables
		case *ast.CreateSnippetStmtV3:
			params, vars = s.Parameters, s.Variables
		}
		for _, p := range params {
			defined[strings.ToLower(strings.TrimPrefix(p.Name, "$"))] = true
		}
		for _, v := range vars {
			defined[strings.ToLower(strings.TrimPrefix(v.Name, "$"))] = true
		}
		forEachWidgetV3(widgets, func(w *ast.WidgetV3) {
			if w.Name != "" {
				defined[strings.ToLower(w.Name)] = true
			}
		})
		known := func(name string) bool {
			key := strings.ToLower(name)
			return defined[key] || implicitVariables[key] || microflowOnlyVariables[key]
		}
		reported := map[string]bool{}
		flag := func(w *ast.WidgetV3, slot, src, name, code string) {
			if known(name) || reported[strings.ToLower(name)] {
				return
			}
			reported[strings.ToLower(name)] = true
			out = append(out, linter.Violation{
				RuleID:   undefinedVariableRule,
				Severity: linter.SeverityError,
				Message: fmt.Sprintf("%s: %s `%s` reads $%s in its %s `%s`, but the %s has no parameter, variable or widget of that name — mxbuild reports %s",
					label, w.Type, w.Name, name, slot, strings.TrimSpace(src), strings.SplitN(label, " ", 2)[0], code),
				Suggestion: fmt.Sprintf("Check the spelling, or add $%s as a parameter or variable of the %s.", name, strings.SplitN(label, " ", 2)[0]),
			})
		}
		forEachWidgetV3(widgets, func(w *ast.WidgetV3) {
			for _, kv := range widgetExpressionTexts(w) {
				slot := map[string]string{"VisibleIf": "visible condition", "EditableIf": "editable condition",
					"Editable": "editable condition", "DynamicClasses": "dynamic classes"}[kv[0]]
				if slot == "" {
					continue
				}
				for _, n := range sourceVariableNames(kv[1]) {
					flag(w, slot, kv[1], n, "CE0117 \"Error(s) in expression.\"")
				}
			}
			if ds := w.GetDataSource(); ds != nil && strings.EqualFold(ds.Type, "database") && ds.Where != "" {
				for _, n := range sourceVariableNames(ds.Where) {
					flag(w, "data source XPath", ds.Where, n, "CE0161 \"Error(s) in XPath constraint.\"")
				}
			}
		})
	}
	return out
}

// sourceVariableNames is every `$name` an expression or XPath text reads,
// outside string literals, without the path that follows it.
func sourceVariableNames(src string) []string {
	var out []string
	inString := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == '\'' {
			inString = !inString
			continue
		}
		if inString || c != '$' {
			continue
		}
		j := i + 1
		for j < len(src) && isExprIdentByte(src[j]) {
			j++
		}
		if j > i+1 {
			out = append(out, src[i+1:j])
		}
		i = j - 1
	}
	return out
}

// forEachWidgetV3 visits every widget of a tree, parents first.
func forEachWidgetV3(ws []*ast.WidgetV3, visit func(*ast.WidgetV3)) {
	for _, w := range ws {
		if w == nil {
			continue
		}
		visit(w)
		forEachWidgetV3(w.Children, visit)
	}
}
