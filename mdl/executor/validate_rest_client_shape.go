// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// Check-gap sweep 8 (f182, f183): consumed REST services MxBuild 11.16.1
// rejects, decidable from the statement. Measured there, one service per case:
//
//	path '/items/{id}', no parameter $id                CE7056 "Undefined parameter 'id'."
//	path '/items/{id}', `Query: ($id: String)`          CE7056 (a query parameter is not a path parameter)
//	path '/items/{id}', `Parameters: ($id: String)`     clean
//	BaseUrl 'example.com' or 'ftp://example.com'        CE7247 "URL '…' is invalid. Make sure that you have added the http:// or https:// prefix."
//	BaseUrl 'http://…', 'HTTPS://…'                     clean
//
// A MODIFY OPERATION states only the keys it changes, so its path is not
// judged against parameters it may keep from the stored operation; a dynamic
// base URL is set by each call, so its design-time value is not judged.
const (
	restClientPathParamRule = "MDL-REST07"
	restClientBaseURLRule   = "MDL-REST08"
)

func ValidateRestClientShape(prog *ast.Program) []linter.Violation {
	if prog == nil {
		return nil
	}
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		var name ast.QualifiedName
		var ops []*ast.RestOperationDef
		baseURL, dynamic, baseSet := "", false, false
		switch s := stmt.(type) {
		case *ast.CreateRestClientStmt:
			if s.OpenApiPath != "" {
				continue
			}
			name, ops = s.Name, s.Operations
			baseURL, dynamic, baseSet = s.BaseUrl, s.BaseUrlDynamic, true
		case *ast.AlterRestClientStmt:
			name = s.Name
			for _, a := range s.Actions {
				switch a := a.(type) {
				case *ast.RestClientAddOperationAction:
					ops = append(ops, a.Operation)
				case *ast.RestClientSetAction:
					if a.BaseUrlSet {
						baseURL, dynamic, baseSet = a.BaseUrl, a.BaseUrlDynamic, true
					}
				}
			}
		default:
			continue
		}
		loc := linter.Location{Module: name.Module, DocumentType: "consumed rest service", DocumentName: name.Name}
		if baseSet && !dynamic && !restBaseURLHasScheme(baseURL) {
			out = append(out, linter.Violation{
				RuleID:     restClientBaseURLRule,
				Severity:   linter.SeverityError,
				Location:   loc,
				Message:    fmt.Sprintf("consumed rest service %s: the base URL '%s' does not start with http:// or https:// — mxbuild reports CE7247", name, baseURL),
				Suggestion: "Write the scheme: 'https://" + strings.TrimPrefix(strings.TrimPrefix(baseURL, "ftp://"), "//") + "'.",
			})
		}
		for _, op := range ops {
			if op == nil {
				continue
			}
			declared := map[string]bool{}
			for _, p := range op.Parameters {
				declared[strings.TrimPrefix(p.Name, "$")] = true
			}
			for _, m := range restPathParam.FindAllString(op.Path, -1) {
				param := strings.TrimSuffix(strings.TrimPrefix(m, "{"), "}")
				if param == "" || declared[param] {
					continue
				}
				out = append(out, linter.Violation{
					RuleID:   restClientPathParamRule,
					Severity: linter.SeverityError,
					Location: loc,
					Message: fmt.Sprintf("consumed rest service %s: operation %s has {%s} in its path '%s', and declares no path parameter $%s — "+
						"mxbuild reports CE7056 \"Undefined parameter '%s'.\"", name, op.Name, param, op.Path, param, param),
					Suggestion: fmt.Sprintf("Declare it: `Parameters: ($%s: String)`. A `Query:` parameter is not a path parameter.", param),
				})
			}
		}
	}
	return out
}

// restBaseURLHasScheme is true for an http:// or https:// URL in any case, and
// for a value that is not a literal URL (empty, a constant reference).
func restBaseURLHasScheme(u string) bool {
	t := strings.TrimSpace(u)
	if t == "" || strings.HasPrefix(t, "@") || strings.HasPrefix(t, "{") {
		return true
	}
	l := strings.ToLower(t)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}
