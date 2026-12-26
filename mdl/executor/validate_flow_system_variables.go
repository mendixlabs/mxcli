// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// Rule IDs for the flow's system variables.
const (
	// reservedFlowVariableRule: a parameter or variable named like a system
	// variable (CE0110).
	reservedFlowVariableRule = "MDL143"
	// nanoflowSystemVariableRule: a microflow-only system variable read in a
	// nanoflow (CE0109).
	nanoflowSystemVariableRule = "MDL144"
)

// reservedFlowVariableNames are the names a microflow or nanoflow parameter or
// variable may not take. Measured on MxBuild 11.18.0 (check-gap f259), one flow
// per name, each a String parameter: in a microflow `currentUser`,
// `latestError`, `currentObject`, `currentSession`, `latestHttpResponse`,
// `latestSoapFault` and `currentDeviceType` are CE0110 "Variable name
// 'currentUser' is reserved.", and so is a variable declared as
// `$currentSession`, `$latestHttpResponse`, `$currentObject` or
// `$currentUser`. In a nanoflow only `currentObject` and `latestError` are:
// `currentUser`, `currentSession` and `currentDeviceType` build clean there,
// because a nanoflow has no such variable. The match is exact: `CurrentUser`,
// `currentuser`, `LATESTERROR` and `currentPage` build clean. A nanoflow
// parameter named `latestHttpResponse` or `latestSoapFault` was not measured
// and is not reported.
var reservedFlowVariableNames = map[string]map[string]bool{
	"microflow": {
		"currentUser": true, "latestError": true, "currentObject": true, "currentSession": true,
		"latestHttpResponse": true, "latestSoapFault": true, "currentDeviceType": true,
	},
	"nanoflow": {"currentObject": true, "latestError": true},
}

// microflowOnlySystemVariables are system variables a nanoflow does not have.
// Measured on MxBuild 11.18.0 (check-gap f258): `$currentSession`,
// `$currentUser` and `$currentDeviceType` read in a nanoflow are CE0109
// "Undefined variable 'currentSession'."; `$currentSession != empty` in a
// microflow builds clean, and so does `$latestError` read in a nanoflow.
var microflowOnlySystemVariables = []string{"currentDeviceType", "currentSession", "currentUser"}

// checkReservedFlowVariableNames reports a parameter or produced variable named
// like a system variable (MDL143, CE0110).
func (v *microflowValidator) checkReservedFlowVariableNames(params []ast.MicroflowParam, body []ast.MicroflowStatement) {
	reserved := reservedFlowVariableNames[v.docType]
	if len(reserved) == 0 {
		return
	}
	report := func(name, what string) {
		if !reserved[name] {
			return
		}
		v.addViolation(reservedFlowVariableRule, linter.SeverityError,
			fmt.Sprintf("%s $%s is named like the system variable $%s — mxbuild rejects this with CE0110 "+
				"\"Variable name '%s' is reserved.\"", what, name, name, name),
			fmt.Sprintf("Rename it, e.g. $My%s%s.", string(name[0]-'a'+'A'), name[1:]))
	}
	for _, p := range params {
		report(p.Name, "parameter")
	}
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		for _, p := range statementProducedVars(s) {
			report(p.name, "variable")
		}
	})
}

// checkNanoflowSystemVariables reports a microflow-only system variable read in
// a nanoflow (MDL144, CE0109). A parameter or variable of that name the nanoflow
// declares itself is what the reference means, and is left alone.
func (v *microflowValidator) checkNanoflowSystemVariables(params []ast.MicroflowParam, body []ast.MicroflowStatement) {
	if v.docType != "nanoflow" {
		return
	}
	own := map[string]bool{}
	for _, p := range params {
		own[p.Name] = true
	}
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		for _, p := range statementProducedVars(s) {
			own[p.name] = true
		}
	})
	used := map[string]bool{}
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		for _, name := range statementExpressionVarRefs(s) {
			used[name] = true
		}
	})
	names := make([]string, 0, len(microflowOnlySystemVariables))
	for _, n := range microflowOnlySystemVariables {
		if used[n] && !own[n] {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		v.addViolation(nanoflowSystemVariableRule, linter.SeverityError,
			fmt.Sprintf("$%s does not exist in a nanoflow, which runs in the client — mxbuild rejects this with "+
				"CE0109 \"Undefined variable '%s'.\"", n, n),
			"Pass the value in as a parameter, or read it in a microflow the nanoflow calls.")
	}
}

// flowStatementType marks a nested statement, which the walker visits itself;
// expressionType (flow_declared_match.go) marks an expression.
var flowStatementType = reflect.TypeOf((*ast.MicroflowStatement)(nil)).Elem()

// statementExpressionVarRefs returns the variables the expressions of one
// statement read, without descending into nested statement bodies (the walker
// visits those itself). It reads every field that holds an ast.Expression, by
// reflection, so a statement type added later is covered too.
func statementExpressionVarRefs(s ast.MicroflowStatement) []string {
	var refs []string
	var walk func(rv reflect.Value, depth int)
	walk = func(rv reflect.Value, depth int) {
		if depth > 8 || !rv.IsValid() {
			return
		}
		if rv.Kind() == reflect.Interface || rv.Kind() == reflect.Ptr {
			if rv.IsNil() {
				return
			}
			if rv.Type().Implements(expressionType) {
				if e, ok := rv.Interface().(ast.Expression); ok {
					refs = append(refs, exprVarRefs(e)...)
				}
				return
			}
			if depth > 0 && rv.Type().Implements(flowStatementType) {
				return
			}
			walk(rv.Elem(), depth+1)
			return
		}
		switch rv.Kind() {
		case reflect.Struct:
			for i := 0; i < rv.NumField(); i++ {
				if rv.Type().Field(i).IsExported() {
					walk(rv.Field(i), depth+1)
				}
			}
		case reflect.Slice, reflect.Array:
			if rv.Type().Elem().Implements(flowStatementType) {
				return
			}
			for i := 0; i < rv.Len(); i++ {
				walk(rv.Index(i), depth+1)
			}
		}
	}
	walk(reflect.ValueOf(s), 0)
	return refs
}
