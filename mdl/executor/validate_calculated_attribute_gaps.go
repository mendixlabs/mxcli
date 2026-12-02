// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// MDL131 — a calculated attribute exec refuses or the build rejects.
// Check-gap sweep 5, batch B (f99 f100 f119 f125):
//
//   - on a non-persistent entity: exec refuses it (f99).
//   - a calculation microflow whose signature does not fit: exec refuses it
//     (resolveCalculatedValue; mxbuild reports CE7247) (f100).
//   - a calculation microflow the script creates only later: exec cannot find
//     it when it writes the attribute and refuses (f125). The entity has to
//     exist before a microflow can take it, so the attribute is added after the
//     microflow with `alter entity … add attribute`.
//   - an index on a calculated attribute: MxBuild 11.16.1 reports CE0083 "Index
//     cannot contain attribute 'N' of which the value is computed by a
//     microflow." (f119).
//
// The statements are walked in order, as exec runs them. A microflow's
// signature comes from the script when the script created it earlier, else
// from the project; one known to neither is not judged.

const calculatedAttributeRule = "MDL131"

func projectFlowSignaturesFrom(b backend.FullBackend) map[string]*flowSignature {
	out := map[string]*flowSignature{}
	if b == nil {
		return out
	}
	h, err := NewContainerHierarchyFromBackend(b)
	if err != nil || h == nil {
		return out
	}
	mfs, err := b.ListMicroflows()
	if err != nil {
		return out
	}
	for _, mf := range mfs {
		if mf == nil {
			continue
		}
		if qn := h.GetQualifiedName(mf.ContainerID, mf.Name); qn != "" {
			out[strings.ToLower(qn)] = sdkFlowSignature(mf.Parameters, mf.ReturnType)
		}
	}
	return out
}

// calculationSignatureProblem is exec's refusal of a calculation microflow's
// signature (resolveCalculatedValue), or "".
func calculationSignatureProblem(sig *flowSignature, mfQN, entityQN, attr string, attrType ast.DataType) string {
	switch len(sig.Params) {
	case 0:
	case 1:
		p := sig.Params[0]
		if !p.Object || p.List {
			kind := p.Kind
			if p.List {
				kind = "list"
			}
			if kind == "" {
				return ""
			}
			return fmt.Sprintf("attribute '%s': calculation microflow '%s' takes a %s parameter; it must take the owning entity '%s' (or no parameter at all)",
				attr, mfQN, kind, entityQN)
		}
		if p.Entity != "" && !strings.EqualFold(p.Entity, entityQN) {
			return fmt.Sprintf("attribute '%s': calculation microflow '%s' takes a parameter of type '%s'; it must take the owning entity '%s' (mxbuild reports this as CE7247)",
				attr, mfQN, p.Entity, entityQN)
		}
	default:
		return fmt.Sprintf("attribute '%s': calculation microflow '%s' takes %d parameters; a calculated attribute passes at most the owning entity '%s'",
			attr, mfQN, len(sig.Params), entityQN)
	}
	want := calculatedReturnTypeName(attrType)
	if want == "" || sig.ReturnKind == ast.TypeUnknown {
		return ""
	}
	got := sig.ReturnKind.String()
	if sig.ReturnKind == ast.TypeVoid {
		got = "Void"
	}
	if sig.ReturnKind == ast.TypeEntity || sig.ReturnKind == ast.TypeListOf {
		got = sig.ReturnName
	}
	if returnTypeSatisfies(got, want) {
		return ""
	}
	return fmt.Sprintf("attribute '%s': calculation microflow '%s' returns %s; the attribute is %s, and Mendix requires the return type to match",
		attr, mfQN, got, want)
}

func ValidateCalculatedAttributes(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	hasCalc := false
	createdAt := map[string]int{} // lower-cased flow QN -> first statement index creating it
	for i, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEntityStmt:
			for _, a := range s.Attributes {
				hasCalc = hasCalc || a.Calculated
			}
		case *ast.AlterEntityStmt:
			hasCalc = hasCalc || (s.Attribute != nil && s.Attribute.Calculated) || s.Calculated || s.Operation == ast.AlterEntityAddIndex
		case *ast.CreateMicroflowStmt:
			if _, seen := createdAt[strings.ToLower(s.Name.String())]; !seen {
				createdAt[strings.ToLower(s.Name.String())] = i
			}
		}
	}
	if !hasCalc {
		return nil
	}
	var project backend.FullBackend
	opened := false
	proj := func() backend.FullBackend {
		if !opened {
			opened = true
			if open != nil {
				project = open()
			}
		}
		return project
	}
	var projectSigs map[string]*flowSignature
	scriptSigs := map[string]*flowSignature{}
	decls := map[string]*ast.CreateEntityStmt{}
	calcAttrs := map[string]map[string]bool{} // lower entity QN -> lower attr -> calculated

	var out []linter.Violation
	report := func(entity ast.QualifiedName, msg, suggestion string) {
		out = append(out, linter.Violation{RuleID: calculatedAttributeRule, Severity: linter.SeverityError,
			Location: linter.Location{Module: entity.Module, DocumentType: "entity", DocumentName: entity.Name},
			Message:  "entity " + entity.String() + ": " + msg, Suggestion: suggestion})
	}
	nonPersistent := func(entityQN string) (bool, bool) {
		if d := decls[strings.ToLower(entityQN)]; d != nil {
			return d.Kind == ast.EntityNonPersistent, true
		}
		if lb, ok := proj().(entityLookupBackend); ok && lb != nil {
			if e, found := findEntityByQN(lb, entityQN); found && e != nil {
				return !e.Persistable, true
			}
		}
		return false, false
	}
	judgeCalc := func(i int, entity ast.QualifiedName, a *ast.Attribute) {
		entityQN := entity.String()
		if calcAttrs[strings.ToLower(entityQN)] == nil {
			calcAttrs[strings.ToLower(entityQN)] = map[string]bool{}
		}
		calcAttrs[strings.ToLower(entityQN)][strings.ToLower(a.Name)] = true
		if np, known := nonPersistent(entityQN); known && np {
			report(entity, fmt.Sprintf("attribute '%s': calculated attributes are only supported on persistent entities — exec refuses it", a.Name),
				"Make the entity persistent, or store the value in an ordinary attribute set by a microflow.")
			return
		}
		if a.CalculatedMicroflow == nil {
			return
		}
		mfQN := qualifyIn(entity.Module, a.CalculatedMicroflow.String())
		key := strings.ToLower(mfQN)
		sig := scriptSigs[key]
		if sig == nil {
			if projectSigs == nil {
				projectSigs = projectFlowSignaturesFrom(proj())
			}
			sig = projectSigs[key]
		}
		if sig == nil {
			if at, later := createdAt[key]; later && at > i {
				report(entity, fmt.Sprintf("attribute '%s' is calculated by %s, which the script creates only later — exec writes the "+
					"attribute first and refuses it (microflow not found)", a.Name, mfQN),
					fmt.Sprintf("Create the entity without '%s', then the microflow, then `alter entity %s add attribute %s: … calculated by %s;`.",
						a.Name, entityQN, a.Name, mfQN))
			}
			return
		}
		if msg := calculationSignatureProblem(sig, mfQN, entityQN, a.Name, a.Type); msg != "" {
			report(entity, msg+" — exec refuses it", "Give the microflow the owning entity as its only parameter (or none), returning the attribute's type.")
		}
	}
	judgeIndex := func(entity ast.QualifiedName, idx *ast.Index) {
		if idx == nil {
			return
		}
		for _, c := range idx.Columns {
			if calcAttrs[strings.ToLower(entity.String())][strings.ToLower(c.Name)] {
				report(entity, fmt.Sprintf("an index on the calculated attribute '%s' — mxbuild reports CE0083 \"Index cannot contain "+
					"attribute '%s' of which the value is computed by a microflow.\"", c.Name, c.Name),
					"Index a stored attribute instead; a calculated value is not in the database.")
			}
		}
	}
	for i, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			scriptSigs[strings.ToLower(s.Name.String())] = astFlowSignature(s.Parameters, s.ReturnType)
		case *ast.CreateEntityStmt:
			decls[strings.ToLower(s.Name.String())] = s
			delete(calcAttrs, strings.ToLower(s.Name.String()))
			for k := range s.Attributes {
				if s.Attributes[k].Calculated {
					judgeCalc(i, s.Name, &s.Attributes[k])
				}
			}
			for k := range s.Indexes {
				judgeIndex(s.Name, &s.Indexes[k])
			}
		case *ast.AlterEntityStmt:
			switch {
			case s.Operation == ast.AlterEntityAddAttribute && s.Attribute != nil && s.Attribute.Calculated:
				judgeCalc(i, s.Name, s.Attribute)
			case s.Operation == ast.AlterEntityAddIndex:
				judgeIndex(s.Name, s.Index)
			}
		}
	}
	return out
}
