// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

// The Assert activity (Mendix 11.18). Its operand is the asserted boolean
// expression, and its one dialog setting, the failure message, is the
// ADR-0013 property list. New syntax, so an unknown or repeated key is an error
// under every language version (R11).
var assertSettingKeys = []string{"FailureMessage"}

func buildAssertStatement(ctx parser.IAssertStatementContext) *ast.AssertStmt {
	if ctx == nil {
		return nil
	}
	c := ctx.(*parser.AssertStatementContext)
	stmt := &ast.AssertStmt{}
	if e := c.Expression(); e != nil {
		stmt.Expression = buildSourceExpression(e)
	}
	settings, ok := c.AssertSettings().(*parser.AssertSettingsContext)
	if !ok || settings == nil {
		return stmt
	}
	for _, s := range settings.AllAssertSetting() {
		sc, ok := s.(*parser.AssertSettingContext)
		if !ok || sc == nil || sc.IdentifierOrKeyword() == nil || sc.Expression() == nil {
			continue
		}
		if canonicalKey(identifierOrKeywordText(sc.IdentifierOrKeyword()), assertSettingKeys) != "FailureMessage" {
			continue
		}
		// A string literal is the template text, as a log message's is; any
		// other expression is stored as `{1}` with it as the parameter.
		msg := &ast.EmailTemplateClause{}
		if lit := loneStringLiteral(sc.Expression()); lit != nil {
			msg.Text = &ast.LiteralExpr{Kind: ast.LiteralString, Value: unquoteStringLit(lit)}
		} else {
			msg.Text = buildSourceExpression(sc.Expression())
		}
		if tp := sc.TemplateParams(); tp != nil {
			msg.Params = buildTemplateParams(tp)
		}
		stmt.FailureMessage = msg
	}
	return stmt
}

// ExitAssertStatement reports an unknown or repeated settings key.
func (b *Builder) ExitAssertStatement(ctx *parser.AssertStatementContext) {
	settings, ok := ctx.AssertSettings().(*parser.AssertSettingsContext)
	if !ok || settings == nil {
		return
	}
	seen := map[string]bool{}
	for _, s := range settings.AllAssertSetting() {
		sc, ok := s.(*parser.AssertSettingContext)
		if !ok || sc == nil || sc.IdentifierOrKeyword() == nil {
			continue
		}
		line := sc.GetStart().GetLine()
		key := identifierOrKeywordText(sc.IdentifierOrKeyword())
		canonical := canonicalKey(key, assertSettingKeys)
		if canonical == "" {
			b.addError(unknownKeyError(line, "assert", key, assertSettingKeys))
			continue
		}
		if seen[canonical] {
			b.addError(fmt.Errorf("line %d: assert sets %s twice", line, canonical))
			continue
		}
		seen[canonical] = true
	}
}
