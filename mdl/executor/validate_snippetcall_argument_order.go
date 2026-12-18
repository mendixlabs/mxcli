// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"errors"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// validateSnippetCallArgumentOrder is exec's buildSnippetCallParams refusal of
// an argument the called snippet does not declare, judged in SCRIPT ORDER: exec
// builds each call against the snippet as it is when that statement runs, the
// stored one or the last CREATE OR MODIFY SNIPPET before it. The other snippet
// call checks read the script's declaration wherever it stands, so a page that
// passed `L = $L` before the statement adding $L passed check, and exec — then
// dropping the argument — wrote a call mxbuild refuses with CE1571
// (ako/mxcli#3175).
//
// A snippet neither stored nor declared earlier is left alone: what it is
// cannot be told here, and a missing snippet has checks of its own.
func validateSnippetCallArgumentOrder(ctx *ExecContext, prog *ast.Program) []error {
	if prog == nil {
		return nil
	}
	sigs := map[string][]string{}
	if ctx != nil && ctx.Connected() {
		if h, err := getHierarchy(ctx); err == nil && h != nil {
			if all, err := ctx.Backend.ListSnippets(); err == nil {
				for _, s := range all {
					if s == nil {
						continue
					}
					var names []string
					for _, p := range s.Parameters {
						if p != nil {
							names = append(names, p.Name)
						}
					}
					sigs[strings.ToLower(h.GetQualifiedName(s.ContainerID, s.Name))] = names
				}
			}
		}
	}
	var errs []error
	var walk func(ws []*ast.WidgetV3)
	walk = func(ws []*ast.WidgetV3) {
		for _, w := range ws {
			if w == nil {
				continue
			}
			if strings.EqualFold(w.Type, "snippetcall") {
				qn, _ := w.Properties["Snippet"].(string)
				if names, known := sigs[strings.ToLower(qn)]; known {
					for _, p := range w.GetSnippetParams() {
						if !containsFold(names, strings.TrimPrefix(p.ParamName, "$")) {
							errs = append(errs, errors.New(snippetCallUnknownArgumentMessage(w.Name, qn, p.ParamName)))
						}
					}
				}
			}
			walk(w.Children)
		}
	}
	for _, stmt := range prog.Statements {
		if _, widgets, ok := documentWidgets(stmt); ok {
			walk(widgets)
		}
		switch s := stmt.(type) {
		case *ast.AlterPageStmt:
			for _, op := range s.Operations {
				switch o := op.(type) {
				case *ast.InsertWidgetOp:
					walk(o.Widgets)
				case *ast.ReplaceWidgetOp:
					walk(o.NewWidgets)
				}
			}
		case *ast.CreateSnippetStmtV3:
			// Its own calls were judged above, against what came before it; the
			// statements after it see its parameters.
			var names []string
			for _, p := range s.Parameters {
				names = append(names, strings.TrimPrefix(p.Name, "$"))
			}
			sigs[strings.ToLower(s.Name.String())] = names
		}
	}
	return errs
}
