// SPDX-License-Identifier: Apache-2.0

package exprcheck

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/exprcheck/hints"
)

// Operator rules found by check-gap parity sweep 9 (f198 f199 f200), each
// measured on MxBuild 11.16.1, every one CE0117 "Error(s) in expression.":
//
//	$I/Name - 1, 1 - 'a', 'a' * 2, 'a' div 2, 'a' mod 2, $I/Name - $I/Qty  arithmetic on a String
//	true - 1                                                             arithmetic on a Boolean
//	[%CurrentDateTime%] - [%CurrentDateTime%]                            arithmetic on a DateTime
//	true < false, $F < true, $O/F >= false                               ordering Booleans
//	$O/S < Sp.E.B (same enumeration)                                     ordering an enumeration
//	Sp.E.A = Sp.F.X, $O/S != Sp.F.X, $V = Sp.F.X                         two different enumerations
//
// The controls are clean: `$O/S = Sp.E.B`, and `'x' + 1` (+ concatenates, and
// is E004's). Only an operand whose kind is known is judged.

// orderingOps are the comparisons that need an order; = and != need none.
var orderingOps = map[string]bool{"<": true, "<=": true, ">": true, ">=": true}

// checkOperandKinds is the comparison half: ordering a Boolean or an
// enumeration, and comparing values of two different enumerations. E018, the
// same code as the other comparisons MxBuild cannot make.
func checkOperandKinds(left, right RobustExpr, op string, ctx Context, opTok Token) []Hint {
	lq, lEnum := enumOperandQN(left, ctx)
	rq, rEnum := enumOperandQN(right, ctx)
	if orderingOps[op] {
		var what string
		switch {
		case argKind(left, ctx) == KindBoolean && argKind(right, ctx) == KindBoolean:
			what = "Booleans: true and false have no order"
		case lEnum || rEnum:
			what = "an enumeration: its values have no order in an expression, even values of the same enumeration"
		default:
			return nil
		}
		return []Hint{{
			Code:     "E018",
			Slug:     "comparison-kind-mismatch",
			Severity: hints.SeverityError,
			Where:    hintsLocation(ctx, opTok.Pos),
			YouWrote: op,
			Problem:  "Ordering " + what + ", and mxbuild rejects '" + op + "' here with CE0117 \"Error(s) in expression.\"",
			Fix:      "Compare with = or !=, or order on a value that has one (a number, a String, a DateTime).",
		}}
	}
	if lq == "" || rq == "" || strings.EqualFold(lq, rq) {
		return nil
	}
	return []Hint{{
		Code:     "E018",
		Slug:     "comparison-kind-mismatch",
		Severity: hints.SeverityError,
		Where:    hintsLocation(ctx, opTok.Pos),
		YouWrote: op,
		Problem: "Comparing a value of enumeration " + lq + " with a value of " + rq + ": an enumeration compares only " +
			"with its own values, and mxbuild rejects this with CE0117 \"Error(s) in expression.\"",
		Fix: "Compare with a value of " + lq + ", or compare the captions or names: getCaption(...) / getKey(...).",
	}}
}

// enumOperandQN reports whether e is an enumeration value, and which
// enumeration when that is known: an enumeration attribute path, an
// enumeration variable, or a literal Module.Enum.Value the catalog knows.
func enumOperandQN(e RobustExpr, ctx Context) (string, bool) {
	switch n := unwrapParens(e).(type) {
	case *AttributePathExpr:
		if ctx.Catalog == nil {
			break
		}
		if qn, ok := attributePathEnumQN(n, ctx); ok {
			return qn, true
		}
	case *VariableExpr:
		if qn, ok := variableEnumQN(n, ctx); ok {
			return qn, true
		}
	case *QNameExpr:
		if ctx.Catalog == nil || n.Module == "" || n.Name == "" || n.Sub == "" {
			break
		}
		qn := n.Module + "." + n.Name
		if _, ok := ctx.Catalog.EnumCases(qn); ok {
			return qn, true
		}
	}
	return "", argKind(e, ctx) == KindEnumeration
}

// checkArithmeticOperands is E019: `-`, `*`, `div`, `:` or `mod` with an
// operand that is not a number. `+` is not judged here — it concatenates
// Strings, and E004 covers what it cannot concatenate.
func checkArithmeticOperands(left, right RobustExpr, op string, ctx Context, opTok Token) []Hint {
	for _, side := range []RobustExpr{left, right} {
		var what string
		switch argKind(side, ctx) {
		case KindString:
			what = "a String"
		case KindBoolean:
			what = "a Boolean"
		case KindDateTime:
			what = "a DateTime"
		default:
			continue
		}
		fix := "Use a number: convert text with parseInteger(...) / parseDecimal(...)."
		if what == "a DateTime" {
			fix = "Use the date functions instead: addDays(...), daysBetween(...), secondsBetween(...)."
		}
		return []Hint{{
			Code:     "E019",
			Slug:     "arithmetic-operand-kind",
			Severity: hints.SeverityError,
			Where:    hintsLocation(ctx, opTok.Pos),
			YouWrote: op,
			Problem: "'" + op + "' is arithmetic on numbers, and one operand is " + what +
				": mxbuild rejects this with CE0117 \"Error(s) in expression.\"",
			Fix: fix,
		}}
	}
	return nil
}
