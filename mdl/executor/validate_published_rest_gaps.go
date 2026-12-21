// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// Check-gap sweep 4, batch C (mdl-examples/check-gap f80 f81 f82): published
// REST services MxBuild 11.16.1 rejects. Measured there, one service per case:
//
//	service path '/rest/x/v1'                 CE3471 "The path should not start with a /."
//	service path 'rest/x/v1/'                 clean
//	resource '/items'                         CE0357 "The resource name should be a well-formed uri string."
//	two resources 'items'                     CE0331 "Duplicate resource name 'items'."
//	get '' twice                              CE0358 "Operation has a conflicting path 'GET /items'."
//	get 'x' and get 'x/'                      CE0358 (a trailing slash does not tell them apart)
//	get '{id}' and get '{key}'                CE0358 (nor does a path parameter's name)
//	get 'a' and get 'A', or get '' and post ''  clean (case and method do)
//	get '/x'                                  clean
//	get '{id}', microflow without $id         CE1613 "The selected parameter '….id' no longer exists."
//	get '{Id}', microflow with $id            CE0352 "The operation path contains a parameter that is not in the parameter list: 'Id'."
//	get '{a}/{b}', microflow with $a only     CE0352 (… 'b')
//
// The first four need nothing but the statement (MDL129); a path parameter
// needs the microflow's parameters, so it is judged in the reference pass.

const publishedRestShapeRule = "MDL129"

var restPathParam = regexp.MustCompile(`\{[^}]*\}`)

// publishedRestConflictKey is the operation as MxBuild compares it: method,
// resource and path without surrounding slashes, each path parameter alike.
func publishedRestConflictKey(resource, method, path string) string {
	return publishedRestOperationKey(resource, method, restPathParam.ReplaceAllString(path, "{}"))
}

func ValidatePublishedRestShape(prog *ast.Program) []linter.Violation {
	if prog == nil {
		return nil
	}
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreatePublishedRestServiceStmt)
		if !ok {
			continue
		}
		loc := linter.Location{Module: s.Name.Module, DocumentType: "published rest service", DocumentName: s.Name.Name}
		report := func(msg, suggestion string) {
			out = append(out, linter.Violation{RuleID: publishedRestShapeRule, Severity: linter.SeverityError,
				Location: loc, Message: "published rest service " + s.Name.String() + ": " + msg, Suggestion: suggestion})
		}
		if strings.HasPrefix(s.Path, "/") {
			report(fmt.Sprintf("the path '%s' starts with a slash — mxbuild reports CE3471 \"The path should not start with a /.\"", s.Path),
				"Write the path without the leading slash: '"+strings.TrimLeft(s.Path, "/")+"'.")
		}
		resources := map[string]bool{}
		for _, r := range s.Resources {
			if r == nil {
				continue
			}
			if strings.HasPrefix(r.Name, "/") {
				report(fmt.Sprintf("the resource name '%s' starts with a slash — mxbuild reports CE0357 \"The resource name should be "+
					"a well-formed uri string.\"", r.Name), "Name the resource without the slash: '"+strings.TrimLeft(r.Name, "/")+"'.")
			}
			if resources[r.Name] {
				report(fmt.Sprintf("the resource '%s' is declared twice — mxbuild reports CE0331 \"Duplicate resource name '%s'.\"", r.Name, r.Name),
					"Put the operations in one resource block.")
			}
			resources[r.Name] = true
			ops := map[string]bool{}
			for _, op := range r.Operations {
				if op == nil {
					continue
				}
				key := publishedRestConflictKey(r.Name, op.HTTPMethod, op.Path)
				if ops[key] {
					report(fmt.Sprintf("resource '%s' has two %s operations on the path '%s' — a trailing slash or a path parameter's "+
						"name does not tell them apart; mxbuild reports CE0358 \"Operation has a conflicting path …\"",
						r.Name, strings.ToUpper(op.HTTPMethod), op.Path),
						"Give each operation of a method its own path.")
				}
				ops[key] = true
			}
		}
	}
	return out
}

// publishedRestPathParamErrors reports, in the reference pass, an operation
// path naming a parameter its microflow does not have (CE0352, CE1613). The
// match is case-sensitive, as exec's derivation of path parameters is.
func publishedRestPathParamErrors(ctx *ExecContext, sc *scriptContext, s *ast.CreatePublishedRestServiceStmt) []string {
	var errs []string
	var project map[string]*flowSignature
	for _, r := range s.Resources {
		if r == nil {
			continue
		}
		for _, op := range r.Operations {
			if op == nil || !strings.Contains(op.Path, "{") {
				continue
			}
			qn := op.Microflow.String()
			key := strings.ToLower(qn)
			sig, ok := (*flowSignature)(nil), false
			if sc != nil {
				sig, ok = sc.flowParams[key]
			}
			if !ok && ctx != nil && ctx.Connected() {
				if project == nil {
					project = buildFlowSignatures(ctx)
				}
				sig, ok = project[key]
			}
			if !ok || sig == nil {
				continue
			}
			have := map[string]bool{}
			for _, p := range sig.Params {
				have[p.Name] = true
			}
			declared := "no parameters"
			if names := sig.paramNames(); len(names) > 0 {
				declared = "$" + strings.Join(names, ", $")
			}
			for _, m := range restPathParam.FindAllString(op.Path, -1) {
				name := strings.TrimSuffix(strings.TrimPrefix(m, "{"), "}")
				if name == "" || have[name] {
					continue
				}
				errs = append(errs, fmt.Sprintf("published rest service %s: %s '%s' in resource '%s' names the path parameter {%s}, "+
					"but microflow %s has no parameter $%s (it declares %s) — the name must match exactly, case included; "+
					"mxbuild reports CE0352 \"The operation path contains a parameter that is not in the parameter list\" or CE1613",
					s.Name, strings.ToUpper(op.HTTPMethod), op.Path, r.Name, name, qn, name, declared))
			}
		}
	}
	return errs
}

// publishedRestBodyErrors reports an operation whose microflow takes a body it
// cannot have (check-gap f181). A body parameter is one Studio Pro derives as
// the body: an object or a list, not System.HttpRequest / HttpResponse, not
// named in the path. Measured on MxBuild 11.16.1, one operation per project:
//
//	GET or HEAD with any body, a file document included   CE0351 "A GET operation cannot have a body."
//	any method, a body that is not a file document,
//	  and no import mapping                               CE6541 "… needs an import mapping (unless it's a file document)"
//	POST with a System.FileDocument body                  clean
//	GET with a String (query) parameter                   clean
func publishedRestBodyErrors(ctx *ExecContext, sc *scriptContext, s *ast.CreatePublishedRestServiceStmt) []string {
	var errs []string
	var project map[string]*flowSignature
	for _, r := range s.Resources {
		if r == nil {
			continue
		}
		for _, op := range r.Operations {
			if op == nil {
				continue
			}
			qn := op.Microflow.String()
			key := strings.ToLower(qn)
			sig, ok := (*flowSignature)(nil), false
			if sc != nil {
				sig, ok = sc.flowParams[key]
			}
			if !ok && ctx != nil && ctx.Connected() {
				if project == nil {
					project = buildFlowSignatures(ctx)
				}
				sig, ok = project[key]
			}
			if !ok || sig == nil {
				continue
			}
			inPath := map[string]bool{}
			for _, m := range restPathParam.FindAllString(op.Path, -1) {
				inPath[strings.TrimSuffix(strings.TrimPrefix(m, "{"), "}")] = true
			}
			method := strings.ToUpper(op.HTTPMethod)
			where := fmt.Sprintf("published rest service %s: %s '%s' in resource '%s'", s.Name, method, op.Path, r.Name)
			for _, p := range sig.Params {
				if !p.Object || inPath[p.Name] || p.Entity == "" ||
					strings.EqualFold(p.Entity, "System.HttpRequest") || strings.EqualFold(p.Entity, "System.HttpResponse") {
					continue
				}
				if method == "GET" || method == "HEAD" {
					errs = append(errs, fmt.Sprintf("%s: microflow %s takes $%s (%s), which an operation receives as its body, and a %s "+
						"operation cannot have a body — mxbuild reports CE0351", where, qn, p.Name, restParamWhat(p), method))
					continue
				}
				file, known := isFileDocumentEntity(ctx, sc, p.Entity)
				if p.List || (known && !file) {
					if op.ImportMapping == "" {
						errs = append(errs, fmt.Sprintf("%s: microflow %s takes $%s (%s) as its body, which needs an import mapping — "+
							"mxbuild reports CE6541 (add `import mapping Module.Mapping` to the operation, or take a file document)",
							where, qn, p.Name, restParamWhat(p)))
					}
				}
			}
		}
	}
	return errs
}

func restParamWhat(p flowParam) string {
	if p.List {
		return "a list of " + p.Entity
	}
	return "a " + p.Entity
}

// isFileDocumentEntity reports whether qn is System.FileDocument or derives
// from it; known is false when the inheritance chain leaves what can be read.
func isFileDocumentEntity(ctx *ExecContext, sc *scriptContext, qn string) (yes, known bool) {
	seen := map[string]bool{}
	for cur := qn; cur != ""; {
		if strings.EqualFold(cur, "System.FileDocument") {
			return true, true
		}
		k := strings.ToLower(cur)
		if seen[k] {
			return false, false
		}
		seen[k] = true
		if strings.HasPrefix(strings.ToLower(cur), "system.") {
			// System entities other than FileDocument and its own specializations
			// (System.Image) are not file documents.
			return strings.EqualFold(cur, "System.Image"), true
		}
		if sc != nil {
			if g, ok := sc.entityGeneralizations[k]; ok {
				cur = g
				continue
			}
		}
		if ctx == nil || !ctx.Connected() {
			return false, false
		}
		e, ok := findEntityByQN(ctx.Backend, cur)
		if !ok || e == nil {
			return false, false
		}
		cur = e.GeneralizationRef
	}
	return false, true
}
