// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
)

// Unknown constants and enumerations in an expression. Found by check-gap
// sweep 11 (f225 f227), measured on MxBuild 11.18.0, one project per case:
//
//	declare $s String = @Sp.NoSuchConst;      CE1613 "The selected constant 'Sp.NoSuchConst' no longer exists."
//	… $I/Name = Sp.NoEnum.Z                   CE1613 "The selected enumeration value 'Sp.NoEnum.Z' no longer exists."
//
// and clean with the constant or enumeration declared. check -p and exec
// accepted both. Judged only in a module the project or the script has (not
// System, whose documents are not stored in the project), for a name the
// script does not rename or move, and that is not an entity's (a qualified
// attribute in an XPath constraint has an enumeration value's three parts).

// unknownRefScope answers which modules, constants, enumerations and entities
// exist: the project's, then the script's.
type unknownRefScope struct {
	ctx       *ExecContext
	modules   map[string]bool
	constants map[string]bool
	enums     map[string]bool
	entities  map[string]bool
	unjudged  map[string]bool
	loaded    bool
}

func newUnknownRefScope(ctx *ExecContext, prog *ast.Program) *unknownRefScope {
	s := &unknownRefScope{ctx: ctx, modules: map[string]bool{}, constants: map[string]bool{},
		enums: map[string]bool{}, entities: map[string]bool{}, unjudged: map[string]bool{}}
	for _, stmt := range prog.Statements {
		switch st := stmt.(type) {
		case *ast.CreateModuleStmt:
			s.modules[strings.ToLower(st.Name)] = true
		case *ast.CreateConstantStmt:
			s.constants[strings.ToLower(st.Name.String())] = true
		case *ast.CreateEnumerationStmt:
			s.enums[strings.ToLower(st.Name.String())] = true
		case *ast.CreateEntityStmt:
			s.entities[strings.ToLower(st.Name.String())] = true
		case *ast.CreateViewEntityStmt:
			s.entities[strings.ToLower(st.Name.String())] = true
		case *ast.RenameStmt:
			s.unjudged[strings.ToLower(st.Name.String())] = true
			s.unjudged[strings.ToLower(st.Name.Module+"."+st.NewName)] = true
			if strings.EqualFold(st.ObjectType, "module") {
				s.unjudged[strings.ToLower(st.NewName)+".*"] = true
			}
		case *ast.MoveStmt:
			s.unjudged[strings.ToLower(st.Name.String())] = true
			if st.TargetModule != "" {
				s.unjudged[strings.ToLower(st.TargetModule+"."+st.Name.Name)] = true
			}
		}
	}
	return s
}

func (s *unknownRefScope) load() {
	if s.loaded {
		return
	}
	s.loaded = true
	b := s.ctx.Backend
	if mods, err := b.ListModules(); err == nil {
		for _, m := range mods {
			if m != nil {
				s.modules[strings.ToLower(m.Name)] = true
			}
		}
	}
	h, err := getHierarchy(s.ctx)
	if err != nil || h == nil {
		s.modules = nil // nothing can be established
		return
	}
	if cs, err := b.ListConstants(); err == nil {
		for _, c := range cs {
			if c != nil {
				s.constants[strings.ToLower(h.GetModuleName(h.FindModuleID(c.ContainerID))+"."+c.Name)] = true
			}
		}
	} else {
		s.modules = nil
		return
	}
	if es, err := b.ListEnumerations(); err == nil {
		for _, e := range es {
			if e != nil {
				s.enums[strings.ToLower(h.GetModuleName(h.FindModuleID(e.ContainerID))+"."+e.Name)] = true
			}
		}
	} else {
		s.modules = nil
		return
	}
	for qn := range buildEntityQualifiedNames(s.ctx) {
		s.entities[strings.ToLower(qn)] = true
	}
}

// judged reports whether a name in module mod can be called missing.
func (s *unknownRefScope) judged(mod, qn string) bool {
	s.load()
	lmod := strings.ToLower(mod)
	return s.modules != nil && lmod != "" && lmod != "system" && s.modules[lmod] &&
		!s.unjudged[strings.ToLower(qn)] && !s.unjudged[lmod+".*"]
}

func (s *unknownRefScope) constantMissing(qn ast.QualifiedName) bool {
	return qn.Module != "" && qn.Name != "" && s.judged(qn.Module, qn.String()) &&
		!s.constants[strings.ToLower(qn.String())]
}

func (s *unknownRefScope) enumerationMissing(enumQN, mod string) bool {
	l := strings.ToLower(enumQN)
	return s.judged(mod, enumQN) && !s.enums[l] && !s.entities[l]
}

// validateConstantRefs reports `@Module.Name` naming no constant.
func validateConstantRefs(ctx *ExecContext, prog *ast.Program, sc *scriptContext) []error {
	if prog == nil || !ctx.Connected() || !programHasConstantRef(prog) {
		return nil
	}
	scope := newUnknownRefScope(ctx, prog)
	var errs []error
	for i, stmt := range prog.Statements {
		var bad []string
		seen := map[string]bool{}
		walkConstantRefExprs(stmt, func(qn ast.QualifiedName) {
			if seen[strings.ToLower(qn.String())] || !scope.constantMissing(qn) {
				return
			}
			seen[strings.ToLower(qn.String())] = true
			bad = append(bad, "@"+qn.String())
		})
		if len(bad) == 0 {
			continue
		}
		if kind, name, excluded := excludedFlow(stmt); excluded {
			sc.warnExcluded(kind, name, bad)
			continue
		}
		errs = append(errs, mdlerrors.NewValidationf("statement %d: unknown constant %s — no such constant in the project "+
			"or this script (mxbuild: CE1613 \"The selected constant … no longer exists.\"); create it, or name one that exists",
			i+1, strings.Join(bad, ", ")))
	}
	return errs
}

func programHasConstantRef(prog *ast.Program) bool {
	found := false
	for _, stmt := range prog.Statements {
		walkConstantRefExprs(stmt, func(ast.QualifiedName) { found = true })
		if found {
			return true
		}
	}
	return false
}

// walkConstantRefExprs calls fn for every constant reference in v, at any depth.
func walkConstantRefExprs(v any, fn func(ast.QualifiedName)) {
	var walk func(rv reflect.Value)
	walk = func(rv reflect.Value) {
		switch rv.Kind() {
		case reflect.Interface:
			if !rv.IsNil() {
				walk(rv.Elem())
			}
		case reflect.Pointer:
			if rv.IsNil() {
				return
			}
			if c, ok := rv.Interface().(*ast.ConstantRefExpr); ok {
				fn(c.QualifiedName)
				return
			}
			walk(rv.Elem())
		case reflect.Struct:
			for i := 0; i < rv.NumField(); i++ {
				if rv.Type().Field(i).IsExported() {
					walk(rv.Field(i))
				}
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < rv.Len(); i++ {
				walk(rv.Index(i))
			}
		case reflect.Map:
			iter := rv.MapRange()
			for iter.Next() {
				walk(iter.Value())
			}
		}
	}
	walk(reflect.ValueOf(v))
}

// missingEnumerationMessage words an enumeration value whose enumeration does
// not exist.
func missingEnumerationMessage(value, enumQN string) string {
	return fmt.Sprintf("%s: there is no enumeration %s in the project or this script", value, enumQN)
}
