// SPDX-License-Identifier: Apache-2.0

package exprcheck

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/exprcheck/hints"
)

// checkTargetKind compares an expression with the declared type of the variable
// it initialises, the variable it is assigned to, or the flow it is returned from.
//
// `declare $X Integer = 'abc'`, `set $X = 'abc'` and a `return 'abc'` in a flow
// that returns Integer all passed `mxcli check` and `exec`, and failed the build:
// CE0117 "Error(s) in expression" on MxBuild, CE0844 "The expression is of type
// String but should be of type Integer/Long" on Mendix CLI 2. The slot table had
// declared all three (`DeclareType`, `TargetVariable`, `MicroflowReturn`) and
// nothing resolved them, because checkSlotKind skips every slot with a ResolveBy
// — the same gap #2096 closed for a call argument.
//
// The predicate is the one for call arguments, and for the same reason: the three
// positions were measured as a 6 x 12 matrix on MxBuild 11.16.1 (216 microflows,
// one `mx check`) and are identical to each other and to what callArgAccepted
// already encodes — Integer and Long pass into each other and widen into Decimal,
// every other primitive mismatch is CE0117. See TestTargetKindMatrix.
//
// Both sides must be a known primitive, or an enumeration (ako/mxcli#3092: a
// String into an enumeration variable or return, an enumeration into a
// primitive one). A target of object or list type, an expression of unknown
// kind and `empty` are silence, not an error: exec refuses what check reports. `empty` for a Boolean is a measured CE0117 and
// stays unreported here exactly as it does for a call argument.
func checkTargetKind(expr RobustExpr, ctx Context) []Hint {
	want := ctx.Target
	if want == KindBinary {
		// Measured for a REST call's binary body only; a Binary declare, set
		// or return is not, so it stays silent like every other non-primitive.
		if base, _ := splitSlotQual(ctx.SlotPath); base == BinaryBodySlot {
			return checkBinaryTarget(expr, ctx)
		}
		return nil
	}
	if want == KindEnumeration {
		return checkEnumTarget(expr, ctx)
	}
	if !primitiveKind(want) {
		return nil
	}
	if base, _ := splitSlotQual(ctx.SlotPath); base == RestCallTimeoutSlot {
		return checkRestCallTimeout(expr, ctx)
	}
	got := argKind(expr, ctx)
	if gotEnum := exprEnumQN(expr, ctx); gotEnum != "" {
		got = KindEnumeration
	}
	if got == KindEnumeration {
		// `declare $S String = $Obj/Status` is CE0117 (measured on 11.14.0,
		// ako/mxcli#3092): an enumeration converts to nothing implicitly.
		return enumIntoPrimitive(expr, ctx, want)
	}
	if !primitiveKind(got) || callArgAccepted(want, "", got, "") {
		return nil
	}
	if coveredByDecimalIntoInteger(expr, ctx, want, got) {
		return nil
	}
	wantName, gotName := typeKindName(want), typeKindName(got)
	where := hintsLocation(ctx, expr.Pos())
	where.Context = "value for a " + wantName + " variable or return"
	return []Hint{{
		Code:     "E009",
		Slug:     "slot-type-mismatch",
		Severity: hints.SeverityError,
		Where:    where,
		YouWrote: "<" + gotName + ">",
		Problem: "This position holds " + withArticle(wantName) + ", but the expression is " +
			withArticle(gotName) + ". Mendix converts only from Integer or Long to Decimal (and " +
			"between Integer and Long); anything else is CE0117 \"Error(s) in expression\".",
		Fix: callArgFix(want, "", got),
	}}
}

// checkEnumTarget is checkTargetKind for an enumeration variable or an
// enumeration-returning flow (ako/mxcli#3092). Measured with mx check on
// 11.14.0: `declare $E enum M.E = 'Completed'`, the same with a String
// variable, and `return 'Completed'` from a flow returning enum M.E are each
// CE0117; a qualified value, an enumeration attribute and `empty` are clean.
// The call-argument predicate decides, so only a primitive or a KNOWN other
// enumeration is reported; an object (perhaps a bare-named enumeration
// variable) and an expression of unknown kind are silent.
func checkEnumTarget(expr RobustExpr, ctx Context) []Hint {
	got := argKind(expr, ctx)
	gotEnum := exprEnumQN(expr, ctx)
	if gotEnum != "" {
		got = KindEnumeration
	}
	if callArgAccepted(KindEnumeration, ctx.TargetRef, got, gotEnum) {
		return nil
	}
	wantName := callArgTypeName(KindEnumeration, ctx.TargetRef)
	gotName := callArgTypeName(got, gotEnum)
	where := hintsLocation(ctx, expr.Pos())
	where.Context = "value for an Enumeration variable or return"
	fix := callArgFix(KindEnumeration, ctx.TargetRef, got)
	if lit, ok := unwrapParens(expr).(*StringLit); ok && ctx.TargetRef != "" {
		fix = ctx.TargetRef + "." + lit.Value
	}
	return []Hint{{
		Code:     "E009",
		Slug:     "slot-type-mismatch",
		Severity: hints.SeverityError,
		Where:    where,
		YouWrote: "<" + gotName + ">",
		Problem: "This position holds " + withArticle(wantName) + ", but the expression is " +
			withArticle(gotName) + ". An enumeration value is written Module.Enum.Value, never " +
			"as a String; anything else is CE0117 \"Error(s) in expression\".",
		Fix: fix,
	}}
}

// enumIntoPrimitive reports an enumeration value stored in, or returned as, a
// primitive (ako/mxcli#3092).
func enumIntoPrimitive(expr RobustExpr, ctx Context, want TypeKind) []Hint {
	wantName := typeKindName(want)
	where := hintsLocation(ctx, expr.Pos())
	where.Context = "value for a " + wantName + " variable or return"
	fix := "Store it in an Enumeration variable, or compare it with Module.Enum.Value."
	if want == KindString {
		fix = "Convert it with getKey(...) or getCaption(...)."
	}
	return []Hint{{
		Code:     "E009",
		Slug:     "slot-type-mismatch",
		Severity: hints.SeverityError,
		Where:    where,
		YouWrote: "<Enumeration>",
		Problem: "This position holds " + withArticle(wantName) + ", but the expression is an " +
			"Enumeration. Mendix does not convert an enumeration implicitly; this is CE0117 " +
			"\"Error(s) in expression\".",
		Fix: fix,
	}}
}

func primitiveKind(k TypeKind) bool {
	switch k {
	case KindBoolean, KindString, KindInteger, KindLong, KindDecimal, KindDateTime:
		return true
	}
	return false
}

// coveredByDecimalIntoInteger reports whether MDL041 (mdl/executor,
// checkNumericAssignment) already reports this one. It flags a COMPUTED Decimal —
// arithmetic, or a Decimal-returning built-in such as secondsBetween() — assigned
// to an Integer or Long by DECLARE or SET, with a message that names the cause
// and without needing a project. Reporting it again here would print one problem
// twice. A bare Decimal literal or variable, and any RETURN, are not MDL041's, so
// they stay reported here.
func coveredByDecimalIntoInteger(expr RobustExpr, ctx Context, want, got TypeKind) bool {
	if got != KindDecimal || (want != KindInteger && want != KindLong) {
		return false
	}
	if base, _ := splitSlotQual(ctx.SlotPath); base != "DeclareStmt.InitialValue" && base != "MfSetStmt.Value" {
		return false
	}
	switch n := unwrapParens(expr).(type) {
	case *BinExpr:
		switch n.Op {
		case "+", "-", "*", "div", ":", "mod":
			return true
		}
	case *CallExpr:
		_, known := funcTable[n.Name]
		return known
	}
	return false
}

// RestCallTimeoutSlot is the slot of a REST call's timeout, in seconds.
const RestCallTimeoutSlot = "RestCall.Timeout"

// checkRestCallTimeout is checkTargetKind for a REST call's timeout
// (ako/mxcli#3093). Measured with mx check on Mendix 11.14.0, one microflow
// each: an Integer literal and a Long variable build; 1.5 * 2, a Decimal
// variable, 'abc' and millisecondsBetween(...) are each CE0233 "The expression
// for 'Timeout (s)' should be an integer." — so the call-argument predicate
// for an Integer decides, and the message names CE0233 rather than CE0117. A
// computed Decimal is reported here too: MDL041 covers only DECLARE and SET.
func checkRestCallTimeout(expr RobustExpr, ctx Context) []Hint {
	got := argKind(expr, ctx)
	if !primitiveKind(got) || callArgAccepted(KindInteger, "", got, "") {
		return nil
	}
	gotName := typeKindName(got)
	where := hintsLocation(ctx, expr.Pos())
	where.Context = "call rest service timeout"
	fix := "Give the timeout an Integer: a whole number of seconds, or an Integer or Long variable."
	if got == KindDecimal {
		fix = "Round the value (round/floor/ceil), or give the timeout a whole number of seconds."
	}
	return []Hint{{
		Code:     "E009",
		Slug:     "slot-type-mismatch",
		Severity: hints.SeverityError,
		Where:    where,
		YouWrote: "Timeout: <" + gotName + ">",
		Problem: "The timeout of a REST call is a whole number of seconds (Integer or Long), but the " +
			"expression is " + withArticle(gotName) + ". Mendix refuses this with CE0233 \"The expression " +
			"for 'Timeout (s)' should be an integer.\"",
		Fix: fix,
	}}
}

// BinaryBodySlot is the slot of a REST call's binary request body.
const BinaryBodySlot = "RestCall.BinaryBody"

// checkBinaryTarget is checkTargetKind for a position that takes the bytes of a
// Binary expression: a REST call's binary body (mendixlabs/mxcli#1897).
// Measured on 11.12.6, one microflow each: a FileDocument's or Image's Contents
// and `empty` build; the object itself, a String literal and a String member
// are CE0117. So anything of known kind but Binary is reported, and an object
// is told to name its Contents member.
func checkBinaryTarget(expr RobustExpr, ctx Context) []Hint {
	got := argKind(expr, ctx)
	switch got {
	case KindBinary, KindEmpty, KindUnknown, KindAny:
		return nil
	}
	gotName := typeKindName(got)
	fix := "Write an expression of type Binary: the Contents member of a FileDocument or Image."
	if got == KindObject {
		gotName = "object"
		if v, ok := unwrapParens(expr).(*VariableExpr); ok {
			fix = "Send the file's bytes: write $" + strings.TrimPrefix(v.Name, "$") + "/Contents."
		}
	}
	where := hintsLocation(ctx, expr.Pos())
	where.Context = "binary request body"
	return []Hint{{
		Code:     "E009",
		Slug:     "slot-type-mismatch",
		Severity: hints.SeverityError,
		Where:    where,
		YouWrote: "<" + gotName + ">",
		Problem: "A binary body sends the bytes of a Binary expression, but this is " +
			binaryArticle(gotName) + "; mxbuild rejects it with CE0117 \"Error(s) in expression\".",
		Fix: fix,
	}}
}

// binaryArticle is withArticle, which knows the type names, extended to "object".
func binaryArticle(name string) string {
	if name == "object" {
		return "an object"
	}
	return withArticle(name)
}
