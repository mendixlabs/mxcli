// SPDX-License-Identifier: Apache-2.0

package exprcheck

import (
	"github.com/mendixlabs/mxcli/mdl/exprcheck/hints"
)

// Expression rules found by check-gap sweep 11 (f223 f224 f226 f228 f229
// f230), each measured on MxBuild 11.18.0, one project per case. Every
// rejected case is CE0117 "Error(s) in expression.":
//
//	if 1 then 'a' else 'b', if $I/Name then …       a condition that is not a Boolean
//	if true then 1 else 'a', … then true else 'a'   branches of two different kinds
//	@Sp.C (Integer) into a String, a String one into an Integer
//	toString($I)                                      toString of an object
//	empty + 1, 1 - empty, $I/Qty + empty              empty as an arithmetic operand
//	true + 1, true + false                            '+' on a Boolean
//
// Clean controls: `if $I/Qty > 1 then …`, `if true then 1 else 2.5` into a
// Decimal, `if true then 'a' else empty`, an Integer constant into a Decimal or
// concatenated to a String, `toString($I/Qty)`, `toString(true)`, `$I/Qty =
// empty`, `1 + 1`.

// ConstantKindReader is the optional half of a CatalogReader that answers a
// constant's type. A reader without it leaves every constant of unknown kind,
// as before.
type ConstantKindReader interface {
	ConstantKind(qn string) (TypeKind, bool)
}

func constantKind(n *ConstantRef, ctx Context) TypeKind {
	if r, ok := ctx.Catalog.(ConstantKindReader); ok && n.QName != "" {
		if k, ok := r.ConstantKind(n.QName); ok {
			return k
		}
	}
	return KindUnknown
}

// valueKind reports whether k is a primitive value kind an if-expression's
// branches can be compared on.
func valueKind(k TypeKind) bool {
	switch k {
	case KindBoolean, KindString, KindInteger, KindLong, KindDecimal, KindDateTime:
		return true
	}
	return false
}

func numberKind(k TypeKind) bool {
	return k == KindInteger || k == KindLong || k == KindDecimal
}

// checkIfThenElse is the condition (E009) and the branches (E020) of an
// if-expression. Only kinds that are known are judged; `empty` in a branch is
// clean, and so is a mix of numbers.
func checkIfThenElse(cond, thn, els RobustExpr, ctx Context, p Position) []Hint {
	var out []Hint
	if cond != nil {
		if k := argKind(cond, ctx); valueKind(k) && k != KindBoolean {
			out = append(out, Hint{
				Code:     "E009",
				Slug:     "slot-type-mismatch",
				Severity: hints.SeverityError,
				Where:    hintsLocation(ctx, cond.Pos()),
				YouWrote: "if <" + typeKindName(k) + ">",
				Problem: "An if-expression's condition must be a Boolean, and this one is " + withArticle(typeKindName(k)) +
					": mxbuild rejects it with CE0117 \"Error(s) in expression.\"",
				Fix: "Compare it to make a Boolean, for example `if $Value > 0 then …`.",
			})
		}
	}
	if thn == nil || els == nil {
		return out
	}
	tk, ek := argKind(thn, ctx), argKind(els, ctx)
	if !valueKind(tk) || !valueKind(ek) || tk == ek || (numberKind(tk) && numberKind(ek)) {
		return out
	}
	return append(out, Hint{
		Code:     "E020",
		Slug:     "if-branch-kinds",
		Severity: hints.SeverityError,
		Where:    hintsLocation(ctx, p),
		YouWrote: "then <" + typeKindName(tk) + "> else <" + typeKindName(ek) + ">",
		Problem: "An if-expression's branches must give the same type, and these are " + withArticle(typeKindName(tk)) +
			" and " + withArticle(typeKindName(ek)) + ": mxbuild rejects it with CE0117 \"Error(s) in expression.\"",
		Fix: "Make both branches the same type, converting one with toString(...), parseInteger(...) or parseDecimal(...).",
	})
}

// checkPlusOperands is E019 for '+' without a String side: an operand that is
// `empty` or a Boolean. With a String side, E004 judges the concatenation.
func checkPlusOperands(left, right RobustExpr, ctx Context, opTok Token) []Hint {
	lk, rk := argKind(left, ctx), argKind(right, ctx)
	if lk == KindString || rk == KindString {
		return nil
	}
	for _, k := range []TypeKind{lk, rk} {
		var what string
		switch k {
		case KindEmpty:
			what = "empty"
		case KindBoolean:
			what = "a Boolean"
		default:
			continue
		}
		return []Hint{arithmeticOperandHint(ctx, opTok, what)}
	}
	return nil
}

func arithmeticOperandHint(ctx Context, opTok Token, what string) Hint {
	fix := "Use a number: convert text with parseInteger(...) / parseDecimal(...)."
	switch what {
	case "a DateTime":
		fix = "Use the date functions instead: addDays(...), daysBetween(...), secondsBetween(...)."
	case "empty":
		fix = "Test for empty first (`if $Value = empty then … else …`), and do the arithmetic on a value."
	}
	return Hint{
		Code:     "E019",
		Slug:     "arithmetic-operand-kind",
		Severity: hints.SeverityError,
		Where:    hintsLocation(ctx, opTok.Pos),
		YouWrote: opTok.Text,
		Problem: "'" + opTok.Text + "' is arithmetic on numbers, and one operand is " + what +
			": mxbuild rejects this with CE0117 \"Error(s) in expression.\"",
		Fix: fix,
	}
}
