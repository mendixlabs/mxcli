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

// Check-gap sweep 4, batch B (mdl-examples/check-gap f75 f76 f77 f78 f88 f89).
const (
	mappingValueRule      = "MDL127"
	importFromMappingRule = "MDL128"
)

// ---------------------------------------------------------------------------
// MDL127 — a mapping value the build rejects.
//
// Measured on MxBuild 11.12.6 over every JSON member type × attribute type,
// import and export, once the writer stored the member's type for a pairing
// that converts (ako/mxcli#2714; the first table here, "must match exactly",
// was measured while the writer stored the attribute's type, which made every
// conversion CE5015). A pairing builds when the types align —
//
//	JSON integer   Integer, Long
//	JSON decimal   Decimal
//	JSON boolean   Boolean
//	JSON string    String, Enumeration, DateTime
//	JSON date      DateTime
//
// — or when the mapping converts in a direction mxbuild allows: on import any
// member into a String attribute, and an integer into a Decimal; on export a
// String attribute into any member, and an Integer or Long into a decimal.
// Every other pairing fails, CE6099 on import and CE0227 on export.
//
// A value naming an attribute the entity does not have is CE1613 "The selected
// attribute 'Sp.E.Nope' no longer exists." (f76, and the export twin).
//
// Judged only where both sides are known: a JSON member of one type wherever its
// name occurs (memberPrimitiveType), an attribute of a measured type. A value
// that goes through a converter microflow is not judged — the converter's
// parameter is what meets the JSON.

type mappingAttr struct {
	kind  string // as astAttributeKind / attributeKind spell it
	found bool   // the attribute exists
	known bool   // the entity's members could be read
}

// mappingAttrResolver answers an entity attribute's type from the script's
// declarations, then the project, through generalizations.
type mappingAttrResolver struct {
	script  map[string]*ast.CreateEntityStmt // lower-cased QN
	altered map[string]bool
	added   map[string]map[string]string // lower-cased QN -> lower attr -> kind
	open    func() backend.FullBackend
	b       entityLookupBackend
	opened  bool
}

func newMappingAttrResolver(prog *ast.Program, open func() backend.FullBackend) *mappingAttrResolver {
	r := &mappingAttrResolver{script: map[string]*ast.CreateEntityStmt{}, altered: map[string]bool{},
		added: map[string]map[string]string{}, open: open}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEntityStmt:
			r.script[strings.ToLower(s.Name.String())] = s
		case *ast.AlterEntityStmt:
			key := strings.ToLower(s.Name.String())
			if s.Operation == ast.AlterEntityAddAttribute && s.Attribute != nil {
				if r.added[key] == nil {
					r.added[key] = map[string]string{}
				}
				r.added[key][strings.ToLower(s.Attribute.Name)] = astAttributeKind(s.Attribute.Type)
				continue
			}
			r.altered[key] = true
		}
	}
	return r
}

func (r *mappingAttrResolver) project() entityLookupBackend {
	if !r.opened {
		r.opened = true
		if r.open != nil {
			if b := r.open(); b != nil {
				r.b, _ = b.(entityLookupBackend)
			}
		}
	}
	return r.b
}

func (r *mappingAttrResolver) attr(entity, name string) mappingAttr {
	lname := strings.ToLower(name)
	seen := map[string]bool{}
	for cur := entity; cur != ""; {
		key := strings.ToLower(cur)
		if seen[key] || r.altered[key] {
			return mappingAttr{}
		}
		seen[key] = true
		if k, ok := r.added[key][lname]; ok {
			return mappingAttr{kind: k, found: true, known: true}
		}
		if decl := r.script[key]; decl != nil {
			for _, a := range decl.Attributes {
				if strings.EqualFold(a.Name, name) {
					return mappingAttr{kind: astAttributeKind(a.Type), found: true, known: true}
				}
			}
			cur = ""
			if decl.Generalization != nil {
				cur = qualifyIn(decl.Name.Module, decl.Generalization.String())
			}
			continue
		}
		b := r.project()
		if b == nil {
			return mappingAttr{}
		}
		ent, ok := findEntityByQN(b, cur)
		if !ok || ent == nil {
			return mappingAttr{}
		}
		for _, a := range ent.Attributes {
			if a != nil && strings.EqualFold(a.Name, name) {
				return mappingAttr{kind: attributeKind(a.Type), found: true, known: true}
			}
		}
		cur = ent.GeneralizationRef
	}
	return mappingAttr{known: true}
}

// mappingValueAccepted is the measured table: may a JSON value of type json meet
// an attribute of type attr, on import or (export) on export. ok is false where
// either side was not measured.
func mappingValueAccepted(json, attr string, export bool) (accepted, ok bool) {
	switch attr {
	case "String", "Integer", "Long", "Decimal", "Boolean", "DateTime", "Enumeration":
	default:
		return false, false
	}
	switch json {
	case "Integer", "Decimal", "Boolean", "String", "DateTime":
	default:
		return false, false
	}
	if mappingTypesAlign(json, attr) || attr == "String" {
		return true, true
	}
	if export {
		return json == "Decimal" && (attr == "Integer" || attr == "Long"), true
	}
	return json == "Integer" && attr == "Decimal", true
}

func ValidateMappingValues(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	samples := map[string]string{}
	for _, stmt := range prog.Statements {
		if s, ok := stmt.(*ast.CreateJsonStructureStmt); ok {
			samples[s.Name.String()] = s.JsonSnippet
		}
	}
	elemsOf := func(ref ast.QualifiedName) []*types.JsonElement {
		if sample, ok := samples[ref.String()]; ok {
			elems, _ := types.BuildJsonElementsFromSnippet(sample, nil, nil)
			return elems
		}
		if open != nil {
			if b := open(); b != nil {
				if js, err := b.GetJsonStructureByQualifiedName(ref.Module, ref.Name); err == nil && js != nil {
					return js.Elements
				}
			}
		}
		return nil
	}
	r := newMappingAttrResolver(prog, open)
	var out []linter.Violation
	judge := func(kind string, mapping ast.QualifiedName, entity, attr, member string, elems []*types.JsonElement) {
		if entity == "" || attr == "" || member == "" {
			return
		}
		loc := linter.Location{Module: mapping.Module, DocumentType: kind, DocumentName: mapping.Name}
		a := r.attr(entity, attr)
		if !a.known {
			return
		}
		if !a.found {
			out = append(out, linter.Violation{RuleID: mappingValueRule, Severity: linter.SeverityError, Location: loc,
				Message: fmt.Sprintf("%s %s maps %s to the attribute %s.%s, which the entity does not have — mxbuild reports "+
					"CE1613 \"The selected attribute '%s.%s' no longer exists.\"", kind, mapping, member, entity, attr, entity, attr),
				Suggestion: "Name an attribute of " + entity + " (or an entity it extends)."})
			return
		}
		json := memberPrimitiveType(elems, member)
		export := kind == "export mapping"
		accepted, judged := mappingValueAccepted(json, a.kind, export)
		if !judged || accepted {
			return
		}
		code, converts := "CE6099", "An import mapping converts any value into a String attribute, and an integer into a Decimal"
		if export {
			code, converts = "CE0227", "An export mapping converts a String attribute into any member, and an Integer or Long into a decimal"
		}
		out = append(out, linter.Violation{RuleID: mappingValueRule, Severity: linter.SeverityError, Location: loc,
			Message: fmt.Sprintf("%s %s maps the JSON %s value %s to %s.%s, %s — mxbuild reports %s, the attribute's type "+
				"not being compatible with the schema's. %s; otherwise the types must match.",
				kind, mapping, strings.ToLower(json), member, entity, attr, withAn(a.kind), code, converts),
			Suggestion: "Give the attribute a type the JSON value converts to, or convert it in a microflow (`attr = Module.Convert(json)`)."})
	}
	for _, stmt := range prog.Statements {
		switch m := stmt.(type) {
		case *ast.CreateImportMappingStmt:
			if m.RootElement == nil || m.SchemaKind != "JSON_STRUCTURE" || m.SchemaRef.Module == "" {
				continue
			}
			elems := elemsOf(m.SchemaRef)
			var walk func(e *ast.ImportMappingElementDef, entity string)
			walk = func(e *ast.ImportMappingElementDef, entity string) {
				if e.Entity != "" {
					entity = qualifyIn(m.Name.Module, e.Entity)
				} else if e.Attribute != "" && e.Converter == "" {
					judge("import mapping", m.Name, entity, e.Attribute, e.JsonName, elems)
				}
				for _, c := range e.Children {
					if c != nil {
						walk(c, entity)
					}
				}
			}
			walk(m.RootElement, "")
		case *ast.CreateExportMappingStmt:
			if m.RootElement == nil || m.SchemaKind != "JSON_STRUCTURE" || m.SchemaRef.Module == "" {
				continue
			}
			elems := elemsOf(m.SchemaRef)
			var walk func(e *ast.ExportMappingElementDef, entity string)
			walk = func(e *ast.ExportMappingElementDef, entity string) {
				if e.Entity != "" {
					entity = qualifyIn(m.Name.Module, e.Entity)
				} else if e.Attribute != "" && e.Converter == "" {
					judge("export mapping", m.Name, entity, e.Attribute, e.JsonName, elems)
				}
				for _, c := range e.Children {
					if c != nil {
						walk(c, entity)
					}
				}
			}
			walk(m.RootElement, "")
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// MDL128 — `import from mapping` fed something that is not text (f78).
//
// Measured on MxBuild 11.16.1: a String or a System.FileDocument builds; an
// Integer, a list or an object of an ordinary entity is CE0239 "Variable should
// be a string or a specialization of type 'System.FileDocument' or
// 'System.HttpMessage', but is …". The variable's type comes from the flow's
// parameters and declarations; an object is judged through its generalization
// chain, and one whose chain cannot be read completely is not judged.

func ValidateImportFromMappingInputs(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	chains := newScriptProjectChains(prog, open)
	var out []linter.Violation
	judge := func(kind string, name ast.QualifiedName, params []ast.MicroflowParam, body []ast.MicroflowStatement) {
		vars := map[string]ast.DataType{}
		for _, p := range params {
			vars[p.Name] = p.Type
		}
		forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
			switch st := s.(type) {
			case *ast.DeclareStmt:
				vars[st.Variable] = st.Type
			case *ast.ImportFromMappingStmt:
				t, ok := vars[strings.TrimPrefix(st.SourceVariable, "$")]
				if !ok {
					return
				}
				what := ""
				switch {
				case t.Kind == ast.TypeString:
					return
				case t.Kind == ast.TypeListOf:
					what = "a list"
				case t.EntityRef != nil:
					entity := qualifyIn(name.Module, t.EntityRef.String())
					chain, complete := chains.chain(entity)
					for _, e := range chain {
						if strings.EqualFold(e, "System.FileDocument") || strings.EqualFold(e, "System.HttpMessage") {
							return
						}
					}
					if !complete {
						return
					}
					what = "a " + entity
				case t.Kind == ast.TypeInteger || t.Kind == ast.TypeLong || t.Kind == ast.TypeDecimal ||
					t.Kind == ast.TypeBoolean || t.Kind == ast.TypeDateTime:
					what = withAn(t.Kind.String())
				default:
					return
				}
				out = append(out, linter.Violation{RuleID: importFromMappingRule, Severity: linter.SeverityError,
					Location: linter.Location{Module: name.Module, DocumentType: kind, DocumentName: name.Name},
					Message: fmt.Sprintf("%s %s: import from mapping %s reads $%s, which is %s — an import mapping reads text: "+
						"a String or a System.FileDocument (or HttpMessage) specialization; mxbuild reports CE0239",
						kind, name, st.Mapping, strings.TrimPrefix(st.SourceVariable, "$"), what),
					Suggestion: "Pass the JSON text: a String variable, or the file document holding it."})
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

// ---------------------------------------------------------------------------
// Snippet call parameters (f88, f89), in the page walk.
//
// Measured on MxBuild 11.16.1, a snippet with ($I: Sp.Item), Sp.Item extends
// Sp.Base, Sp.Sub extends Sp.Item: passing a Sp.Item or a Sp.Sub builds; a
// Sp.Base (a generalization) or an unrelated entity is CE0115 "The arguments
// that are passed to snippet … do not match the expected parameters". A
// parameter left out is legal exactly when the data context supplies its entity
// — exec refuses it otherwise (buildSnippetCallParams); this is that refusal, in
// check, with exec's words.

type snippetParamDecl struct {
	name, entity, primitive string
}

func (v *attributeScopeValidator) snippetParams(qn string) ([]snippetParamDecl, bool) {
	if v.snippetSigs == nil {
		v.snippetSigs = map[string][]snippetParamDecl{}
		if v.sc != nil {
			for name, decl := range v.sc.snippetDecls {
				var ps []snippetParamDecl
				for _, p := range decl.Parameters {
					d := snippetParamDecl{name: p.Name}
					if e := p.EntityType.String(); e != "" && e != "." {
						d.entity = e
					} else {
						d.primitive = p.Type.Kind.String()
					}
					ps = append(ps, d)
				}
				v.snippetSigs[strings.ToLower(name)] = ps
			}
		}
		if ctx := v.pb.ctx; ctx != nil && ctx.Backend != nil {
			if h, err := getHierarchy(ctx); err == nil && h != nil {
				if all, err := ctx.Backend.ListSnippets(); err == nil {
					for _, s := range all {
						if s == nil {
							continue
						}
						key := strings.ToLower(h.GetQualifiedName(s.ContainerID, s.Name))
						if _, scripted := v.snippetSigs[key]; scripted || key == "" {
							continue
						}
						var ps []snippetParamDecl
						for _, p := range s.Parameters {
							if p != nil {
								ps = append(ps, snippetParamDecl{name: p.Name, entity: p.EntityName, primitive: p.Type})
							}
						}
						v.snippetSigs[key] = ps
					}
				}
			}
		}
	}
	ps, ok := v.snippetSigs[strings.ToLower(qn)]
	return ps, ok
}

// entityExtends reports whether child is entity or a specialization of it, and
// whether the chain could be read completely.
func (v *attributeScopeValidator) entityExtends(child, entity string) (yes, complete bool) {
	chain, complete := scriptGeneralizationChain(v.pb.ctx, v.sc, child)
	for _, e := range chain {
		if strings.EqualFold(e, entity) {
			return true, true
		}
	}
	return false, complete
}

func (v *attributeScopeValidator) checkSnippetCallParams(w *ast.WidgetV3, enclosing dataContext) {
	if !strings.EqualFold(w.Type, "snippetcall") {
		return
	}
	qn, _ := w.Properties["Snippet"].(string)
	if qn == "" {
		return
	}
	params, ok := v.snippetParams(qn)
	if !ok || len(params) == 0 {
		return
	}
	supplied := map[string]string{}
	for _, p := range w.GetSnippetParams() {
		supplied[strings.ToLower(strings.TrimPrefix(p.ParamName, "$"))] = p.Variable
	}
	for _, d := range params {
		arg, given := supplied[strings.ToLower(d.name)]
		if !given {
			if d.primitive != "" && d.entity == "" {
				v.errs = append(v.errs, fmt.Sprintf("snippet %s requires parameter $%s — add Params: (%s = $<variable>) to the SNIPPETCALL, "+
					"passing a page parameter, page variable or snippet parameter of that type", qn, d.name, d.name))
				continue
			}
			if enclosing.unresolved || d.entity == "" {
				continue
			}
			supplies := false
			for _, e := range enclosing.entities {
				if yes, _ := v.entityExtends(e, d.entity); yes {
					supplies = true
				}
				if yes, _ := v.entityExtends(d.entity, e); yes {
					supplies = true
				}
			}
			if !supplies {
				v.errs = append(v.errs, fmt.Sprintf("snippet %s requires parameter $%s — add Params: (%s = $<variable>) to the SNIPPETCALL, "+
					"or place the call inside a data context of %s so the parameter is satisfied from it", qn, d.name, d.name, d.entity))
			}
			continue
		}
		if d.entity == "" || isContextArgument(arg) {
			continue
		}
		argEntity := v.paramEntity(strings.TrimPrefix(arg, "$"))
		if argEntity == "" {
			// `$dataView1` names a data container, not a variable. exec stores
			// it as a bare widget reference, a form no Studio Pro-authored
			// snippet call has, and MxBuild 11.18.0 rejects it with CE0115
			// whether the container holds the parameter's entity or another
			// (check-gap sweep 10 f221). `$currentObject` and the page
			// parameter the container shows were measured clean.
			if container, ok := v.containerEntities[strings.ToLower(strings.TrimPrefix(arg, "$"))]; ok {
				v.errs = append(v.errs, fmt.Sprintf("snippetcall `%s`: %s names the data container `%s` (a %s), not a variable — "+
					"a snippet argument cannot name a widget, and mxbuild reports CE0115 \"The arguments that are passed to snippet … "+
					"do not match the expected parameters\" whatever its entity. Pass $currentObject for the enclosing container's "+
					"object, or the page parameter the container shows", w.Name, arg, strings.TrimPrefix(arg, "$"), container))
			}
			continue
		}
		yes, complete := v.entityExtends(argEntity, d.entity)
		if yes || !complete {
			continue
		}
		v.errs = append(v.errs, fmt.Sprintf("snippetcall `%s`: snippet %s's parameter $%s is a %s, but %s is a %s — the argument "+
			"must be that entity or a specialization of it; mxbuild reports CE0115 \"The arguments that are passed to snippet … "+
			"do not match the expected parameters\"", w.Name, qn, d.name, d.entity, arg, argEntity))
	}
}
