// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

// ExitCreateXmlSchemaStatement builds a CreateXmlSchemaStmt from
// CREATE [OR MODIFY] XML SCHEMA Module.Name [FOLDER 'f'] FROM FILE 'p' [CONTENT …].
func (b *Builder) ExitCreateXmlSchemaStatement(ctx *parser.CreateXmlSchemaStatementContext) {
	stmt := &ast.CreateXmlSchemaStmt{
		Name: buildQualifiedName(ctx.QualifiedName()),
	}
	stmt.Documentation, stmt.DocumentationSet = findDocComment(ctx)

	// String literals in order: FOLDER's, FROM FILE's, then CONTENT's when it
	// is a quoted string rather than a $$ string.
	strs := ctx.AllSTRING_LITERAL()
	i := 0
	if ctx.FOLDER() != nil && i < len(strs) {
		stmt.Folder = unquoteStringLit(strs[i])
		i++
	}
	if i < len(strs) {
		stmt.FilePath = unquoteStringLit(strs[i])
		i++
	}
	if ctx.CONTENT() != nil {
		stmt.ContentSet = true
		if ds := ctx.DOLLAR_STRING(); ds != nil {
			stmt.Content = unquoteDollarString(ds.GetText())
		} else if i < len(strs) {
			stmt.Content = unquoteStringLit(strs[i])
		}
	}

	if createStmt := findParentCreateStatement(ctx); createStmt != nil {
		if createStmt.OR() != nil && (createStmt.MODIFY() != nil || createStmt.REPLACE() != nil) {
			stmt.CreateOrModify = true
		}
	}
	b.statements = append(b.statements, stmt)
}
