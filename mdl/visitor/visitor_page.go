// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

// ============================================================================
// Page Statements
// ============================================================================

// ExitCreatePageStatement is called when exiting the createPageStatement production.
func (b *Builder) ExitCreatePageStatement(ctx *parser.CreatePageStatementContext) {
	stmt := b.buildPageV3(ctx)
	b.statements = append(b.statements, stmt)
}

// ExitCreateSnippetStatement is called when exiting the createSnippetStatement production.
func (b *Builder) ExitCreateSnippetStatement(ctx *parser.CreateSnippetStatementContext) {
	stmt := b.buildSnippetV3(ctx)
	b.statements = append(b.statements, stmt)
}

// buildPageParameters converts page parameter list to []ast.PageParameter.
func buildPageParameters(ctx parser.IPageParameterListContext) []ast.PageParameter {
	if ctx == nil {
		return nil
	}
	listCtx := ctx.(*parser.PageParameterListContext)
	var params []ast.PageParameter

	for _, param := range listCtx.AllPageParameter() {
		params = append(params, buildPageParameter(param.(*parser.PageParameterContext)))
	}
	return params
}

// buildPageParameter converts one `$Name: Type` declaration. CREATE's
// `Params: (...)` and ALTER's `add parameters` both come through here.
func buildPageParameter(paramCtx *parser.PageParameterContext) ast.PageParameter {
	name := ""
	if id := paramCtx.IDENTIFIER(); id != nil {
		name = id.GetText()
	} else if v := paramCtx.VARIABLE(); v != nil {
		// VARIABLE token is $name, strip the $ prefix
		name = strings.TrimPrefix(v.GetText(), "$")
	} else if qid := paramCtx.QUOTED_IDENTIFIER(); qid != nil {
		// Quoted name for reserved-keyword params, e.g. "List". See issue #114.
		name = unquoteIdentifier(qid.GetText())
	}
	var entityType ast.QualifiedName
	var dataType ast.DataType
	if dt := paramCtx.DataType(); dt != nil {
		dataType = buildDataType(dt)
		// For backward compatibility, also populate EntityType for entity refs.
		// Not for an explicit `Enumeration(Module.Name)`: that names an
		// enumeration, and every consumer of EntityType resolves it as an entity
		// ("entity not found: Module.Name").
		dtCtx := dt.(*parser.DataTypeContext)
		if qn := dtCtx.QualifiedName(); qn != nil && !dataType.ExplicitEnum {
			entityType = buildQualifiedName(qn)
		}
	}
	return ast.PageParameter{
		Name:       name,
		EntityType: entityType,
		Type:       dataType,
		Optional:   paramCtx.OPTIONAL() != nil,
	}
}

// ExitCreateLayoutStatement is called when exiting the createLayoutStatement production.
func (b *Builder) ExitCreateLayoutStatement(ctx *parser.CreateLayoutStatementContext) {
	b.statements = append(b.statements, b.buildLayoutV3(ctx))
}
