// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// createObjectShowPageRule is the rule ID for "`create object … then show page`
// to a page that cannot receive the new object".
const createObjectShowPageRule = "MDL140"

// A page action `create object E then show page T` hands the new object to T,
// which must take it in exactly one parameter. Found by check-gap sweep 10
// (f220), measured on MxBuild 11.18.0, one project per case:
//
//	T takes one E, or one generalization of E      clean
//	T takes no parameter                           CE7410
//	T takes one parameter of another entity        CE7411 "The selected page 'T' should accept a parameter of type 'E', but expects … instead."
//	T takes one Integer parameter                  CE7411
//	T takes two parameters of E                    CE1620 "The created object must be passed to exactly one parameter of the selected page."
//
// check -p and exec accepted every rejected case. A page whose parameters are
// not all known, an entity whose generalization chain cannot be read, and the
// unmeasured mixes (one E beside another parameter) are left unjudged.
func ValidateCreateObjectShowPage(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil || !programHasCreateObjectPage(prog) {
		return nil
	}
	pageParams := map[string]map[string]string{} // lower-cased page QN -> parameter -> entity QN ("" = not an object)
	scriptGen := map[string]string{}
	scriptEntities := map[string]bool{}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreatePageStmtV3:
			ps := map[string]string{}
			for _, p := range s.Parameters {
				entity := ""
				if p.Type.Kind == ast.TypeEntity && p.Type.EntityRef != nil {
					entity = qualifyIn(s.Name.Module, p.Type.EntityRef.String())
				} else if p.EntityType.Name != "" && p.Type.Kind != ast.TypeListOf {
					entity = qualifyIn(s.Name.Module, p.EntityType.String())
				}
				ps[p.Name] = entity
			}
			pageParams[strings.ToLower(s.Name.String())] = ps
		case *ast.CreateEntityStmt:
			key := strings.ToLower(s.Name.String())
			scriptEntities[key] = true
			if s.Generalization != nil {
				scriptGen[key] = qualifyIn(s.Name.Module, s.Generalization.String())
			}
		}
	}
	var lookup backend.FullBackend
	opened := false
	project := func() backend.FullBackend {
		if !opened {
			opened = true
			if open != nil {
				lookup = open()
			}
		}
		return lookup
	}
	projectLoaded := false
	params := func(page string) (map[string]string, bool) {
		if ps, ok := pageParams[strings.ToLower(page)]; ok {
			return ps, true
		}
		if !projectLoaded {
			projectLoaded = true
			loadProjectPageParams(project(), pageParams)
		}
		ps, ok := pageParams[strings.ToLower(page)]
		return ps, ok
	}
	// specializes reports whether entity is target or a specialization of it,
	// and whether the answer is certain.
	specializes := func(entity, target string) (bool, bool) {
		seen := map[string]bool{}
		for cur := entity; cur != ""; {
			key := strings.ToLower(cur)
			if strings.EqualFold(cur, target) {
				return true, true
			}
			if seen[key] {
				return false, false
			}
			seen[key] = true
			if scriptEntities[key] {
				cur = scriptGen[key]
				continue
			}
			lb, ok := project().(entityLookupBackend)
			if !ok || lb == nil {
				return false, false
			}
			ent, found := findEntityByQN(lb, cur)
			if !found {
				return false, false
			}
			cur = ent.GeneralizationRef
		}
		return false, true
	}

	var out []linter.Violation
	judge := func(kind string, doc ast.QualifiedName, w *ast.WidgetV3) {
		for _, na := range widgetAllActions(w) {
			a := na.Action
			if !strings.EqualFold(a.Type, "create") || a.Target == "" || a.ThenAction == nil ||
				!strings.EqualFold(a.ThenAction.Type, "showPage") || a.ThenAction.Target == "" || len(a.ThenAction.Args) > 0 {
				continue
			}
			created := qualifyIn(doc.Module, unquoteQualifiedName(a.Target))
			page := qualifyIn(doc.Module, unquoteQualifiedName(a.ThenAction.Target))
			ps, ok := params(page)
			if !ok {
				continue
			}
			var problem, code string
			matching, other := 0, ""
			certain := true
			for name, entity := range ps {
				if entity == "" {
					other = fmt.Sprintf("$%s, which is not an object", name)
					continue
				}
				yes, sure := specializes(created, entity)
				if !sure {
					certain = false
				}
				if yes {
					matching++
				} else {
					other = fmt.Sprintf("$%s of %s", name, entity)
				}
			}
			switch {
			case !certain:
				continue
			case len(ps) == 0:
				problem, code = fmt.Sprintf("page %s takes no parameter, so it cannot receive the created %s", page, created), "CE7410"
			case len(ps) == 1 && matching == 0:
				problem, code = fmt.Sprintf("page %s takes %s, not the created %s", page, other, created), "CE7411"
			case matching >= 2 && matching == len(ps):
				problem, code = fmt.Sprintf("page %s takes %d parameters of %s, and the created object must go to exactly one", page, matching, created), "CE1620"
			default:
				continue
			}
			out = append(out, linter.Violation{
				RuleID:   createObjectShowPageRule,
				Severity: linter.SeverityError,
				Message: fmt.Sprintf("%s %s: %s `%s`: `create object %s then show page %s` — %s; mxbuild reports %s",
					kind, doc, w.Type, w.Name, created, page, problem, code),
				Location:   linter.Location{Module: doc.Module, DocumentType: kind, DocumentName: doc.Name},
				Suggestion: fmt.Sprintf("Give %s exactly one parameter of %s (or of an entity it extends).", page, created),
			})
		}
	}
	var walk func(kind string, doc ast.QualifiedName, ws []*ast.WidgetV3)
	walk = func(kind string, doc ast.QualifiedName, ws []*ast.WidgetV3) {
		for _, w := range ws {
			if w == nil {
				continue
			}
			judge(kind, doc, w)
			walk(kind, doc, w.Children)
		}
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreatePageStmtV3:
			walk("page", s.Name, s.Widgets)
			for _, ph := range s.Placeholders {
				if ph != nil {
					walk("page", s.Name, ph.Widgets)
				}
			}
		case *ast.CreateSnippetStmtV3:
			walk("snippet", s.Name, s.Widgets)
		}
	}
	return out
}

func programHasCreateObjectPage(prog *ast.Program) bool {
	found := false
	var walk func(ws []*ast.WidgetV3)
	walk = func(ws []*ast.WidgetV3) {
		for _, w := range ws {
			if w == nil || found {
				continue
			}
			for _, na := range widgetAllActions(w) {
				if strings.EqualFold(na.Action.Type, "create") && na.Action.ThenAction != nil {
					found = true
				}
			}
			walk(w.Children)
		}
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreatePageStmtV3:
			walk(s.Widgets)
			for _, ph := range s.Placeholders {
				if ph != nil {
					walk(ph.Widgets)
				}
			}
		case *ast.CreateSnippetStmtV3:
			walk(s.Widgets)
		}
	}
	return found
}
