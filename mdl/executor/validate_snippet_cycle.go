package executor

import (
	"fmt"
	"sort"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

const snippetCycleRule = "MDL133"

// ValidateSnippetCycles reports a snippet that reaches itself through snippet
// calls — directly, or through other snippets (check-gap f158). Measured on
// MxBuild 11.16.1: a self-call is CE0534, and an indirect cycle A→B→A is
// CE0534 on every snippet on it; a chain without a cycle builds.
//
// The graph is the script's — its created snippets and the calls `alter
// snippet` inserts — plus, when project is given, the calls the project's
// stored snippets already make. Without the stored half the usual way to make
// the loop, adding one call to a snippet that already exists, passed check and
// exec and failed mx check (ako/mxcli#3242). A loop the project already had is
// not reported: it is not the script's doing, and mx check already fails on it.
func ValidateSnippetCycles(prog *ast.Program, project func() backend.FullBackend) []linter.Violation {
	calls := map[string]map[string]bool{}
	names := map[string]string{} // lower -> as written
	note := func(n string) string {
		k := strings.ToLower(n)
		if names[k] == "" {
			names[k] = n
		}
		return k
	}
	add := func(graph map[string]map[string]bool, from, to string) {
		f, t := note(from), note(to)
		if graph[f] == nil {
			graph[f] = map[string]bool{}
		}
		graph[f][t] = true
	}
	// What the script does to a stored snippet's own calls: a created snippet
	// replaces them all; an altered one keeps those whose widget (or an
	// ancestor of it) the alter does not drop, replace or re-point.
	created := map[string]bool{}
	removed := map[string]map[string]bool{}
	for _, stmt := range prog.Statements {
		var owner string
		switch s := stmt.(type) {
		case *ast.CreateSnippetStmtV3:
			owner = s.Name.String()
			created[note(owner)] = true
		case *ast.AlterPageStmt:
			if !strings.EqualFold(s.ContainerType, "snippet") {
				continue
			}
			owner = s.PageName.String()
			k := note(owner)
			if removed[k] == nil {
				removed[k] = map[string]bool{}
			}
			for _, op := range s.Operations {
				switch o := op.(type) {
				case *ast.DropWidgetOp:
					for _, r := range o.Targets {
						removed[k][strings.ToLower(r.Widget)] = true
					}
				case *ast.ReplaceWidgetOp:
					removed[k][strings.ToLower(o.Target.Widget)] = true
				case *ast.SetPropertyOp:
					if target, ok := o.Properties["Snippet"].(string); ok && o.Target.Widget != "" {
						removed[k][strings.ToLower(o.Target.Widget)] = true
						if target != "" {
							add(calls, owner, target)
						}
					}
				}
			}
		default:
			continue
		}
		forEachWidget(stmt, func(w *ast.WidgetV3, _ string) {
			if !strings.EqualFold(w.Type, "snippetcall") {
				return
			}
			if target, ok := w.Properties["Snippet"].(string); ok && target != "" {
				add(calls, owner, target)
			}
		})
	}
	// A script that makes no snippet call cannot close a loop: it never opens
	// the project (ako/mxcli#2984).
	var stored map[string]map[string]bool
	if len(calls) > 0 && project != nil {
		if b := project(); b != nil {
			stored = addStoredSnippetCalls(b, calls, created, removed, names, note)
		}
	}
	// A snippet is on a cycle when it can reach itself.
	reachesIn := func(calls map[string]map[string]bool, start string) bool {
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
		if !reachesIn(calls, k) || reachesIn(stored, k) {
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

// addStoredSnippetCalls adds to calls what the project's stored snippets call,
// for every snippet the graph reaches that the script does not create, and
// returns the stored calls alone (before the script's removals) so a loop the
// project already had can be told apart from one the script closes.
func addStoredSnippetCalls(b backend.FullBackend, calls map[string]map[string]bool,
	created map[string]bool, removed map[string]map[string]bool,
	names map[string]string, note func(string) string,
) map[string]map[string]bool {
	stored := map[string]map[string]bool{}
	read := map[string]bool{}
	var queue []string
	for f, ts := range calls {
		queue = append(queue, f)
		for t := range ts {
			queue = append(queue, t)
		}
	}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		if read[k] {
			continue
		}
		read[k] = true
		if created[k] {
			continue
		}
		info, err := b.GetRawUnitByName("snippet", names[k])
		if err != nil || info == nil || len(info.Contents) == 0 {
			continue
		}
		var doc bson.D
		if bson.Unmarshal(info.Contents, &doc) != nil {
			continue
		}
		storedSnippetCalls(doc, nil, func(target string, path []string) {
			t := note(target)
			if stored[k] == nil {
				stored[k] = map[string]bool{}
			}
			stored[k][t] = true
			for _, n := range path {
				if removed[k][strings.ToLower(n)] {
					return
				}
			}
			if calls[k] == nil {
				calls[k] = map[string]bool{}
			}
			calls[k][t] = true
			queue = append(queue, t)
		})
	}
	return stored
}

// storedSnippetCalls calls fn for every Forms$SnippetCallWidget in a stored
// document with its target (FormCall.Form) and the widget names from the
// root down to and including the call.
func storedSnippetCalls(node any, path []string, fn func(target string, path []string)) {
	switch v := node.(type) {
	case bson.D:
		if name := bsonString(v, "Name"); name != "" {
			path = append(path[:len(path):len(path)], name)
		}
		if bsonString(v, "$Type") == "Forms$SnippetCallWidget" {
			for _, e := range v {
				if call, ok := e.Value.(bson.D); ok && e.Key == "FormCall" {
					if target := bsonString(call, "Form"); target != "" {
						fn(target, path)
					}
				}
			}
		}
		for _, e := range v {
			storedSnippetCalls(e.Value, path, fn)
		}
	case bson.A:
		for _, item := range v {
			storedSnippetCalls(item, path, fn)
		}
	}
}
