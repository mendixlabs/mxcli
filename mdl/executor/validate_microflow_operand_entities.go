// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// MDL130 — a microflow operand of the wrong entity, or a list where the
// activity takes an object. Check-gap sweep 5, batch A (f104 f105 f108 f120),
// and sweep 6 (f131 f141: contains and equals, by the union rule; f133: a
// returned value, list or object, of another entity than the flow declares —
// the same rule, CE0117, measured both ways).
// Measured on MxBuild 11.16.1, one flow per case, Sp.Item extends Sp.Base and
// Sp.Sub extends Sp.Item:
//
//	add / remove $O to/from a List of Sp.Item
//	    $O a Sp.Item or a Sp.Sub                       clean
//	    $O a Sp.Base, a Sp.Other, a List of Sp.Other   CE0117 "Error(s) in expression."
//	union / intersect / subtract / equals $A with $B, $A a List of Sp.Item
//	    $B a List of Sp.Item or of Sp.Sub              clean
//	    $B a List of Sp.Base or of Sp.Other            CE0024 "The type of the second variable 'B' … is not
//	                                                   (a specialization of) the type of …"
//	contains $O in $A, $A a List of Sp.Item
//	    $O a Sp.Item or a Sp.Sub                       clean
//	    $O a Sp.Base or a Sp.Other                     CE0024
//	download file $F
//	    a System.FileDocument, System.Image, or an entity extending FileDocument   clean
//	    a Sp.Item                                      CE0480 "Variable type should be of
//	                                                   'System.FileDocument' (or a specialization) …"
//
// So the item or second operand must be the list's entity or a specialization
// of it. A change of a list variable is what exec refuses (the Change object
// activity takes one object; over a list the member is stored as "List of
// M.E.Attr", CE1613), said here in exec's words.
//
// The variables judged are the flow's parameters and declarations, the objects
// it creates and the lists a database retrieve or a list operation returns; a
// name bound again is retyped at that statement. An entity whose generalization
// chain cannot be read completely is not judged.

const microflowOperandEntityRule = "MDL130"

type operandVar struct {
	entity string
	list   bool
}

func ValidateMicroflowOperandEntities(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	chains := newScriptProjectChains(prog, open)
	javaShapes := newJavaParamShapes(prog, open)
	wfContexts := newWorkflowContextLookup(prog, open)
	var out []linter.Violation
	// extends: yes when entity is target or specializes it; judged false when
	// the chain could not be read completely.
	extends := func(entity, target string) (yes, judged bool) {
		chain, complete := chains.chain(entity)
		for _, e := range chain {
			if strings.EqualFold(e, target) {
				return true, true
			}
		}
		return false, complete
	}
	check := func(kind string, name ast.QualifiedName, params []ast.MicroflowParam, ret *ast.MicroflowReturnType, body []ast.MicroflowStatement) {
		loc := linter.Location{Module: name.Module, DocumentType: kind, DocumentName: name.Name}
		report := func(msg, suggestion string) {
			out = append(out, linter.Violation{RuleID: microflowOperandEntityRule, Severity: linter.SeverityError,
				Location: loc, Message: kind + " " + name.String() + ": " + msg, Suggestion: suggestion})
		}
		vars := map[string]operandVar{}
		// prims holds the parameters and declarations of a primitive type, by
		// their type's name: the item `add` or `remove` must not be one.
		prims := map[string]string{}
		typed := func(n string, t ast.DataType) {
			n = strings.TrimPrefix(n, "$")
			delete(prims, n)
			e := astDataTypeEntity(t)
			if e == "" {
				delete(vars, n)
				if primitiveReturnKind(t.Kind) {
					prims[n] = t.Kind.String()
				}
				return
			}
			vars[n] = operandVar{entity: qualifyIn(name.Module, e), list: t.Kind == ast.TypeListOf}
		}
		for _, p := range params {
			typed(p.Name, p.Type)
		}
		get := func(n string) (operandVar, bool) {
			v, ok := vars[strings.TrimPrefix(strings.TrimSpace(n), "$")]
			return v, ok
		}
		forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
			switch st := s.(type) {
			case *ast.AddToListStmt, *ast.RemoveFromListStmt:
				item, list, verb := "", "", "add"
				if a, ok := st.(*ast.AddToListStmt); ok {
					if a.Association != "" {
						break
					}
					item, list = a.Item, a.List
				} else {
					r := st.(*ast.RemoveFromListStmt)
					if r.Association != "" {
						break
					}
					item, list, verb = r.Item, r.List, "remove"
				}
				iv, ok1 := get(item)
				lv, ok2 := get(list)
				if pk, prim := prims[strings.TrimPrefix(strings.TrimSpace(item), "$")]; prim && ok2 && lv.list {
					// check-gap sweep 14, measured on 11.18.0: a String added to a
					// list of Sp.Item is CE0117.
					report(fmt.Sprintf("`%s $%s` %s $%s: $%s is a %s, and $%s holds %s objects — mxbuild reports CE0117 "+
						"\"Error(s) in expression.\"", verb, strings.TrimPrefix(item, "$"),
						map[string]string{"add": "to", "remove": "from"}[verb], strings.TrimPrefix(list, "$"),
						strings.TrimPrefix(item, "$"), pk, strings.TrimPrefix(list, "$"), lv.entity),
						"Add an object of the list's entity; a value goes in an attribute of one.")
					break
				}
				if !ok1 || !ok2 || !lv.list {
					break
				}
				if yes, judged := extends(iv.entity, lv.entity); yes || !judged {
					break
				}
				what := "a " + iv.entity
				if iv.list {
					what = "a list of " + iv.entity
				}
				report(fmt.Sprintf("`%s $%s` %s $%s: $%s is %s, and $%s holds %s objects — the item must be that entity or a "+
					"specialization of it; mxbuild reports CE0117 \"Error(s) in expression.\"",
					verb, strings.TrimPrefix(item, "$"), map[string]string{"add": "to", "remove": "from"}[verb],
					strings.TrimPrefix(list, "$"), strings.TrimPrefix(item, "$"), what, strings.TrimPrefix(list, "$"), lv.entity),
					"Add the object to a list of its own entity (or of an entity it extends).")
			case *ast.ListOperationStmt:
				// contains takes an object as its second operand, the others a list
				// (check-gap f131 f141, measured like union on 11.16.1).
				secondIsObject := st.Operation == ast.ListOpContains
				if st.Operation != ast.ListOpUnion && st.Operation != ast.ListOpIntersect && st.Operation != ast.ListOpSubtract &&
					st.Operation != ast.ListOpEquals && st.Operation != ast.ListOpContains {
					break
				}
				a, ok1 := get(st.InputVariable)
				b, ok2 := get(st.SecondVariable)
				if !ok1 || !ok2 || !a.list || b.list == secondIsObject {
					break
				}
				if secondIsObject {
					if yes, judged := extends(b.entity, a.entity); !yes && judged {
						report(fmt.Sprintf("`contains $%s in $%s`: $%s is a %s, and $%s holds %s objects — the object must be that entity "+
							"or a specialization of it; mxbuild reports CE0024 \"The type of the second variable '%s' (%s) is not "+
							"(a specialization of) the type of …\"", strings.TrimPrefix(st.SecondVariable, "$"),
							strings.TrimPrefix(st.InputVariable, "$"), strings.TrimPrefix(st.SecondVariable, "$"), b.entity,
							strings.TrimPrefix(st.InputVariable, "$"), a.entity, strings.TrimPrefix(st.SecondVariable, "$"), b.entity),
							"Look the object up in a list of its own entity (or of an entity it extends).")
					}
					break
				}
				if yes, judged := extends(b.entity, a.entity); !yes && judged {
					op := strings.ToLower(st.Operation.String())
					report(fmt.Sprintf("`%s` of $%s (a list of %s) and $%s (a list of %s): the second list must hold %s or a "+
						"specialization of it — mxbuild reports CE0024 \"The type of the second variable '%s' (List of %s) is not "+
						"(a specialization of) the type of …\"", op, strings.TrimPrefix(st.InputVariable, "$"), a.entity,
						strings.TrimPrefix(st.SecondVariable, "$"), b.entity, a.entity, strings.TrimPrefix(st.SecondVariable, "$"), b.entity),
						"Combine lists of one entity, or put the list of the more general entity first.")
				}
			case *ast.MfSetStmt:
				// check-gap sweep 13 f245, measured on 11.18.0: a list set to a
				// list of an unrelated entity is CE0117; a list of a
				// specialization builds.
				ve, ok := st.Value.(*ast.VariableExpr)
				if !ok {
					break
				}
				t, ok1 := get(st.Target)
				v, ok2 := get(ve.Name)
				if !ok1 || !ok2 || !t.list || !v.list {
					break
				}
				yes, judged := extends(v.entity, t.entity)
				if yes || !judged {
					break
				}
				if back, backJudged := extends(t.entity, v.entity); back || !backJudged {
					break
				}
				report(fmt.Sprintf("`set $%s = $%s`: $%s is a list of %s, and $%s a list of %s — the value must hold %s or a "+
					"specialization of it; mxbuild reports CE0117 \"Error(s) in expression.\"",
					strings.TrimPrefix(st.Target, "$"), strings.TrimPrefix(ve.Name, "$"), strings.TrimPrefix(st.Target, "$"),
					t.entity, strings.TrimPrefix(ve.Name, "$"), v.entity, t.entity),
					"Set the variable to a list of its own entity, or declare a new list variable for the other one.")
			case *ast.ReturnStmt:
				// check-gap f133: the returned value must be the declared entity
				// or a specialization of it, list or object alike (CE0117).
				ve, ok := st.Value.(*ast.VariableExpr)
				if !ok || ret == nil {
					break
				}
				want := astDataTypeEntity(ret.Type)
				v, known := get(ve.Name)
				// check-gap sweep 13 f248, measured on 11.18.0: an object or a
				// list returned from a flow whose return type is a primitive
				// (Integer, String) is CE0117.
				if known && want == "" && primitiveReturnKind(ret.Type.Kind) {
					what := "an object (a " + v.entity + ")"
					if v.list {
						what = "a list (List of " + v.entity + ")"
					}
					report(fmt.Sprintf("`return $%s`: $%s is %s, but the %s returns %s — mxbuild reports CE0117 "+
						"\"Error(s) in expression.\"", strings.TrimPrefix(ve.Name, "$"), strings.TrimPrefix(ve.Name, "$"),
						what, kind, ret.Type.Kind.String()),
						"Return a value of the declared type (an attribute, count(…), …), or change the return type.")
					break
				}
				if want == "" || !known || v.list != (ret.Type.Kind == ast.TypeListOf) {
					break
				}
				want = qualifyIn(name.Module, want)
				if yes, judged := extends(v.entity, want); !yes && judged {
					what, declared := "a "+v.entity, want
					if v.list {
						what, declared = "a list of "+v.entity, "List of "+want
					}
					report(fmt.Sprintf("`return $%s`: $%s is %s, but the %s returns %s — the value must be that entity or a "+
						"specialization of it; mxbuild reports CE0117 \"Error(s) in expression.\"",
						strings.TrimPrefix(ve.Name, "$"), strings.TrimPrefix(ve.Name, "$"), what, kind, declared),
						"Return a value of the declared entity, or change the return type.")
				}
			case *ast.CallJavaActionStmt:
				// check-gap f160, measured on 11.16.1: a list given to an object
				// parameter, or an object to a list parameter, is CE0117; the
				// same shape builds.
				params := javaShapes.of(st.ActionName.String())
				for _, a := range st.Arguments {
					ve, ok := a.Value.(*ast.VariableExpr)
					if !ok {
						continue
					}
					shape, declared := params[strings.ToLower(a.Name)]
					v, known := get(ve.Name)
					if !declared || !known || shape == "" || (shape == "list") == v.list {
						continue
					}
					got, want := "an object", "a list"
					if v.list {
						got, want = "a list", "an object"
					}
					report(fmt.Sprintf("`call java action %s`: parameter %s takes %s, but $%s is %s — mxbuild reports "+
						"CE0117 \"Error(s) in expression.\"", st.ActionName, a.Name, want, strings.TrimPrefix(ve.Name, "$"), got),
						"Pass a value of the parameter's shape: one object, or a list.")
				}
			case *ast.CallWorkflowStmt:
				// check-gap f193, measured on 11.16.1: an object of another
				// entity than the workflow's context is CE1827; the context
				// entity or a specialization builds.
				arg := st.ContextVariable
				if arg == "" && len(st.Arguments) == 1 {
					if ve, ok := st.Arguments[0].Value.(*ast.VariableExpr); ok {
						arg = ve.Name
					}
				}
				v, known := get(arg)
				if !known || v.list {
					break
				}
				want := wfContexts.of(st.Workflow.String())
				if want == "" {
					break
				}
				if yes, judged := extends(v.entity, want); !yes && judged {
					report(fmt.Sprintf("`call workflow %s`: its context is %s, and $%s is a %s — mxbuild reports CE1827 "+
						"\"Object should be of type '%s' or a specialization of it.\"", st.Workflow, want,
						strings.TrimPrefix(arg, "$"), v.entity, want),
						"Pass an object of the workflow's context entity.")
				}
			case *ast.DownloadFileStmt:
				v, ok := get(st.FileDocument)
				if !ok || v.list {
					break
				}
				if yes, judged := extends(v.entity, "System.FileDocument"); !yes && judged {
					report(fmt.Sprintf("`download file $%s`: $%s is a %s, not a System.FileDocument or a specialization of one — "+
						"mxbuild reports CE0480 \"Variable type should be of 'System.FileDocument' (or a specialization), or an "+
						"external file entity.\"", st.FileDocument, st.FileDocument, v.entity),
						"Download the file document that holds the contents.")
				}
			case *ast.ChangeObjectStmt:
				v, ok := get(st.Variable)
				if ok && v.list && len(st.Changes) > 0 {
					report(fmt.Sprintf("$%s is a list (List of %s), not an object: `change $%s` would store the member as %q, which "+
						"mxbuild rejects with CE1613", st.Variable, v.entity, st.Variable, "List of "+v.entity+"."+st.Changes[0].Attribute),
						fmt.Sprintf("Retrieve the object with `retrieve $%s from … first;`, or change the list's items inside a loop.", st.Variable))
				}
			}
			for _, p := range statementProducedVars(s) {
				delete(vars, p.name)
				delete(prims, p.name)
			}
			switch st := s.(type) {
			case *ast.DeclareStmt:
				typed(st.Variable, st.Type)
			case *ast.CreateListStmt:
				// check-gap sweep 14 f261, measured on 11.18.0: an object of another
				// entity added to, or removed from, a `create list of` list is
				// CE0117, as for a declared or retrieved list.
				if st.Variable != "" && st.EntityType.Module != "" {
					vars[st.Variable] = operandVar{entity: st.EntityType.String(), list: true}
				}
			case *ast.CreateObjectStmt:
				if st.Variable != "" && st.EntityType.Module != "" {
					vars[st.Variable] = operandVar{entity: st.EntityType.String()}
				}
			case *ast.RetrieveStmt:
				if st.StartVariable == "" && st.Source.Module != "" && st.Variable != "" {
					vars[st.Variable] = operandVar{entity: st.Source.String(), list: !st.First}
				}
			case *ast.ListOperationStmt:
				switch st.Operation {
				case ast.ListOpUnion, ast.ListOpIntersect, ast.ListOpSubtract:
					if a, ok := get(st.InputVariable); ok && a.list && st.OutputVariable != "" {
						vars[st.OutputVariable] = a
					}
				}
			}
		})
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			check("microflow", s.Name, s.Parameters, s.ReturnType, s.Body)
		case *ast.CreateNanoflowStmt:
			check("nanoflow", s.Name, s.Parameters, s.ReturnType, s.Body)
		}
	}
	return out
}

// javaParamShapes answers whether a Java action's parameter takes an object or
// a list ("object", "list", or "" for anything else), from the script's
// declarations, then the project. A type-parameter parameter is "".
type javaParamShapes struct {
	script map[string]map[string]string
	open   func() backend.FullBackend
	cache  map[string]map[string]string
}

func newJavaParamShapes(prog *ast.Program, open func() backend.FullBackend) *javaParamShapes {
	j := &javaParamShapes{script: map[string]map[string]string{}, open: open, cache: map[string]map[string]string{}}
	for _, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateJavaActionStmt)
		if !ok {
			continue
		}
		ps := map[string]string{}
		for _, p := range s.Parameters {
			shape := ""
			switch {
			case p.Type.Kind == ast.TypeListOf:
				shape = "list"
			case p.Type.Kind == ast.TypeEntity && p.Type.EntityRef != nil:
				shape = "object"
			case p.Type.Kind == ast.TypeEnumeration && !p.Type.ExplicitEnum && p.Type.EnumRef != nil:
				// A bare Module.Name: the parser cannot tell an entity from an
				// enumeration, and either way the parameter takes one value,
				// not a list — the only direction this shape is checked in.
				shape = "object"
			}
			ps[strings.ToLower(p.Name)] = shape
		}
		j.script[strings.ToLower(s.Name.String())] = ps
	}
	return j
}

func (j *javaParamShapes) of(qn string) map[string]string {
	key := strings.ToLower(qn)
	if ps, ok := j.script[key]; ok {
		return ps
	}
	if ps, ok := j.cache[key]; ok {
		return ps
	}
	var ps map[string]string
	if j.open != nil {
		if b := j.open(); b != nil {
			if ja, err := b.ReadJavaActionByName(qn); err == nil && ja != nil {
				ps = map[string]string{}
				for _, p := range ja.Parameters {
					if p == nil {
						continue
					}
					shape := ""
					switch p.ParameterType.(type) {
					case *types.ListType:
						shape = "list"
					case *types.EntityType:
						shape = "object"
					}
					ps[strings.ToLower(p.Name)] = shape
				}
			}
		}
	}
	j.cache[key] = ps
	return ps
}

// workflowContextLookup answers a workflow's context entity from the script's
// declarations, then the project; "" when unknown.
type workflowContextLookup struct {
	script map[string]string
	open   func() backend.FullBackend
	stored map[string]string
	loaded bool
}

func newWorkflowContextLookup(prog *ast.Program, open func() backend.FullBackend) *workflowContextLookup {
	w := &workflowContextLookup{script: map[string]string{}, open: open}
	for _, stmt := range prog.Statements {
		if s, ok := stmt.(*ast.CreateWorkflowStmt); ok && s.ParameterEntity.String() != "." {
			w.script[strings.ToLower(s.Name.String())] = s.ParameterEntity.String()
		}
	}
	return w
}

func (w *workflowContextLookup) of(qn string) string {
	key := strings.ToLower(qn)
	if e, ok := w.script[key]; ok {
		return e
	}
	if !w.loaded {
		w.loaded = true
		w.stored = map[string]string{}
		if w.open != nil {
			if b := w.open(); b != nil {
				if h, err := NewContainerHierarchyFromBackend(b); err == nil && h != nil {
					if all, err := b.ListWorkflows(); err == nil {
						for _, wf := range all {
							if wf == nil || wf.Parameter == nil || wf.Parameter.EntityRef == "" {
								continue
							}
							name := h.GetModuleName(h.FindModuleID(wf.ContainerID)) + "." + wf.Name
							w.stored[strings.ToLower(name)] = wf.Parameter.EntityRef
						}
					}
				}
			}
		}
	}
	return w.stored[key]
}

// primitiveReturnKind is a return type that holds one primitive value, which an
// object or a list cannot be returned as.
func primitiveReturnKind(k ast.DataTypeKind) bool {
	switch k {
	case ast.TypeString, ast.TypeInteger, ast.TypeLong, ast.TypeDecimal, ast.TypeBoolean, ast.TypeDateTime:
		return true
	}
	return false
}
