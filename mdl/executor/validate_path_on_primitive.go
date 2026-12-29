// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// pathOnPrimitiveRule: an attribute path on a variable that holds a value, not
// an object (check-gap f292).
const pathOnPrimitiveRule = "MDL-PATH01"

// checkPathOnPrimitive reports `$S/Name` with $S a String, Integer, Long,
// Decimal, Boolean or DateTime parameter. Measured on MxBuild 11.18.0
// (check-gap f292): a path on a String parameter, an Integer and a Boolean
// one is each CE0117 "Error(s) in expression."; `$I/Name` on an object
// parameter builds. Only parameters are judged: their type is stated, and no
// statement can rebind them.
func (v *microflowValidator) checkPathOnPrimitive(params []ast.MicroflowParam, body []ast.MicroflowStatement) {
	if v.skipCEGapRules() {
		return
	}
	kinds := map[string]string{}
	for _, p := range params {
		switch p.Type.Kind {
		case ast.TypeString, ast.TypeInteger, ast.TypeLong, ast.TypeDecimal, ast.TypeBoolean, ast.TypeDateTime:
			kinds[p.Name] = p.Type.Kind.String()
		}
	}
	if len(kinds) == 0 {
		return
	}
	reported := map[string]bool{}
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		for _, p := range statementProducedVars(s) {
			delete(kinds, p.name)
		}
		for _, e := range statementOwnExpressions(s) {
			if exprHasSlashDollarDivision(e) {
				// `$Dec / $Dec2` parses as a path; MDL045 reports it as the
				// division it is.
				continue
			}
			for _, name := range predicatePathVariables(e) {
				kind, ok := kinds[name]
				if !ok || reported[name] {
					continue
				}
				reported[name] = true
				v.addViolation(pathOnPrimitiveRule, linter.SeverityError,
					fmt.Sprintf("$%s is %s, not an object, so it has no attributes to follow a path to — mxbuild "+
						"rejects `$%s/…` with CE0117 \"Error(s) in expression.\"", name, article(kind)+" "+kind, name),
					fmt.Sprintf("Use $%s itself, or pass the object whose attribute you want.", name))
			}
		}
	})
}
