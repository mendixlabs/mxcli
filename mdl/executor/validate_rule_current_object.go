// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ruleCurrentObjectViolations reports `$currentObject` in a rule outside a
// find/filter predicate or an aggregate's expression. Measured on MxBuild
// 11.18.0 (check-gap sweep 12 f240): `return $currentObject/Qty > 1` in a rule
// is CE0109 "Undefined variable", and check passed it. A rule is not run
// through the microflow validator, whose MDL098 now judges the same name by
// position for microflows and nanoflows, so it is checked here on its own.
func ruleCurrentObjectViolations(rule *ast.CreateRuleStmt) []linter.Violation {
	if rule == nil || rule.Excluded {
		return nil
	}
	for _, p := range rule.Parameters {
		if strings.EqualFold(p.Name, "currentObject") {
			return nil
		}
	}
	found := false
	var walk func(rv reflect.Value)
	walk = func(rv reflect.Value) {
		if found {
			return
		}
		switch rv.Kind() {
		case reflect.Interface, reflect.Pointer:
			if rv.IsNil() {
				return
			}
			if e, ok := rv.Interface().(ast.Expression); ok {
				for _, r := range exprcheck.VariableReferences(microflowExprSource(e)) {
					if strings.EqualFold(r.Name, "currentObject") {
						found = true
						return
					}
				}
				return
			}
			switch s := rv.Interface().(type) {
			case *ast.ListOperationStmt:
				cp := *s
				cp.Condition = nil
				walk(reflect.ValueOf(cp))
				return
			case *ast.AggregateListStmt:
				cp := *s
				cp.Expression = nil
				walk(reflect.ValueOf(cp))
				return
			}
			walk(rv.Elem())
		case reflect.Struct:
			for i := 0; i < rv.NumField(); i++ {
				if rv.Type().Field(i).IsExported() {
					walk(rv.Field(i))
				}
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < rv.Len(); i++ {
				walk(rv.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(rule.Body))
	if !found {
		return nil
	}
	return []linter.Violation{{
		RuleID:   undefinedVariableRule,
		Severity: linter.SeverityError,
		Message: fmt.Sprintf("rule %s reads $currentObject, which a rule defines only inside a find/filter predicate or an "+
			"aggregate's expression — the build fails CE0109 \"Undefined variable 'currentObject'\"", rule.Name),
		Location:   linter.Location{Module: rule.Name.Module, DocumentType: "rule", DocumentName: rule.Name.Name},
		Suggestion: "Read the rule's parameter instead, e.g. $" + firstParamName(rule) + "/<Attribute>.",
	}}
}

func firstParamName(rule *ast.CreateRuleStmt) string {
	if len(rule.Parameters) > 0 {
		return rule.Parameters[0].Name
	}
	return "Param"
}
