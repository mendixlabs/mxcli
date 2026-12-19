// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// showPageArgTypeRule is the rule ID for "`show page` passes a value the page
// parameter cannot take".
const showPageArgTypeRule = "MDL119"

// A `show page P(Param = $X)` argument must be an object of the page parameter's
// entity or a specialization of it. Found by the check-gap parity sweep (f16),
// measured on MxBuild 11.16.1, one flow per case:
//
//	the parameter's entity, or a specialization of it    clean
//	an unrelated entity                                  CE0117 "Error(s) in expression."
//	a generalization of the parameter's entity           CE0117
//	a list of the right entity                           CE0117
//	a String                                             CE0117
//
// check and exec accepted every rejected case. Judged only when the argument is a
// bare variable whose type the flow states (an entity, list or primitive parameter,
// or a created object), the page parameter is an object parameter of a page the
// script or the project has, and, for an entity, its generalization chain can be
// read completely.
func ValidateShowPageArgumentTypes(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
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
	// specializes reports whether entity is target or a specialization of it, and
	// whether the answer is certain.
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
	judge := func(kind string, flow ast.QualifiedName, flowParams []ast.MicroflowParam, body []ast.MicroflowStatement) {
		type varType struct {
			entity string // the object's entity
			what   string // "a list of …" / "a String" when not an object
		}
		vars := map[string]varType{}
		for _, p := range flowParams {
			switch {
			case p.Type.Kind == ast.TypeEntity && p.Type.EntityRef != nil:
				vars[p.Name] = varType{entity: qualifyIn(flow.Module, p.Type.EntityRef.String())}
			case p.Type.Kind == ast.TypeListOf && p.Type.EntityRef != nil:
				vars[p.Name] = varType{what: "a list of " + p.Type.EntityRef.String()}
			default:
				if name := primitiveTypeName(p.Type.Kind); name != "" {
					vars[p.Name] = varType{what: "a " + name}
				}
			}
		}
		forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
			if c, ok := s.(*ast.CreateObjectStmt); ok && c.Variable != "" && c.EntityType.Name != "" {
				vars[c.Variable] = varType{entity: qualifyIn(flow.Module, c.EntityType.String())}
				return
			}
			sp, ok := s.(*ast.ShowPageStmt)
			if !ok || sp.PageName.Name == "" {
				return
			}
			page := qualifyIn(flow.Module, sp.PageName.String())
			ps, known := params(page)
			if !known {
				return
			}
			for _, a := range sp.Arguments {
				ve, isVar := a.Value.(*ast.VariableExpr)
				target := ps[a.ParamName]
				if !isVar || target == "" {
					continue
				}
				vt, typed := vars[ve.Name]
				if !typed {
					continue
				}
				got := vt.what
				if vt.entity != "" {
					ok, certain := specializes(vt.entity, target)
					if ok || !certain {
						continue
					}
					got = "an object of " + vt.entity
				}
				out = append(out, linter.Violation{
					RuleID:   showPageArgTypeRule,
					Severity: linter.SeverityError,
					Message: fmt.Sprintf("%s %s: `show page %s(%s = $%s)` passes %s, but the parameter takes an object of %s "+
						"or a specialization — mxbuild reports CE0117 \"Error(s) in expression.\"",
						kind, flow, page, a.ParamName, ve.Name, got, target),
					Location:   linter.Location{Module: flow.Module, DocumentType: kind, DocumentName: flow.Name},
					Suggestion: fmt.Sprintf("Pass an object of %s (or of an entity that extends it).", target),
				})
			}
		})
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			judge("microflow", s.Name, s.Parameters, s.Body)
		case *ast.CreateNanoflowStmt:
			judge("nanoflow", s.Name, s.Parameters, s.Body)
		}
	}
	return out
}

// primitiveTypeName names a primitive parameter type for a message; "" otherwise.
func primitiveTypeName(k ast.DataTypeKind) string {
	switch k {
	case ast.TypeString:
		return "String"
	case ast.TypeInteger:
		return "Integer"
	case ast.TypeLong:
		return "Long"
	case ast.TypeDecimal:
		return "Decimal"
	case ast.TypeBoolean:
		return "Boolean"
	case ast.TypeDateTime:
		return "DateTime"
	}
	return ""
}

// loadProjectPageParams adds the project's pages to into: each object parameter
// with its entity, any other parameter with "". A page the script already declares
// keeps the script's parameters.
func loadProjectPageParams(b backend.FullBackend, into map[string]map[string]string) {
	loadProjectPageParamsWhere(b, into, nil)
}

// loadProjectPageParamsWhere is loadProjectPageParams keeping only the
// parameters keep accepts (all of them when keep is nil). A page whose
// parameters are all dropped is still added, with none, so it reads as found.
func loadProjectPageParamsWhere(b backend.FullBackend, into map[string]map[string]string, keep func(*pages.PageParameter) bool) {
	if b == nil {
		return
	}
	h, err := NewContainerHierarchyFromBackend(b)
	if err != nil || h == nil {
		return
	}
	pgs, err := b.ListPages()
	if err != nil {
		return
	}
	for _, p := range pgs {
		if p == nil {
			continue
		}
		mod := h.GetModuleName(h.FindModuleID(p.ContainerID))
		if mod == "" {
			continue
		}
		key := strings.ToLower(mod + "." + p.Name)
		if _, scripted := into[key]; scripted {
			continue
		}
		ps := map[string]string{}
		for _, pp := range p.Parameters {
			if pp != nil && (keep == nil || keep(pp)) {
				ps[pp.Name] = pp.EntityName
			}
		}
		into[key] = ps
	}
}
