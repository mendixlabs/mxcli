package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

const snippetCycleRule = "MDL133"

// ValidateSnippetCycles reports a snippet that reaches itself through snippet
// calls — directly, or through other snippets (check-gap f158). Measured on
// MxBuild 11.16.1: a self-call is CE0534, and an indirect cycle A→B→A is
// CE0534 on every snippet on it; a chain without a cycle builds. The graph is
// the script's: its created snippets and the calls `alter snippet` inserts.
func ValidateSnippetCycles(prog *ast.Program) []linter.Violation {
	calls := map[string]map[string]bool{}
	names := map[string]string{} // lower -> as written
	add := func(from, to string) {
		f, t := strings.ToLower(from), strings.ToLower(to)
		if names[f] == "" {
			names[f] = from
		}
		if names[t] == "" {
			names[t] = to
		}
		if calls[f] == nil {
			calls[f] = map[string]bool{}
		}
		calls[f][t] = true
	}
	for _, stmt := range prog.Statements {
		var owner string
		switch s := stmt.(type) {
		case *ast.CreateSnippetStmtV3:
			owner = s.Name.String()
		case *ast.AlterPageStmt:
			if !strings.EqualFold(s.ContainerType, "snippet") {
				continue
			}
			owner = s.PageName.String()
		default:
			continue
		}
		forEachWidget(stmt, func(w *ast.WidgetV3, _ string) {
			if !strings.EqualFold(w.Type, "snippetcall") {
				return
			}
			if target, ok := w.Properties["Snippet"].(string); ok && target != "" {
				add(owner, target)
			}
		})
	}
	// A snippet is on a cycle when it can reach itself.
	reaches := func(start string) bool {
		seen := map[string]bool{}
		stack := []string{}
		for t := range calls[start] {
			stack = append(stack, t)
		}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if n == start {
				return true
			}
			if seen[n] {
				continue
			}
			seen[n] = true
			for t := range calls[n] {
				stack = append(stack, t)
			}
		}
		return false
	}
	var keys []string
	for k := range calls {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []linter.Violation
	for _, k := range keys {
		if !reaches(k) {
			continue
		}
		how := "calls itself through other snippets"
		if calls[k][k] {
			how = "calls itself"
		}
		out = append(out, linter.Violation{
			RuleID:   snippetCycleRule,
			Severity: linter.SeverityError,
			Message: fmt.Sprintf("snippet %s %s — a snippet cannot contain itself; mxbuild reports CE0534",
				names[k], how),
			Location:   linter.Location{DocumentType: "snippet", DocumentName: names[k]},
			Suggestion: "Remove the snippet call that closes the loop.",
		})
	}
	return out
}
