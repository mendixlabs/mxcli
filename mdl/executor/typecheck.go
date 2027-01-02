// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcatalog"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
	"github.com/mendixlabs/mxcli/mdl/exprcheck/adapters"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/sdk/javaactions"
)

// TypeCheckProgram type-checks the expressions in a script's microflows and
// nanoflows against the connected project, returning one violation per hint.
//
// This is the catalog-backed tier of PROPOSAL_expression_type_checking: the
// rules that need to know an attribute's type, an enumeration's cases, or a
// microflow's return type. The scope-local tier already runs unconditionally in
// ValidateProgram, so this only adds what a project can answer.
//
// Hints keep exprcheck's own E0xx codes rather than being remapped. They are a
// coherent, documented set with a hints registry behind them, and renaming them
// at the boundary would mean two vocabularies for one diagnostic — the code in
// the message would no longer match the code you can look up.
//
// A project that cannot be read, or a catalog that cannot be built, returns no
// violations rather than an error. Type checking is advisory: a caller that
// could not consult the project should report what it could check, not fail.
func (e *Executor) TypeCheckProgram(prog *ast.Program) []linter.Violation {
	if prog == nil || e == nil {
		return nil
	}
	// Every finding below comes from a microflow or nanoflow the script
	// creates; the other statements only declare types for them. Without one
	// there is nothing to report, and the catalog it would load is a catalog
	// build on a cold project.
	if !programCreatesFlow(prog) && !programCreatesPage(prog) {
		return nil
	}
	ctx := e.newExecContext(context.Background())
	defer ctx.releaseCatalog()
	if !ctx.Connected() {
		return nil
	}

	// Fast mode is enough: attributes, enumeration values, microflows and their
	// parameters are all built in it. Only permissions, references, strings and
	// XPath need a full build, and none of them feed a type lookup — so a check
	// never pays for a full catalog.
	typeCheckCatalogLoads.Add(1)
	if err := ensureCatalog(ctx, false); err != nil {
		return nil
	}
	cat := ctx.Catalog
	if cat == nil {
		return nil
	}

	reader, err := exprcatalog.Load(cat.CatalogDB())
	if err != nil {
		return nil
	}

	declareScriptTypes(reader, prog)
	declareJavaActionParams(ctx, reader, prog)
	declareShowPageParams(ctx, reader, prog)

	// microflowExprSource falls back to rendering the AST when the visitor did
	// not attach source text, which it does for some slots and not others. The
	// adapter's own default reads SourceExpr only, and would silently skip
	// whichever half of a flow happened not to carry one.
	adapter := adapters.NewCheckAdapter(reader, adapters.WithSourceFunc(microflowExprSource),
		adapters.WithCallResultKinds(callResultKind(ctx, reader, scriptJavaActionReturns(prog))))
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			out = append(out, adapter.CheckMicroflow(s).AsViolations()...)
		case *ast.CreateNanoflowStmt:
			out = append(out, adapter.CheckNanoflow(s).AsViolations()...)
		case *ast.CreateTestflowStmt:
			out = append(out, adapter.CheckTestflow(s).AsViolations()...)
		}
	}
	// Enumeration splits against the members of the enumeration they split on.
	out = append(out, enumSplitValueViolations(reader, prog)...)
	// Page conditions and variable defaults (typecheck_page.go).
	out = append(out, pageExpressionViolations(ctx, adapter, prog)...)
	return out
}

// declareScriptTypes overlays the enumerations and attributes the script itself
// creates onto the catalog-backed reader. The catalog only knows the stored
// project, so a microflow assigning a quoted string to an enumeration attribute
// created a few statements earlier checked clean and failed at build time
// (ako/mxcli#969). Statements are applied in order, so a later redefinition
// wins, as it does when the script runs.
func declareScriptTypes(reader *exprcatalog.Reader, prog *ast.Program) {
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateEnumerationStmt:
			cases := make([]string, 0, len(s.Values))
			for _, v := range s.Values {
				cases = append(cases, v.Name)
			}
			reader.DeclareEnumeration(s.Name.String(), cases)
		case *ast.CreateEntityStmt:
			parent := ""
			if s.Generalization != nil {
				parent = s.Generalization.String()
			}
			reader.DeclareGeneralization(s.Name.String(), parent)
			for i := range s.Attributes {
				declareScriptAttribute(reader, s.Name.String(), s.Attributes[i].Name, s.Attributes[i].Type)
			}
		case *ast.CreateConstantStmt:
			// A constant's type, so @Module.Name is typed in an expression
			// (check-gap sweep 11, f226).
			if k, ok := adapters.DataTypeKind(s.DataType.Kind); ok {
				reader.DeclareConstant(s.Name.String(), k)
			}
		case *ast.AlterEntityStmt:
			switch {
			case s.Operation == ast.AlterEntityAddAttribute && s.Attribute != nil:
				declareScriptAttribute(reader, s.Name.String(), s.Attribute.Name, s.Attribute.Type)
			case s.Operation == ast.AlterEntityModifyAttribute:
				declareScriptAttribute(reader, s.Name.String(), s.AttributeName, s.DataType)
			}
		}
	}
	// Flows second, so a parameter typed by an enumeration or entity the
	// script creates resolves whichever order the statements come in.
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			reader.DeclareFlow(s.Name.String(), scriptFlowParams(reader, s.Parameters))
			reader.DeclareFlowReturn(s.Name.String(), scriptReturnKind(s.ReturnType))
		case *ast.CreateNanoflowStmt:
			reader.DeclareFlow(s.Name.String(), scriptFlowParams(reader, s.Parameters))
			reader.DeclareFlowReturn(s.Name.String(), scriptReturnKind(s.ReturnType))
		case *ast.DropMicroflowStmt:
			reader.DeclareFlowReturn(s.Name.String(), exprcheck.KindUnknown)
		case *ast.DropNanoflowStmt:
			reader.DeclareFlowReturn(s.Name.String(), exprcheck.KindUnknown)
		}
	}
}

// scriptFlowParams types the parameters of a flow the script creates, so a
// call to it is checked against them (ako/mxcli#2096). A bare `Module.Name`
// type is ambiguous — the parser cannot tell an entity from an enumeration —
// and is settled only by what the reader knows; otherwise it is left out, and
// its arguments are not checked.
func scriptFlowParams(reader *exprcatalog.Reader, params []ast.MicroflowParam) []exprcatalog.FlowParam {
	out := make([]exprcatalog.FlowParam, 0, len(params))
	for _, p := range params {
		fp := exprcatalog.FlowParam{Name: p.Name}
		dt := p.Type
		switch {
		case dt.Kind == ast.TypeListOf && dt.EntityRef != nil:
			fp.Kind, fp.Ref = exprcheck.KindList, dt.EntityRef.String()
		case dt.Kind == ast.TypeEntity && dt.EntityRef != nil:
			// A bare `Module.Name` parses as an entity reference whatever it
			// names; one the reader knows as an enumeration IS the
			// enumeration, as the writer resolves it — stored, describe prints
			// `enum Module.Name`. Read as an object, every enumeration value
			// passed to it was E009 (ako/mxcli#2259).
			qn := dt.EntityRef.String()
			if _, isEnum := reader.EnumCases(qn); isEnum && !reader.KnowsEntity(qn) {
				fp.Kind, fp.Ref = exprcheck.KindEnumeration, qn
			} else {
				fp.Kind, fp.Ref = exprcheck.KindObject, qn
			}
		case dt.Kind == ast.TypeEnumeration && dt.EnumRef != nil:
			qn := dt.EnumRef.String()
			_, isEnum := reader.EnumCases(qn)
			switch {
			case dt.ExplicitEnum || isEnum:
				fp.Kind, fp.Ref = exprcheck.KindEnumeration, qn
			case reader.KnowsEntity(qn):
				fp.Kind, fp.Ref = exprcheck.KindObject, qn
			}
		case dt.Kind == ast.TypeEnumeration:
			// No reference to compare: the kind alone.
			fp.Kind = exprcheck.KindEnumeration
		default:
			if k, ok := adapters.DataTypeKind(dt.Kind); ok {
				fp.Kind = k
			}
		}
		out = append(out, fp)
	}
	return out
}

func declareScriptAttribute(reader *exprcatalog.Reader, entityQN, attr string, dt ast.DataType) {
	enumQN := ""
	if dt.EnumRef != nil {
		enumQN = dt.EnumRef.String()
	}
	reader.DeclareAttribute(entityQN, attr, scriptAttributeKind(dt.Kind), enumQN)
}

// scriptAttributeKind mirrors exprcatalog's mapping of stored type names.
func scriptAttributeKind(k ast.DataTypeKind) exprcheck.TypeKind {
	switch k {
	case ast.TypeString, ast.TypeHashedString:
		return exprcheck.KindString
	case ast.TypeInteger:
		return exprcheck.KindInteger
	case ast.TypeLong, ast.TypeAutoNumber:
		return exprcheck.KindLong
	case ast.TypeDecimal:
		return exprcheck.KindDecimal
	case ast.TypeBoolean:
		return exprcheck.KindBoolean
	case ast.TypeDateTime, ast.TypeDate, ast.TypeAutoCreatedDate, ast.TypeAutoChangedDate:
		return exprcheck.KindDateTime
	case ast.TypeBinary:
		return exprcheck.KindBinary
	case ast.TypeEnumeration:
		return exprcheck.KindEnumeration
	}
	return exprcheck.KindUnknown
}

// scriptReturnKind is the primitive kind a script's flow returns, or
// KindUnknown for an object, a list, an enumeration or nothing — the kinds
// callResultKind types a call result by (ako/mxcli#2791).
func scriptReturnKind(rt *ast.MicroflowReturnType) exprcheck.TypeKind {
	if rt == nil || rt.Type.EntityRef != nil || rt.Type.EnumRef != nil {
		return exprcheck.KindUnknown
	}
	if k, ok := adapters.DataTypeKind(rt.Type.Kind); ok {
		return k
	}
	return exprcheck.KindUnknown
}

// callResultKind types a call statement's output variable: a microflow or
// nanoflow by its return type in the catalog, a Java action by its definition
// (ako/mxcli#2464: `$Guid = call java action CommunityCommons.getGUID(…)` is an
// Integer, and assigning it to a String attribute is CE0117). Unknown where
// the callee cannot be read.
func callResultKind(ctx *ExecContext, reader exprcheck.CatalogReader, scripted map[string]exprcheck.TypeKind) func(ast.MicroflowStatement) exprcheck.TypeKind {
	return func(stmt ast.MicroflowStatement) exprcheck.TypeKind {
		if s, ok := stmt.(*ast.CallJavaActionStmt); ok {
			// The script's own action answers first (check-gap f283, measured
			// on MxBuild 11.18.0: its Boolean result set into a String is
			// CE0117, into a Boolean it builds).
			if k, ok := scripted[strings.ToLower(s.ActionName.String())]; ok {
				return k
			}
		}
		switch s := stmt.(type) {
		case *ast.CallMicroflowStmt:
			if k, ok := reader.MicroflowReturn(s.MicroflowName.String()); ok {
				return k
			}
		case *ast.CallNanoflowStmt:
			if k, ok := reader.MicroflowReturn(s.NanoflowName.String()); ok {
				return k
			}
		case *ast.CallJavaActionStmt:
			if ctx.Backend == nil {
				return exprcheck.KindUnknown
			}
			ja, err := ctx.Backend.ReadJavaActionByName(s.ActionName.String())
			if err != nil || ja == nil {
				return exprcheck.KindUnknown
			}
			switch ja.ReturnType.(type) {
			case *types.BooleanType:
				return exprcheck.KindBoolean
			case *types.StringType:
				return exprcheck.KindString
			case *types.IntegerType:
				return exprcheck.KindInteger
			case *types.LongType:
				return exprcheck.KindLong
			case *types.DecimalType:
				return exprcheck.KindDecimal
			case *types.DateTimeType:
				return exprcheck.KindDateTime
			}
		}
		return exprcheck.KindUnknown
	}
}

// scriptJavaActionReturns maps each Java action the script creates (lower-cased
// qualified name) to its primitive return kind. An action returning an object,
// a list, an enumeration or nothing is left out, so it stays unknown.
func scriptJavaActionReturns(prog *ast.Program) map[string]exprcheck.TypeKind {
	out := map[string]exprcheck.TypeKind{}
	for _, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateJavaActionStmt)
		if !ok || s.ReturnType.EntityRef != nil || s.ReturnType.EnumRef != nil {
			continue
		}
		if k, ok := adapters.DataTypeKind(s.ReturnType.Kind); ok && javaPrimitiveKind(k) {
			out[strings.ToLower(s.Name.String())] = k
		}
	}
	return out
}

// declareJavaActionParams declares the primitive parameters of every Java action
// the script calls, so a call java action argument is checked against them the
// way a call microflow argument is (check-gap f62). Measured on MxBuild 11.16.1:
// 'abc' and 1.5 to an Integer parameter, an Integer attribute to a String one
// and 'true' to a Boolean one are each CE0117; an Integer to a Decimal builds —
// the call-argument matrix. Only String, Integer, Long, Decimal, Boolean and
// DateTime parameters are declared; any other parameter's arguments stay
// unchecked. The script's own actions answer first, then the project's.
func declareJavaActionParams(ctx *ExecContext, reader *exprcatalog.Reader, prog *ast.Program) {
	called := map[string]bool{}
	scripted := map[string]bool{}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateJavaActionStmt:
			scripted[s.Name.String()] = true
			var params []exprcatalog.FlowParam
			for _, p := range s.Parameters {
				if p.Type.EntityRef != nil || p.Type.EnumRef != nil {
					continue
				}
				if k, ok := adapters.DataTypeKind(p.Type.Kind); ok && javaPrimitiveKind(k) {
					params = append(params, exprcatalog.FlowParam{Name: p.Name, Kind: k})
				}
			}
			reader.DeclareFlow(s.Name.String(), params)
		case *ast.CreateJavaScriptActionStmt:
			// The same declaration for a JavaScript action (check-gap f84,
			// measured: the same call-argument matrix applies).
			scripted[s.Name.String()] = true
			var params []exprcatalog.FlowParam
			for _, p := range s.Parameters {
				if p.Type.EntityRef != nil || p.Type.EnumRef != nil {
					continue
				}
				if k, ok := adapters.DataTypeKind(p.Type.Kind); ok && javaPrimitiveKind(k) {
					params = append(params, exprcatalog.FlowParam{Name: p.Name, Kind: k})
				}
			}
			reader.DeclareFlow(s.Name.String(), params)
		case *ast.CreateMicroflowStmt:
			collectJavaActionCalls(s.Body, called)
		case *ast.CreateNanoflowStmt:
			collectJavaActionCalls(s.Body, called)
		}
	}
	if ctx == nil || ctx.Backend == nil {
		return
	}
	for qn := range called {
		if scripted[qn] || isBuiltinModuleEntity(qualifiedNameModule(qn)) {
			continue
		}
		var stored []*javaactions.JavaActionParameter
		if ja, err := ctx.Backend.ReadJavaActionByName(qn); err == nil && ja != nil {
			stored = ja.Parameters
		} else if jsa, err := ctx.Backend.ReadJavaScriptActionByName(qn); err == nil && jsa != nil {
			stored = jsa.Parameters
		} else {
			continue
		}
		var params []exprcatalog.FlowParam
		for _, p := range stored {
			if p == nil {
				continue
			}
			if k, ok := javaActionParamKind(p.ParameterType); ok {
				params = append(params, exprcatalog.FlowParam{Name: p.Name, Kind: k})
			}
		}
		reader.DeclareFlow(qn, params)
	}
}

func collectJavaActionCalls(body []ast.MicroflowStatement, into map[string]bool) {
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		switch c := s.(type) {
		case *ast.CallJavaActionStmt:
			if c.ActionName.Module != "" {
				into[c.ActionName.String()] = true
			}
		case *ast.CallJavaScriptActionStmt:
			if c.ActionName.Module != "" {
				into[c.ActionName.String()] = true
			}
		}
	})
}

func javaPrimitiveKind(k exprcheck.TypeKind) bool {
	switch k {
	case exprcheck.KindString, exprcheck.KindInteger, exprcheck.KindLong, exprcheck.KindDecimal,
		exprcheck.KindBoolean, exprcheck.KindDateTime:
		return true
	}
	return false
}

// javaActionParamKind is a stored Java action parameter's primitive kind.
func javaActionParamKind(pt any) (exprcheck.TypeKind, bool) {
	switch pt.(type) {
	case *javaactions.StringType:
		return exprcheck.KindString, true
	case *javaactions.IntegerType:
		return exprcheck.KindInteger, true
	case *javaactions.LongType:
		return exprcheck.KindLong, true
	case *javaactions.DecimalType:
		return exprcheck.KindDecimal, true
	case *javaactions.BooleanType:
		return exprcheck.KindBoolean, true
	case *javaactions.DateTimeType:
		return exprcheck.KindDateTime, true
	}
	return exprcheck.KindUnknown, false
}

// programCreatesFlow reports whether any statement creates a microflow or a
// nanoflow: the only statements TypeCheckProgram reports on (CheckMicroflow,
// CheckNanoflow, and enumSplitValueViolations over the same flows).
func programCreatesFlow(prog *ast.Program) bool {
	for _, stmt := range prog.Statements {
		switch stmt.(type) {
		case *ast.CreateMicroflowStmt, *ast.CreateNanoflowStmt:
			return true
		}
	}
	return false
}

// typeCheckCatalogLoads counts the catalogs TypeCheckProgram has asked for,
// process-wide. On a cold project that is a catalog build, the largest single
// cost of a check, so a script with nothing to type-check must not pay for one
// (ako/mxcli#2984's class). Tests assert the count.
var typeCheckCatalogLoads atomic.Int64
