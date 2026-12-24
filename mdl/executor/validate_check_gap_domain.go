// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// Four gaps the check-gap parity sweep found (mdl-examples/check-gap f14, f18, f24,
// f30): each passed `check -p` and `exec`, and MxBuild 11.16.1 rejected the project.
const (
	constantDefaultRule      = "MDL113"
	indexAttributeTypeRule   = "MDL114"
	autoNumberAssignmentRule = "MDL115"
	reservedDocumentNameRule = "MDL116"
)

// ---------------------------------------------------------------------------
// MDL113 — a constant's default that does not parse as its type (CE0047).
//
// Measured on MxBuild 11.16.1, one project per value:
//
//	Integer/Long  clean: '12' '-5' '+3' ' 12' '12345678901' (no range check)
//	              CE0047: 'abc' '1.5' '1e3' ''
//	Decimal       clean: '1.5' '.5' '-0.25'      CE0047: 'x' '1,5' '1e3' ''
//	Boolean       clean: true / True / TRUE / false   CE0047: 'yes' '1' ''
//	DateTime      clean: '2020-01-01T00:00:00'
//	              CE0047: 'abc' '2020-01-01' '…T10:00:00Z' '2020-01-01 10:00' '…T10:00:00.000' '…T10:00' ''
//	              and a token: '[%BeginOfCurrentDay%]' '[%CurrentDateTime%]' are CE0047 too
//	String        anything
//
// The value judged is the one exec stores: the literal printed with %v. A type
// not measured (Date, Enumeration, Binary) is not judged.

var (
	constIntegerRE  = regexp.MustCompile(`^[+-]?[0-9]+$`)
	constDecimalRE  = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)
	constDateTimeRE = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}$`)
)

// constantDefaultInvalid reports whether value is not a default MxBuild accepts for
// the type, and the type's name as the build spells it.
func constantDefaultInvalid(kind ast.DataTypeKind, value string) (bool, string) {
	v := strings.TrimSpace(value)
	switch kind {
	case ast.TypeInteger, ast.TypeLong:
		return !constIntegerRE.MatchString(v), "Integer/Long"
	case ast.TypeDecimal:
		return !constDecimalRE.MatchString(v), "Decimal"
	case ast.TypeBoolean:
		return !strings.EqualFold(v, "true") && !strings.EqualFold(v, "false"), "Boolean"
	case ast.TypeDateTime:
		return !constDateTimeRE.MatchString(value), "Date and time"
	}
	return false, ""
}

// ValidateConstantDefaults reports MDL113 for every constant whose default the build
// will refuse.
func ValidateConstantDefaults(prog *ast.Program) []linter.Violation {
	if prog == nil {
		return nil
	}
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateConstantStmt)
		if !ok {
			continue
		}
		value := ""
		if s.DefaultValue != nil {
			value = fmt.Sprintf("%v", s.DefaultValue)
		}
		bad, typeName := constantDefaultInvalid(s.DataType.Kind, value)
		if !bad {
			continue
		}
		hint := map[string]string{
			"Integer/Long":  "a whole number such as '12' or '-5'",
			"Decimal":       "a number with a dot such as '1.5'",
			"Boolean":       "true or false",
			"Date and time": "'yyyy-mm-ddThh:mm:ss', e.g. '2020-01-01T00:00:00'",
		}[typeName]
		out = append(out, linter.Violation{
			RuleID:   constantDefaultRule,
			Severity: linter.SeverityError,
			Message: fmt.Sprintf("constant %s: the default '%s' is not a %s value — mxbuild reports CE0047 \"Invalid %s value: '%s'.\"",
				s.Name, value, typeName, typeName, value),
			Location:   linter.Location{Module: s.Name.Module, DocumentType: "constant", DocumentName: s.Name.Name},
			Suggestion: "Write the default as " + hint + ".",
		})
	}
	return out
}

// ---------------------------------------------------------------------------
// Attribute types, from the script and then the project, through generalizations.

type attrKind int

const (
	attrOther attrKind = iota
	attrUnlimitedString
	attrHashedString
	attrBinary
	attrAutoNumber
	attrWholeNumber // Integer, Long
	attrDateTime
)

type scriptEntityAttrs struct {
	gen   string
	kinds map[string]attrKind // lower-cased attribute name
}

type attrKindResolver struct {
	script map[string]*scriptEntityAttrs // lower-cased entity QN
	open   func() backend.FullBackend
	lookup entityLookupBackend
	opened bool
}

func astAttrKind(dt ast.DataType) attrKind {
	switch dt.Kind {
	case ast.TypeString:
		if dt.Length <= 0 {
			return attrUnlimitedString
		}
	case ast.TypeHashedString:
		return attrHashedString
	case ast.TypeBinary:
		return attrBinary
	case ast.TypeAutoNumber:
		return attrAutoNumber
	case ast.TypeInteger, ast.TypeLong:
		return attrWholeNumber
	case ast.TypeDateTime:
		return attrDateTime
	}
	return attrOther
}

func modelAttrKind(t domainmodel.AttributeType) attrKind {
	switch a := t.(type) {
	case *domainmodel.StringAttributeType:
		if a.Length <= 0 {
			return attrUnlimitedString
		}
	case *domainmodel.HashedStringAttributeType:
		return attrHashedString
	case *domainmodel.BinaryAttributeType:
		return attrBinary
	case *domainmodel.AutoNumberAttributeType:
		return attrAutoNumber
	case *domainmodel.IntegerAttributeType, *domainmodel.LongAttributeType:
		return attrWholeNumber
	case *domainmodel.DateTimeAttributeType:
		return attrDateTime
	}
	return attrOther
}

func newAttrKindResolver(prog *ast.Program, open func() backend.FullBackend) *attrKindResolver {
	r := &attrKindResolver{script: map[string]*scriptEntityAttrs{}, open: open}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEntityStmt:
			e := &scriptEntityAttrs{kinds: map[string]attrKind{}}
			if s.Generalization != nil {
				e.gen = qualifyIn(s.Name.Module, s.Generalization.String())
			}
			for _, a := range s.Attributes {
				e.kinds[strings.ToLower(a.Name)] = astAttrKind(a.Type)
			}
			r.script[strings.ToLower(s.Name.String())] = e
		case *ast.AlterEntityStmt:
			e := r.script[strings.ToLower(s.Name.String())]
			if e == nil {
				continue
			}
			switch {
			case s.Operation == ast.AlterEntityAddAttribute && s.Attribute != nil:
				e.kinds[strings.ToLower(s.Attribute.Name)] = astAttrKind(s.Attribute.Type)
			case s.Operation == ast.AlterEntityModifyAttribute:
				e.kinds[strings.ToLower(s.AttributeName)] = astAttrKind(s.DataType)
			}
		}
	}
	return r
}

func (r *attrKindResolver) project() entityLookupBackend {
	if !r.opened {
		r.opened = true
		if r.open != nil {
			if b := r.open(); b != nil {
				r.lookup, _ = b.(entityLookupBackend)
			}
		}
	}
	return r.lookup
}

// kind is the attribute's kind on entity or a generalization, and whether it is known.
func (r *attrKindResolver) kind(entity, attr string) (attrKind, bool) {
	attr = strings.ToLower(attr)
	seen := map[string]bool{}
	for cur := entity; cur != ""; {
		key := strings.ToLower(cur)
		if seen[key] {
			return attrOther, false
		}
		seen[key] = true
		if e := r.script[key]; e != nil {
			if k, ok := e.kinds[attr]; ok {
				return k, true
			}
			cur = e.gen
			continue
		}
		b := r.project()
		if b == nil {
			return attrOther, false
		}
		ent, ok := findEntityByQN(b, cur)
		if !ok {
			return attrOther, false
		}
		for _, a := range ent.Attributes {
			if a != nil && strings.EqualFold(a.Name, attr) {
				return modelAttrKind(a.Type), true
			}
		}
		cur = ent.GeneralizationRef
	}
	return attrOther, false
}

// ---------------------------------------------------------------------------
// MDL114 — an index on an attribute the database cannot index (CE0085, CE0084).
//
// Measured on MxBuild 11.16.1, one project per case: an index on a
// String(unlimited) or a bare String attribute — alone, inside a composite index,
// or declared with the entity — is CE0085 "An index cannot contain an attribute of
// type String with unlimited length."; on a HashedString or a Binary attribute
// CE0084 "An index cannot contain an attribute of type Binary or HashString.". A
// String(200) and an Integer index clean.

func ValidateIndexAttributeTypes(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	r := newAttrKindResolver(prog, open)
	var out []linter.Violation
	judge := func(entity ast.QualifiedName, idx ast.Index) {
		for _, col := range idx.Columns {
			k, known := r.kind(qualifyIn(entity.Module, entity.String()), col.Name)
			if !known {
				continue
			}
			var code, msg, what string
			switch k {
			case attrUnlimitedString:
				code, msg, what = "CE0085", "An index cannot contain an attribute of type String with unlimited length.", "an unlimited String"
			case attrHashedString, attrBinary:
				code, msg, what = "CE0084", "An index cannot contain an attribute of type Binary or HashString.", "a Binary or HashedString"
			default:
				continue
			}
			out = append(out, linter.Violation{
				RuleID:   indexAttributeTypeRule,
				Severity: linter.SeverityError,
				Message: fmt.Sprintf("entity %s: an index includes %s, %s attribute — mxbuild reports %s \"%s\"",
					entity, col.Name, what, code, msg),
				Location: linter.Location{Module: entity.Module, DocumentType: "entity", DocumentName: entity.Name},
				Suggestion: fmt.Sprintf("Leave %s out of the index. To index text, give the attribute a length "+
					"(String(200)); a HashedString or Binary attribute cannot be indexed.", col.Name),
			})
		}
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEntityStmt:
			for _, idx := range s.Indexes {
				judge(s.Name, idx)
			}
		case *ast.AlterEntityStmt:
			if s.Operation == ast.AlterEntityAddIndex && s.Index != nil {
				judge(s.Name, *s.Index)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// MDL115 — a `change` or `create` that sets an AutoNumber attribute (CE0852).
//
// Measured on MxBuild 11.16.1: setting an AutoNumber attribute in `change` or in
// `create` is CE0852 "Attribute 'M.E.Num' cannot be changed, because it is an
// auto-generated number."; another attribute of the same entity is clean. The
// object's entity comes from the flow's parameters and its retrieve-first or create
// results; an object typed any other way is not judged.

func ValidateAutoNumberAssignments(prog *ast.Program, open func() backend.FullBackend) []linter.Violation {
	if prog == nil {
		return nil
	}
	r := newAttrKindResolver(prog, open)
	var out []linter.Violation
	judge := func(kind string, flow ast.QualifiedName, params []ast.MicroflowParam, body []ast.MicroflowStatement) {
		vars := splitSubjectEntities(params, body)
		check := func(entity string, items []ast.ChangeItem) {
			if entity == "" {
				return
			}
			entity = qualifyIn(flow.Module, entity)
			for _, it := range items {
				attr := it.Attribute
				if i := strings.LastIndex(attr, "."); i >= 0 {
					attr = attr[i+1:]
				}
				if k, known := r.kind(entity, attr); !known || k != attrAutoNumber {
					continue
				}
				out = append(out, linter.Violation{
					RuleID:   autoNumberAssignmentRule,
					Severity: linter.SeverityError,
					Message: fmt.Sprintf("%s %s sets %s.%s, an AutoNumber attribute — mxbuild reports CE0852 "+
						"\"Attribute '%s.%s' cannot be changed, because it is an auto-generated number.\"",
						kind, flow, entity, attr, entity, attr),
					Location:   linter.Location{Module: flow.Module, DocumentType: kind, DocumentName: flow.Name},
					Suggestion: fmt.Sprintf("Leave %s out of the member list: the runtime assigns it when the object is created.", attr),
				})
			}
		}
		forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
			switch st := s.(type) {
			case *ast.ChangeObjectStmt:
				check(vars[st.Variable], st.Changes)
			case *ast.CreateObjectStmt:
				check(st.EntityType.String(), st.Changes)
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
// MDL116 — a document named with a platform-reserved word (CE7247).
//
// Measured on MxBuild 11.16.1: a microflow named class, Object, Owner or Type, a
// nanoflow named new, an enumeration public, a constant int, a page this and a
// snippet class are each CE7247 "The name 'class' is a reserved word."; a microflow
// named String is clean. The words are types.IsPlatformReserved's, the list the
// entity-name rule (MDL021) already uses; rename onto one is judged too.

func ValidateReservedDocumentNames(prog *ast.Program) []linter.Violation {
	if prog == nil {
		return nil
	}
	var out []linter.Violation
	report := func(kind string, qn ast.QualifiedName, name string) {
		if !types.IsPlatformReserved(name) {
			return
		}
		out = append(out, linter.Violation{
			RuleID:   reservedDocumentNameRule,
			Severity: linter.SeverityError,
			Message: fmt.Sprintf("%s name '%s' is a reserved word — mxbuild reports CE7247 \"The name '%s' is a reserved word.\", quoted or not",
				kind, name, name),
			Location:   linter.Location{Module: qn.Module, DocumentType: kind, DocumentName: qn.Name},
			Suggestion: fmt.Sprintf("Rename the %s, e.g. '%s%s'.", kind, strings.ToUpper(name[:1])+name[1:], "Action"),
		})
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			report("microflow", s.Name, s.Name.Name)
		case *ast.CreateNanoflowStmt:
			report("nanoflow", s.Name, s.Name.Name)
		case *ast.CreateEnumerationStmt:
			report("enumeration", s.Name, s.Name.Name)
		case *ast.CreateConstantStmt:
			report("constant", s.Name, s.Name.Name)
		case *ast.CreatePageStmtV3:
			report("page", s.Name, s.Name.Name)
		case *ast.CreateSnippetStmtV3:
			report("snippet", s.Name, s.Name.Name)
		case *ast.RenameStmt:
			switch s.ObjectType {
			case "microflow", "nanoflow", "enumeration", "constant", "page", "snippet":
				report(s.ObjectType, s.Name, s.NewName)
			}
		}
	}
	return out
}
