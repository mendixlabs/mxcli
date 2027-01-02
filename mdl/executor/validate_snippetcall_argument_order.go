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
	// Each statement's widget lists, once: a script without a snippet call has
	// nothing to judge, and listing the snippets decodes every one of them —
	// 13% of a one-microflow exec on a real app (ako/mxcli#3393).
	lists := make([][][]*ast.WidgetV3, len(prog.Statements))
	anyCall := false
	for i, stmt := range prog.Statements {
		lists[i] = snippetOrderWidgetLists(stmt)
		for _, ws := range lists[i] {
			anyCall = anyCall || hasSnippetCall(ws)
		}
	}
	if !anyCall {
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
	for i, stmt := range prog.Statements {
		for _, ws := range lists[i] {
			walk(ws)
		}
		if s, ok := stmt.(*ast.CreateSnippetStmtV3); ok {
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

// snippetOrderWidgetLists is every widget list of stmt that can hold a snippet
// call: the document a statement writes, and what an ALTER PAGE inserts or
// replaces.
func snippetOrderWidgetLists(stmt ast.Statement) [][]*ast.WidgetV3 {
	var lists [][]*ast.WidgetV3
	if _, widgets, ok := documentWidgets(stmt); ok {
		lists = append(lists, widgets)
	}
	if s, ok := stmt.(*ast.AlterPageStmt); ok {
		for _, op := range s.Operations {
			switch o := op.(type) {
			case *ast.InsertWidgetOp:
				lists = append(lists, o.Widgets)
			case *ast.ReplaceWidgetOp:
				lists = append(lists, o.NewWidgets)
			}
		}
	}
	return lists
}

func hasSnippetCall(ws []*ast.WidgetV3) bool {
	for _, w := range ws {
		if w != nil && (strings.EqualFold(w.Type, "snippetcall") || hasSnippetCall(w.Children)) {
			return true
		}
	}
	return false
}
