// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// templateArgumentStringRule is the rule ID for "a message template argument
// that is not a String".
const templateArgumentStringRule = "MDL-TEMPLATE03"

// checkTemplateArgumentString refuses a show message, log or validation
// feedback template argument whose kind is known and is not String. Each
// argument of those templates must evaluate to a String; Mendix does not
// convert one, and mx check reports CE0117 "Error(s) in expression" at the
// activity — measured on 11.12.8 for all three with an Integer variable
// (ako/mxcli#1397, upstream mendixlabs/mxcli#1515). A typed template (a Java
// action's text template) is not this: its arguments carry their own type.
//
// Only a kind the script states is refused: literals, the flow's parameters and
// declared variables, and built-in results. Anything that cannot be typed here,
// an attribute path among them, passes.
func (v *microflowValidator) checkTemplateArgumentString(label string, index int, expr ast.Expression) {
	if v.fragment || expr == nil {
		// An alter fragment's variables are declared by the stored flow.
		return
	}
	src := microflowExprSource(expr)
	if src == "" {
		return
	}
	kind := exprcheck.InferSourceKind(src, v.varKinds)
	switch kind {
	case exprcheck.KindUnknown, exprcheck.KindString:
		return
	}
	convert := fmt.Sprintf("toString(%s)", src)
	if kind == exprcheck.KindEnumeration {
		convert = fmt.Sprintf("getCaption(%s)", src)
	}
	v.addViolation(templateArgumentStringRule, linter.SeverityError,
		fmt.Sprintf("%s template argument {%d} is %s, not a String, which the build refuses with CE0117 "+
			"\"Error(s) in expression\"; convert it with %s", label, index, exprcheck.KindName(kind), convert),
		fmt.Sprintf("Write {%d} = %s, or formatDecimal/formatDateTime for a formatted value.", index, convert))
}

// logNodeRule is a log node that is not a String (check-gap f159).
const logNodeRule = "MDL132"

// checkLogNodeString reports a log node whose expression is not a String.
// Measured on MxBuild 11.16.1: `log info node $D 'x'` with $D a Decimal is
// CE0117 "Error(s) in expression."; a String variable or toString(…) builds.
func (v *microflowValidator) checkLogNodeString(expr ast.Expression) {
	if v.fragment || expr == nil {
		return
	}
	src := microflowExprSource(expr)
	if src == "" {
		return
	}
	kind := exprcheck.InferSourceKind(src, v.varKinds)
	switch kind {
	case exprcheck.KindUnknown, exprcheck.KindString:
		return
	}
	v.addViolation(logNodeRule, linter.SeverityError,
		fmt.Sprintf("log node %s is %s, not a String — the build refuses it with CE0117 \"Error(s) in expression\"",
			src, withAn(exprcheck.KindName(kind))),
		fmt.Sprintf("Name the node with a String: node 'MyNode', or node toString(%s).", src))
}
