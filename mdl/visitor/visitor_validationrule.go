// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
	"strings"
)

// ExitCreateValidationRuleStatement builds a CreateValidationRuleStmt from
// CREATE VALIDATION RULE FOR Module.Entity.Attribute <constraint> error message '...' (`feedback '...'` is the deprecated spelling).
func (b *Builder) ExitCreateValidationRuleStatement(ctx *parser.CreateValidationRuleStatementContext) {
	b.recordValidationRuleFeedback(ctx)
	stmt := &ast.CreateValidationRuleStmt{
		Attribute: buildQualifiedName(ctx.QualifiedName()),
	}
	if s := ctx.STRING_LITERAL(); s != nil {
		stmt.Feedback = unquoteStringLit(s)
	}

	constraint, ok := ctx.ValidationRuleConstraint().(*parser.ValidationRuleConstraintContext)
	if !ok || constraint == nil {
		return
	}

	switch {
	case constraint.REGEX() != nil:
		stmt.Kind = ast.ValidationRuleRegEx
		stmt.RegularExpression = buildQualifiedName(constraint.QualifiedName())

	case constraint.RANGE() != nil:
		stmt.Kind = ast.ValidationRuleRange
		rng, ok := constraint.ValidationRuleRange().(*parser.ValidationRuleRangeContext)
		if !ok || rng == nil {
			return
		}
		// The grammar admits `from X to Y`, `from X` and `to Y`. Which bounds
		// are present is the whole signal — it decides Mendix's TypeOfRange —
		// so read the FROM/TO tokens rather than counting literals, which
		// cannot tell a lone `to Y` from a lone `from X`.
		lits := rng.AllLiteral()
		if rng.FROM() != nil && len(lits) > 0 {
			v := rangeBoundText(lits[0])
			stmt.Min = &v
		}
		if rng.TO() != nil && len(lits) > 0 {
			v := rangeBoundText(lits[len(lits)-1])
			stmt.Max = &v
		}
	}

	b.statements = append(b.statements, stmt)
}

// rangeBoundText is a range bound as Mendix stores it. A number is kept as
// written; a string literal is unquoted, because the bound is stored as plain
// text and Mendix parses it by the attribute's type. Kept with its quotes,
// `range from '2020-01-01'` on a DateTime was CE7247 "Value should be empty or
// a valid date (and time) in the format 'yyyy-mm-dd [hh:mm[:ss]]'." on MxBuild
// 11.18.0, so no DateTime range rule could be written (ako/mxcli#3315).
func rangeBoundText(lit interface{ GetText() string }) string {
	text := lit.GetText()
	if strings.HasPrefix(text, "'") {
		return unquoteStringLit(lit)
	}
	return text
}
