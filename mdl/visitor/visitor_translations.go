// SPDX-License-Identifier: Apache-2.0

// Translation statements: CREATE [OR MODIFY|REPLACE] TRANSLATIONS and
// DESCRIBE TRANSLATIONS. See docs/11-proposals/PROPOSAL_translations.md.
package visitor

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

// ExitCreateTranslationsStatement builds CREATE [OR MODIFY|REPLACE] TRANSLATIONS
// [IN Module[.Document]] FOR <lang> ( 'src' AS 'target', … ).
//
// The OR MODIFY / OR REPLACE prefix belongs to the shared createStatement rule,
// so it is read from the parent rather than from this one.
func (b *Builder) ExitCreateTranslationsStatement(ctx *parser.CreateTranslationsStatementContext) {
	id := ctx.IdentifierOrKeyword()
	if id == nil {
		return
	}
	stmt := &ast.CreateTranslationsStmt{Mode: ast.TranslationsCreate}

	// The language is the rule's own identifier; `IN Module[.Document]` is a
	// qualified name of its own.
	stmt.Language = identifierOrKeywordText(id)
	if qn := ctx.QualifiedName(); qn != nil {
		stmt.Module = translationScopeName(qn)
	}
	stmt.WithoutMarketplace = ctx.MARKETPLACE() != nil

	if p, ok := ctx.GetParent().(*parser.CreateStatementContext); ok {
		switch {
		case p.REPLACE() != nil:
			stmt.Mode = ast.TranslationsReplace
		case p.MODIFY() != nil:
			stmt.Mode = ast.TranslationsModify
		}
	}

	for _, e := range ctx.AllTranslationEntry() {
		ec, ok := e.(*parser.TranslationEntryContext)
		if !ok {
			continue
		}
		lits := ec.AllSTRING_LITERAL()
		if len(lits) != 2 {
			continue
		}
		stmt.Entries = append(stmt.Entries, ast.TranslationEntry{
			Source: unquoteStringLit(lits[0]),
			Target: unquoteStringLit(lits[1]),
		})
	}

	b.statements = append(b.statements, stmt)
}

// translationScopeName is the `in` of a translations statement as written:
// `Module`, or `Module.Document` for one document (ako/mxcli#3172).
func translationScopeName(qn parser.IQualifiedNameContext) string {
	parts := make([]string, 0, 2)
	for _, id := range qn.AllIdentifierOrKeyword() {
		parts = append(parts, identifierOrKeywordText(id))
	}
	return strings.Join(parts, ".")
}
