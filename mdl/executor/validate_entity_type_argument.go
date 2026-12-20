// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// entityTypeArgumentRule is MDL-JA04: an entity-type parameter of a Java or
// JavaScript action given anything but one entity (ako/mxcli#3055). The value
// is stored as an EntityIdentifier, and an `if … then … else` or a
// concatenation there makes the project impossible to load in mx check and
// Studio Pro. exec refuses it in the flow builder (checkedEntityTypeArgument),
// which `check` runs only for actions the project already holds; this rule
// covers the actions the script itself creates.
const entityTypeArgumentRule = "MDL-JA04"

// entityTypeArgumentNamesOneEntity is the one-entity test for an argument's text, the
// same test checkedEntityTypeArgument applies after resolving a variable.
func entityTypeArgumentNamesOneEntity(expr ast.Expression) bool {
	if isEmptyJavaActionArgument(expr) {
		return true
	}
	text := strings.TrimSpace(expressionToString(javaActionArgumentValue(expr)))
	text = strings.ReplaceAll(strings.Trim(text, "'"), `"`, "")
	if v, ok := strings.CutPrefix(text, "$"); ok {
		return isPlainIdentifier(v)
	}
	return isEntityQualifiedName(text)
}

// ValidateEntityTypeArguments reports MDL-JA04 for calls, in the script's
// microflows, nanoflows and rules, to actions the script creates.
func ValidateEntityTypeArguments(prog *ast.Program) []linter.Violation {
	if prog == nil {
		return nil
	}
	entityParams := map[string]map[string]bool{} // codeActionKey -> parameter names
	record := func(javaScript bool, name ast.QualifiedName, params []ast.JavaActionParam) {
		for _, p := range params {
			if p.Type.Kind != ast.TypeEntityTypeParam {
				continue
			}
			key := codeActionKey(javaScript, name.String())
			if entityParams[key] == nil {
				entityParams[key] = map[string]bool{}
			}
			entityParams[key][p.Name] = true
		}
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateJavaActionStmt:
			record(false, s.Name, s.Parameters)
		case *ast.CreateJavaScriptActionStmt:
			record(true, s.Name, s.Parameters)
		}
	}
	if len(entityParams) == 0 {
		return nil
	}

	var out []linter.Violation
	check := func(kind string, owner ast.QualifiedName, body []ast.MicroflowStatement) {
		walkFlowStatements(body, func(st ast.MicroflowStatement) {
			var key, what string
			var args []ast.CallArgument
			switch c := st.(type) {
			case *ast.CallJavaActionStmt:
				key, what, args = codeActionKey(false, c.ActionName.String()), "call java action "+c.ActionName.String(), c.Arguments
			case *ast.CallJavaScriptActionStmt:
				key, what, args = codeActionKey(true, c.ActionName.String()), "call javascript action "+c.ActionName.String(), c.Arguments
			default:
				return
			}
			for _, a := range args {
				if !entityParams[key][a.Name] || entityTypeArgumentNamesOneEntity(a.Value) {
					continue
				}
				out = append(out, linter.Violation{
					RuleID:   entityTypeArgumentRule,
					Severity: linter.SeverityError,
					Location: linter.Location{Module: owner.Module, DocumentType: kind, DocumentName: owner.Name},
					Message: fmt.Sprintf("%s: parameter %s takes an entity — a qualified name like 'Module.Entity', "+
						"or a variable holding an object of it — not %s (Studio Pro cannot load the project with any other value)",
						what, a.Name, strings.TrimSpace(expressionToString(javaActionArgumentValue(a.Value)))),
					Suggestion: "Use one call per entity, behind a decision",
				})
			}
		})
	}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateMicroflowStmt:
			check("microflow", s.Name, s.Body)
		case *ast.CreateNanoflowStmt:
			check("nanoflow", s.Name, s.Body)
		case *ast.CreateRuleStmt:
			check("rule", s.Name, s.Body)
		case *ast.CreateTestflowStmt:
			check("testflow", s.Name, s.Body)
		}
	}
	return out
}
