// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// MDL108 reads its users from the catalog, which is the stored project: a user
// the same script creates was invisible to it (ako/mxcli#3403). Measured on
// MxBuild 11.18.0, one project per case, each with the user and the drop in
// the one script:
//
//	a new microflow calls a new microflow, which is dropped     CE1613 "The selected microflow 'Tx.U8' no longer exists."
//	a new microflow calls a stored microflow, which is dropped  CE1613
//	a new nanoflow calls a new nanoflow, which is dropped       CE1613
//	a new page's button calls a microflow, which is dropped     CE1613
//	a new page's text box binds an attribute, which is dropped  CE1613 "The selected attribute 'Tx.Ord.Note' no longer exists."
//	a new microflow's change sets an attribute, which is dropped CE1613
//
// and clean: the dropped microflow created again afterwards, the caller
// dropped first, the caller replaced by a version without the call, and the
// attribute added back. So the users are read from the script's FINAL state:
// each document as the last create left it, gone if a drop came after, and
// not judged at all if an alter touched it (its body is then not known here).

// scriptDocUsers is every document the script leaves behind that calls the
// flow target (kind "microflow" or "nanoflow") or uses the attribute
// entity.attr (kind "attribute").
func scriptDocUsers(prog *ast.Program, kind, target, entity, attr string) []referenceUser {
	type doc struct {
		kind, name string
		stmt       ast.Statement
	}
	final := map[string]*doc{}
	var order []string
	set := func(kind string, qn ast.QualifiedName, stmt ast.Statement) {
		key := kind + ":" + strings.ToLower(qn.String())
		if _, seen := final[key]; !seen {
			order = append(order, key)
		}
		final[key] = &doc{kind: kind, name: qn.String(), stmt: stmt}
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			set("microflow", s.Name, s)
		case *ast.CreateNanoflowStmt:
			set("nanoflow", s.Name, s)
		case *ast.CreatePageStmtV3:
			set("page", s.Name, s)
		case *ast.CreateSnippetStmtV3:
			set("snippet", s.Name, s)
		case *ast.DropMicroflowStmt:
			set("microflow", s.Name, nil)
		case *ast.DropNanoflowStmt:
			set("nanoflow", s.Name, nil)
		case *ast.DropPageStmt:
			set("page", s.Name, nil)
		case *ast.DropSnippetStmt:
			set("snippet", s.Name, nil)
		case *ast.AlterFlowStmt:
			k := "microflow"
			if s.Nanoflow {
				k = "nanoflow"
			}
			set(k, s.Name, nil)
		case *ast.AlterPageStmt:
			set(strings.ToLower(s.ContainerType), s.PageName, nil)
		}
	}
	var out []referenceUser
	for _, key := range order {
		d := final[key]
		if d.stmt == nil {
			continue
		}
		if docUses(d.stmt, kind, target, entity, attr) {
			out = append(out, referenceUser{kind: d.kind, name: d.name})
		}
	}
	return out
}

func docUses(stmt ast.Statement, kind, target, entity, attr string) bool {
	switch s := stmt.(type) {
	case *ast.CreateMicroflowStmt:
		return flowUses(s.Name.Module, s.Parameters, s.Body, kind, target, entity, attr)
	case *ast.CreateNanoflowStmt:
		return flowUses(s.Name.Module, s.Parameters, s.Body, kind, target, entity, attr)
	case *ast.CreatePageStmtV3:
		return widgetsUse(s.Name.Module, s.Parameters, allPageWidgets(s), kind, target, entity, attr)
	case *ast.CreateSnippetStmtV3:
		return widgetsUse(s.Name.Module, s.Parameters, s.Widgets, kind, target, entity, attr)
	}
	return false
}

func flowUses(module string, params []ast.MicroflowParam, body []ast.MicroflowStatement, kind, target, entity, attr string) bool {
	vars := map[string]string{}
	for _, p := range params {
		if p.Type.Kind == ast.TypeEntity && p.Type.EntityRef != nil {
			vars[strings.ToLower(p.Name)] = qualifyIn(module, p.Type.EntityRef.String())
		}
	}
	used := false
	setsAttr := func(varEntity string, changes []ast.ChangeItem) {
		if !strings.EqualFold(varEntity, entity) {
			return
		}
		for _, c := range changes {
			if strings.EqualFold(c.Attribute, attr) {
				used = true
			}
		}
	}
	forEachMicroflowStatement(body, func(st ast.MicroflowStatement) {
		switch n := st.(type) {
		case *ast.CallMicroflowStmt:
			used = used || kind == "microflow" && strings.EqualFold(qualifyIn(module, n.MicroflowName.String()), target)
		case *ast.CallNanoflowStmt:
			used = used || kind == "nanoflow" && strings.EqualFold(qualifyIn(module, n.NanoflowName.String()), target)
		case *ast.CreateObjectStmt:
			qn := qualifyIn(module, n.EntityType.String())
			vars[strings.ToLower(n.Variable)] = qn
			if kind == "attribute" {
				setsAttr(qn, n.Changes)
			}
		case *ast.ChangeObjectStmt:
			if kind == "attribute" {
				setsAttr(vars[strings.ToLower(strings.TrimPrefix(n.Variable, "$"))], n.Changes)
			}
		}
	})
	return used
}

func widgetsUse(module string, params []ast.PageParameter, widgets []*ast.WidgetV3, kind, target, entity, attr string) bool {
	pageParams := map[string]string{}
	for _, p := range params {
		if e := pageParameterEntity(module, p); e != "" {
			pageParams[strings.ToLower(strings.TrimPrefix(p.Name, "$"))] = e
		}
	}
	used := false
	var walk func(ws []*ast.WidgetV3, enclosing dataContext)
	walk = func(ws []*ast.WidgetV3, enclosing dataContext) {
		for _, w := range ws {
			if w == nil || used {
				continue
			}
			if kind == "microflow" || kind == "nanoflow" {
				for a := w.GetAction(); a != nil; a = a.ThenAction {
					if a.Type == kind && strings.EqualFold(qualifyIn(module, a.Target), target) {
						used = true
					}
				}
			}
			if kind == "attribute" && !enclosing.unresolved && len(enclosing.entities) > 0 {
				ctxEntity := qualifyIn(module, enclosing.entities[len(enclosing.entities)-1])
				if a := strings.TrimSpace(w.GetAttribute()); a != "" && !strings.Contains(a, "/") &&
					strings.EqualFold(ctxEntity, entity) && strings.EqualFold(a, attr) {
					used = true
				}
			}
			inner := childContext(enclosing, w.GetDataSource(), nil, pageParams)
			if t := strings.ToLower(w.Type); t == "pluggablewidget" || t == "customwidget" {
				inner = enclosing.withUnresolved()
			}
			walk(w.Children, inner)
		}
	}
	walk(widgets, dataContext{})
	return used
}
