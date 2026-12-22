// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// CommitWithoutRefreshFromPageRule flags a page whose button (or other client
// action) calls a microflow that commits an object of an entity a database data
// source on that same page shows, without Refresh in client (ako/mxcli#2769,
// upstream mendixlabs/mxcli#2027; proposed before as mendixlabs/mxcli#895).
//
// The list or grid keeps showing the rows it had until the page is reloaded:
// `mxcli check`, `mx check` and the build are all clean, and the defect is only
// visible to someone using the app. Writing `commit … refresh` fixes it.
//
// What counts as such a commit, in the called microflow or any microflow it
// calls (and, for a nanoflow action, any microflow the nanoflow calls):
//   - a Commit activity without Refresh in client;
//   - a Create or Change object activity whose Commit is Yes or Yes without
//     events, without Refresh in client.
//
// The entity is the created entity, or the type of the committed variable when
// the flow states it: a parameter, a created object, a database retrieve or a
// loop over one of those. A variable whose type the flow does not state is not
// guessed at, so the rule stays silent rather than report a wrong entity.
//
// A commit is not reported when the same call tree also commits that entity
// WITH Refresh in client: that one refresh re-retrieves the page's list, which
// is what the author wanted. Database sources in snippets the page places count
// as the page's own. Nanoflow commits are not reported: they run on the client.
type CommitWithoutRefreshFromPageRule struct{}

// NewCommitWithoutRefreshFromPageRule creates the rule.
func NewCommitWithoutRefreshFromPageRule() *CommitWithoutRefreshFromPageRule {
	return &CommitWithoutRefreshFromPageRule{}
}

func (r *CommitWithoutRefreshFromPageRule) ID() string       { return "CONV030" }
func (r *CommitWithoutRefreshFromPageRule) Name() string     { return "CommitWithoutRefreshFromPage" }
func (r *CommitWithoutRefreshFromPageRule) Category() string { return "correctness" }
func (r *CommitWithoutRefreshFromPageRule) DefaultSeverity() linter.Severity {
	return linter.SeverityWarning
}

func (r *CommitWithoutRefreshFromPageRule) Description() string {
	return "A page action calls a microflow that commits an entity a database data source on the same page shows, without Refresh in client, so the list keeps its old rows until the page is reloaded"
}

// Check walks every non-excluded page.
func (r *CommitWithoutRefreshFromPageRule) Check(ctx *linter.LintContext) []linter.Violation {
	reader := ctx.Reader()
	if reader == nil {
		return nil
	}
	type flowRef struct {
		id, kind string
	}
	flows := map[string]flowRef{}
	for mf := range ctx.Microflows() {
		flows[mf.QualifiedName] = flowRef{mf.ID, mf.MicroflowType}
	}
	snippetIDs := map[string]string{}
	for s := range ctx.Snippets() {
		snippetIDs[s.QualifiedName] = s.ID
	}
	snippet := func(qn string) map[string]any {
		id, ok := snippetIDs[qn]
		if !ok {
			return nil
		}
		raw, err := reader.GetRawUnit(model.ID(id))
		if err != nil {
			return nil
		}
		return raw
	}
	summaries := map[string]*commitSummary{}
	summary := func(name string) *commitSummary {
		if s, ok := summaries[name]; ok {
			return s
		}
		var s *commitSummary
		if f, ok := flows[name]; ok {
			switch f.kind {
			case "MICROFLOW":
				if full, err := ctx.FullMicroflow(model.ID(f.id)); err == nil && full != nil {
					s = summarizeMicroflowCommits(name, full)
				}
			case "NANOFLOW":
				if raw, err := reader.GetRawUnit(model.ID(f.id)); err == nil && raw != nil {
					s = &commitSummary{Calls: rawMicroflowCalls(raw)}
				}
			}
		}
		summaries[name] = s
		return s
	}

	var violations []linter.Violation
	for p := range ctx.Pages() {
		if ctx.IsExcluded(p.ModuleName) {
			continue
		}
		raw, err := reader.GetRawUnit(model.ID(p.ID))
		if err != nil || raw == nil {
			continue
		}
		for _, f := range staleCommitsOnPage(raw, snippet, summary) {
			violations = append(violations, linter.Violation{
				RuleID:   r.ID(),
				Severity: r.DefaultSeverity(),
				Message: fmt.Sprintf("Page %s: '%s' calls %s, which commits %s%s without refresh in client. "+
					"The %s on this page that shows %s from the database keeps its old rows until the page is reloaded.",
					p.QualifiedName, f.Widget, f.Action, f.Entity, f.where(), f.SourceWidgetNoun(), f.Entity),
				Location: linter.Location{
					Module:       p.ModuleName,
					DocumentType: "page",
					DocumentName: p.Name,
					DocumentID:   p.ID,
				},
				Suggestion: fmt.Sprintf("Set Refresh in client on that commit of %s: `commit $Obj refresh;`, or `commit refresh` on the create or change.", f.Entity),
			})
		}
	}
	return violations
}

// commitSummary is what one flow does that the rule needs.
type commitSummary struct {
	// Stale is each entity committed without Refresh in client, with the
	// flow that does it, in flow order.
	Stale []staleCommit
	// Refreshed is each entity committed with Refresh in client.
	Refreshed map[string]bool
	// Calls is every microflow the flow calls.
	Calls []string
}

type staleCommit struct {
	Entity string
	Flow   string
}

// pageStaleCommit is one finding: an action on a page, and an entity its call
// tree commits without refresh while the page lists it from the database.
type pageStaleCommit struct {
	Widget string // the widget carrying the action
	Action string // "microflow M.X" or "nanoflow M.Y"
	Entity string
	Flow   string // the flow holding the commit, when it is not the one called
	Source string // the widget listing the entity
}

func (f pageStaleCommit) where() string {
	if f.Flow == "" {
		return ""
	}
	return " (in " + f.Flow + ")"
}

// SourceWidgetNoun names the listing widget for the message.
func (f pageStaleCommit) SourceWidgetNoun() string {
	if f.Source == "" {
		return "list"
	}
	return "list '" + f.Source + "'"
}

// summarizeMicroflowCommits reads the commits and calls of one microflow,
// loop bodies included.
func summarizeMicroflowCommits(name string, mf *microflows.Microflow) *commitSummary {
	s := &commitSummary{Refreshed: map[string]bool{}}
	vars := map[string]string{}
	for _, p := range mf.Parameters {
		if e := dataTypeEntity(p.Type); e != "" {
			vars[p.Name] = e
		}
	}
	if mf.ObjectCollection == nil {
		return s
	}
	collectVariableEntities(mf.ObjectCollection, vars)
	visitCommits(mf.ObjectCollection, func(entity string, refresh bool) {
		if refresh {
			s.Refreshed[entity] = true
		} else {
			s.Stale = append(s.Stale, staleCommit{Entity: entity, Flow: name})
		}
	}, vars, func(call string) { s.Calls = append(s.Calls, call) })
	return s
}

func dataTypeEntity(t microflows.DataType) string {
	switch dt := t.(type) {
	case *microflows.ObjectType:
		return dt.EntityQualifiedName
	case *microflows.ListType:
		return dt.EntityQualifiedName
	case microflows.ObjectType:
		return dt.EntityQualifiedName
	case microflows.ListType:
		return dt.EntityQualifiedName
	}
	return ""
}

// collectVariableEntities records the entity of each variable the flow
// declares with a stated type: a created object, a database retrieve, a loop
// iterator over a typed list. Loops are walked after the flow they sit in, so
// an iterator sees its list's type.
func collectVariableEntities(oc *microflows.MicroflowObjectCollection, vars map[string]string) {
	var loops []*microflows.LoopedActivity
	for _, obj := range oc.Objects {
		switch o := obj.(type) {
		case *microflows.ActionActivity:
			switch a := o.Action.(type) {
			case *microflows.CreateObjectAction:
				if a.OutputVariable != "" && a.EntityQualifiedName != "" {
					vars[a.OutputVariable] = a.EntityQualifiedName
				}
			case *microflows.RetrieveAction:
				if src, ok := a.Source.(*microflows.DatabaseRetrieveSource); ok && a.OutputVariable != "" && src.EntityQualifiedName != "" {
					vars[a.OutputVariable] = src.EntityQualifiedName
				}
			}
		case *microflows.LoopedActivity:
			loops = append(loops, o)
		}
	}
	for _, l := range loops {
		if it, ok := l.LoopSource.(*microflows.IterableList); ok && it.VariableName != "" {
			if e := vars[it.ListVariableName]; e != "" {
				vars[it.VariableName] = e
			}
		}
		if l.ObjectCollection != nil {
			collectVariableEntities(l.ObjectCollection, vars)
		}
	}
}

// visitCommits reports every commit in oc and its loop bodies whose entity is
// known, and every microflow call.
func visitCommits(oc *microflows.MicroflowObjectCollection, commit func(entity string, refresh bool),
	vars map[string]string, call func(string)) {
	for _, obj := range oc.Objects {
		switch o := obj.(type) {
		case *microflows.ActionActivity:
			switch a := o.Action.(type) {
			case *microflows.CreateObjectAction:
				if committing(a.Commit) && a.EntityQualifiedName != "" {
					commit(a.EntityQualifiedName, a.RefreshInClient)
				}
			case *microflows.ChangeObjectAction:
				if e := vars[a.ChangeVariable]; committing(a.Commit) && e != "" {
					commit(e, a.RefreshInClient)
				}
			case *microflows.CommitObjectsAction:
				if e := vars[a.CommitVariable]; e != "" {
					commit(e, a.RefreshInClient)
				}
			case *microflows.MicroflowCallAction:
				if a.MicroflowCall != nil && a.MicroflowCall.Microflow != "" {
					call(a.MicroflowCall.Microflow)
				}
			}
		case *microflows.LoopedActivity:
			if o.ObjectCollection != nil {
				visitCommits(o.ObjectCollection, commit, vars, call)
			}
		}
	}
}

func committing(c microflows.CommitType) bool {
	return c == microflows.CommitTypeYes || c == microflows.CommitTypeYesWithoutEvents
}

// rawMicroflowCalls is every microflow a stored flow calls, read from its raw
// unit (a nanoflow is not in the parsed microflow cache).
func rawMicroflowCalls(raw map[string]any) []string {
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch val := v.(type) {
		case map[string]any:
			if extractStr(val["$Type"]) == "Microflows$MicroflowCallAction" {
				if mc, ok := val["MicroflowCall"].(map[string]any); ok {
					if name := extractStr(mc["Microflow"]); name != "" {
						out = append(out, name)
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
	sort.Strings(out)
	return out
}

// pageAction is a client action that calls a flow.
type pageAction struct {
	Widget string
	Kind   string // "microflow" or "nanoflow"
	Flow   string
}

// pageContents is what a page (with the snippets it places) lists from the
// database, by entity with the first widget doing so, and the flow-calling
// actions on it.
type pageContents struct {
	Listed  map[string]string
	Actions []pageAction
}

func readPageContents(raw map[string]any, snippet func(string) map[string]any) pageContents {
	pc := pageContents{Listed: map[string]string{}}
	open := map[string]bool{}
	var walk func(v any, widget string)
	walk = func(v any, widget string) {
		switch val := v.(type) {
		case map[string]any:
			if isWidgetMap(val) {
				widget = extractStr(val["Name"])
				for _, ds := range ownDataSources(val) {
					if !databaseSourceTypes[extractStr(ds["$Type"])] {
						continue
					}
					ref, _ := ds["EntityRef"].(map[string]any)
					if e := extractStr(ref["Entity"]); e != "" {
						if _, seen := pc.Listed[e]; !seen {
							pc.Listed[e] = widget
						}
					}
				}
				if extractStr(val["$Type"]) == "Forms$SnippetCallWidget" && snippet != nil {
					fc, _ := val["FormCall"].(map[string]any)
					if qn := extractStr(fc["Form"]); qn != "" && !open[qn] {
						if sraw := snippet(qn); sraw != nil {
							open[qn] = true
							walk(sraw["Widgets"], widget)
							delete(open, qn)
						}
					}
					return
				}
			}
			switch extractStr(val["$Type"]) {
			case "Forms$MicroflowAction":
				settings, _ := val["MicroflowSettings"].(map[string]any)
				if name := extractStr(settings["Microflow"]); name != "" {
					pc.Actions = append(pc.Actions, pageAction{Widget: widget, Kind: "microflow", Flow: name})
				}
			case "Forms$CallNanoflowClientAction":
				if name := extractStr(val["Nanoflow"]); name != "" {
					pc.Actions = append(pc.Actions, pageAction{Widget: widget, Kind: "nanoflow", Flow: name})
				}
			}
			keys := make([]string, 0, len(val))
			for k := range val {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				walk(val[k], widget)
			}
		case []any:
			for _, child := range val {
				walk(child, widget)
			}
		case bson.A:
			for _, child := range val {
				walk(child, widget)
			}
		}
	}
	walk(raw, "")
	return pc
}

// staleCommitsOnPage is every (action, entity) pair where the action's call
// tree commits an entity the page lists from the database, without refresh,
// and nothing in that call tree commits it with refresh.
func staleCommitsOnPage(raw map[string]any, snippet func(string) map[string]any,
	summary func(string) *commitSummary) []pageStaleCommit {

	pc := readPageContents(raw, snippet)
	if len(pc.Listed) == 0 {
		return nil
	}
	var out []pageStaleCommit
	reported := map[string]bool{}
	for _, a := range pc.Actions {
		var stale []staleCommit
		refreshed := map[string]bool{}
		seen := map[string]bool{}
		var visit func(name string)
		visit = func(name string) {
			if seen[name] {
				return
			}
			seen[name] = true
			s := summary(name)
			if s == nil {
				return
			}
			stale = append(stale, s.Stale...)
			for e := range s.Refreshed {
				refreshed[e] = true
			}
			for _, c := range s.Calls {
				visit(c)
			}
		}
		visit(a.Flow)
		for _, c := range stale {
			source, listed := pc.Listed[c.Entity]
			if !listed || refreshed[c.Entity] {
				continue
			}
			key := a.Widget + "|" + a.Flow + "|" + c.Entity
			if reported[key] {
				continue
			}
			reported[key] = true
			f := pageStaleCommit{Widget: a.Widget, Action: a.Kind + " " + a.Flow, Entity: c.Entity, Source: source}
			if !strings.EqualFold(c.Flow, a.Flow) {
				f.Flow = c.Flow
			}
			out = append(out, f)
		}
	}
	return out
}
