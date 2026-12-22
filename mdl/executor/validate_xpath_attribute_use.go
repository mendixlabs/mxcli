// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// Two XPath uses of an attribute that mxbuild refuses, found by check-gap
// parity sweep 9 (f206 f207). Measured on MxBuild 11.16.1, in a microflow
// retrieve and a list view's database source, each CE0161 "Error(s) in XPath
// constraint.":
//
//	[P = 'x'], P != empty                    P a HashedString — a hash is never queryable
//	contains(D, 'x')                         D a DateTime
//	contains(S, 'x')                         S an Enumeration
//	starts-with(Qty, '1')                    Qty an Integer
//	contains(V, '1'), ends-with(V, '1')      V a Long, Decimal, Boolean or AutoNumber
//	contains(Name, 'x')                      Name a String — clean
//
// Only an attribute of the constrained entity itself (a one-step path) is
// judged, and only when its type is known.

// xpathStringFunctions take a String attribute as their first argument.
var xpathStringFunctions = map[string]bool{"contains": true, "starts-with": true, "ends-with": true}

// xpathAttributeUseProblems reports each hashed attribute the constraint
// names, and each string function given an attribute that is not a String.
func xpathAttributeUseProblems(ctx *ExecContext, sc *scriptContext, e ast.Expression, entityQN string) []string {
	var out []string
	seen := map[string]bool{}
	walkXPathAttributeUses(e, func(attr, fn string) {
		at, ok := retrieveAttributeType(ctx, sc, entityQN, attr)
		if !ok {
			return
		}
		var p string
		switch {
		case at.Kind == ast.TypeHashedString:
			p = fmt.Sprintf("the constraint names %s, a hashed string: its stored value is a hash, which XPath cannot "+
				"query — mxbuild rejects the constraint (CE0161 \"Error(s) in XPath constraint\")", attr)
		case fn != "" && at.Kind != ast.TypeString && at.Kind != ast.TypeUnknown:
			p = fmt.Sprintf("the constraint passes %s (%s) to %s(), which takes a String attribute — mxbuild rejects the "+
				"constraint (CE0161 \"Error(s) in XPath constraint\")", attr, xpathOperandTypeName(at), fn)
		default:
			return
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	})
	return out
}

// walkXPathAttributeUses calls fn for each attribute of the constrained entity
// the constraint uses: in a comparison (fn ""), or as the first argument of a
// string function (fn the function's name).
func walkXPathAttributeUses(e ast.Expression, fn func(attr, function string)) {
	switch x := e.(type) {
	case *ast.SourceExpr:
		walkXPathAttributeUses(x.Expression, fn)
	case *ast.ParenExpr:
		walkXPathAttributeUses(x.Inner, fn)
	case *ast.UnaryExpr:
		walkXPathAttributeUses(x.Operand, fn)
	case *ast.FunctionCallExpr:
		name := strings.ToLower(x.Name)
		if xpathStringFunctions[name] && len(x.Arguments) > 0 {
			if attr, ok := xpathMemberName(x.Arguments[0]); ok {
				fn(attr, name)
			}
			return
		}
		for _, a := range x.Arguments {
			walkXPathAttributeUses(a, fn)
		}
	case *ast.BinaryExpr:
		switch strings.ToLower(x.Operator) {
		case "and", "or":
			walkXPathAttributeUses(x.Left, fn)
			walkXPathAttributeUses(x.Right, fn)
		case "=", "!=", "<>", "<", ">", "<=", ">=":
			for _, side := range []ast.Expression{x.Left, x.Right} {
				if attr, ok := xpathMemberName(side); ok {
					fn(attr, "")
				}
			}
		}
	}
}
