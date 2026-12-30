// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"sort"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// flowEffects is what one flow does to the database, without the flows it
// calls: CONV032 and CONV033 follow Calls themselves.
type flowEffects struct {
	// Persists: a Commit or Delete activity, or a Create or Change object
	// activity whose Commit is Yes or Yes without events.
	Persists bool
	// Changes: Persists, or any Create or Change object activity.
	Changes bool
	// HandlesErrors: some activity has custom error handling, with or without
	// rollback, or Continue.
	HandlesErrors bool
	// Calls is every microflow the flow calls, including one passed to a Java
	// action as a microflow-typed parameter. Calls that run in a task queue
	// are left out: they run in their own transaction, later.
	Calls []string
}

// microflowEffects reads the effects of a parsed microflow, loop bodies
// included.
func microflowEffects(mf *microflows.Microflow) *flowEffects {
	e := &flowEffects{}
	if mf == nil || mf.ObjectCollection == nil {
		return e
	}
	collectionEffects(mf.ObjectCollection, e)
	return e
}

func collectionEffects(oc *microflows.MicroflowObjectCollection, e *flowEffects) {
	for _, obj := range oc.Objects {
		if handlesErrors(obj) {
			e.HandlesErrors = true
		}
		switch o := obj.(type) {
		case *microflows.ActionActivity:
			actionEffects(o.Action, e)
		case *microflows.LoopedActivity:
			if o.ObjectCollection != nil {
				collectionEffects(o.ObjectCollection, e)
			}
		}
	}
}

// handlesErrors: obj's error handling is custom, with or without rollback,
// or Continue.
func handlesErrors(obj microflows.MicroflowObject) bool {
	switch microflows.ObjectErrorHandlingType(obj) {
	case microflows.ErrorHandlingTypeCustom, microflows.ErrorHandlingTypeCustomWithoutRollback,
		microflows.ErrorHandlingTypeContinue:
		return true
	}
	return false
}

func actionEffects(action microflows.MicroflowAction, e *flowEffects) {
	switch a := action.(type) {
	case *microflows.CreateObjectAction:
		e.Changes = true
		if committing(a.Commit) {
			e.Persists = true
		}
	case *microflows.ChangeObjectAction:
		e.Changes = true
		if committing(a.Commit) {
			e.Persists = true
		}
	case *microflows.CommitObjectsAction, *microflows.DeleteObjectAction:
		e.Changes, e.Persists = true, true
	case *microflows.MicroflowCallAction:
		if a.MicroflowCall != nil && a.MicroflowCall.Microflow != "" && a.MicroflowCall.QueueSettings == nil {
			e.Calls = append(e.Calls, a.MicroflowCall.Microflow)
		}
	case *microflows.JavaActionCallAction:
		if a.QueueSettings != nil {
			return
		}
		for _, pm := range a.ParameterMappings {
			if pm == nil {
				continue
			}
			switch v := pm.Value.(type) {
			case *microflows.MicroflowParameterValue:
				if v.Microflow != "" {
					e.Calls = append(e.Calls, v.Microflow)
				}
			case microflows.MicroflowParameterValue:
				if v.Microflow != "" {
					e.Calls = append(e.Calls, v.Microflow)
				}
			}
		}
	}
}

// rawFlowEffects reads the effects of a stored flow from its raw unit. A
// nanoflow is not in the parsed microflow cache, and a nanoflow's Commit and
// Delete activities reach the server just like a microflow's.
func rawFlowEffects(raw map[string]any) *flowEffects {
	e := &flowEffects{}
	var walk func(v any)
	walk = func(v any) {
		switch val := v.(type) {
		case map[string]any:
			switch extractStr(val["$Type"]) {
			case "Microflows$CommitAction", "Microflows$DeleteAction":
				e.Changes, e.Persists = true, true
			case "Microflows$CreateChangeAction", "Microflows$ChangeAction":
				e.Changes = true
				if c := extractStr(val["Commit"]); c == string(microflows.CommitTypeYes) || c == string(microflows.CommitTypeYesWithoutEvents) {
					e.Persists = true
				}
			case "Microflows$MicroflowCallAction":
				if mc, ok := val["MicroflowCall"].(map[string]any); ok {
					if name := extractStr(mc["Microflow"]); name != "" && mc["QueueSettings"] == nil {
						e.Calls = append(e.Calls, name)
					}
				}
			}
			for _, child := range val {
				walk(child)
			}
		case []any:
			for _, child := range val {
				walk(child)
			}
		case bson.A:
			for _, child := range val {
				walk(child)
			}
		}
	}
	walk(raw)
	sort.Strings(e.Calls)
	return e
}

// flowEffectsIndex serves the effects of every microflow and nanoflow of the
// project by qualified name, read once.
type flowEffectsIndex struct {
	ctx   *linter.LintContext
	flows map[string]linter.Microflow
	memo  map[string]*flowEffects
}

func newFlowEffectsIndex(ctx *linter.LintContext) *flowEffectsIndex {
	ix := &flowEffectsIndex{ctx: ctx, flows: map[string]linter.Microflow{}, memo: map[string]*flowEffects{}}
	for qn, d := range catalogDocuments(ctx, "microflows") {
		ix.flows[qn] = linter.Microflow{ID: d.ID, Name: d.Name, QualifiedName: qn, ModuleName: d.Module, MicroflowType: d.Kind}
	}
	return ix
}

// catalogDoc is one document row of a catalog table.
type catalogDoc struct {
	ID, Name, Module string
	Kind             string // microflows only: MICROFLOW, NANOFLOW, …
}

// catalogDocuments is every document of a catalog table (pages, snippets,
// microflows) by qualified name, Marketplace modules and --document filters
// included. ctx.Pages() and ctx.Microflows() leave those out, which is right
// for choosing what to report and wrong for following a call or finding the
// page a role edits on: a Marketplace page is still a page the role opens.
func catalogDocuments(ctx *linter.LintContext, table string) map[string]catalogDoc {
	out := map[string]catalogDoc{}
	if ctx == nil || ctx.CatalogDB() == nil {
		return out
	}
	kind := "''"
	if table == "microflows" {
		kind = "COALESCE(MicroflowType, '')"
	}
	rows, err := ctx.Query(`SELECT Id, Name, QualifiedName, ModuleName, ` + kind + ` FROM ` + table)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var d catalogDoc
		var qn string
		if rows.Scan(&d.ID, &d.Name, &qn, &d.Module, &d.Kind) == nil {
			out[qn] = d
		}
	}
	return out
}

// effects is nil for a flow the project does not hold (a Marketplace module
// excluded from the catalog, or a dangling call).
func (ix *flowEffectsIndex) effects(name string) *flowEffects {
	if e, ok := ix.memo[name]; ok {
		return e
	}
	var e *flowEffects
	if f, ok := ix.flows[name]; ok {
		switch f.MicroflowType {
		case "MICROFLOW":
			if full, err := ix.ctx.FullMicroflow(model.ID(f.ID)); err == nil && full != nil {
				e = microflowEffects(full)
			}
		case "NANOFLOW":
			if r := ix.ctx.Reader(); r != nil {
				if raw, err := r.GetRawUnit(model.ID(f.ID)); err == nil && raw != nil {
					e = rawFlowEffects(raw)
				}
			}
		}
	}
	ix.memo[name] = e
	return e
}

// callTreeFind returns the first flow in the call tree of root (root itself
// included, depth first) for which has is true, or "".
func callTreeFind(root string, effects func(string) *flowEffects, has func(*flowEffects) bool) string {
	seen := map[string]bool{}
	var visit func(name string) string
	visit = func(name string) string {
		if seen[name] {
			return ""
		}
		seen[name] = true
		e := effects(name)
		if e == nil {
			return ""
		}
		if has(e) {
			return name
		}
		for _, c := range e.Calls {
			if found := visit(c); found != "" {
				return found
			}
		}
		return ""
	}
	return visit(root)
}
