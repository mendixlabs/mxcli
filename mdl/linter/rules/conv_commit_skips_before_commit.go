// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// CommitSkipsBeforeCommitRule flags a commit without events — a Commit object
// activity with "With events" off, or a Create/Change object activity whose
// Commit is "Yes without events" — of an entity that has a before-commit event
// handler, its own or one inherited from a generalization.
//
// Without events the handler does not run: measured on Mendix 11.12.6, a
// before-commit handler that marks its object ran for `commit $X` and did not
// for `commit $X without events` nor for a create with Commit "Yes without
// events" (ako/mxcli#2782). A before-commit handler is where validation and
// derived values often live, so the object is stored without them, and
// nothing at the commit says so.
//
// A flow that calls the handler, or a microflow the handler calls, before the
// commit does what the handler does explicitly, as the suggestion asks, and is
// not reported (ako/mxcli#3117).
//
// A flow that is itself an event handler of the entity is skipped: committing
// its own object without events is how a handler avoids running itself again,
// and the before-commit handler has already run for that commit.
type CommitSkipsBeforeCommitRule struct{}

func NewCommitSkipsBeforeCommitRule() *CommitSkipsBeforeCommitRule {
	return &CommitSkipsBeforeCommitRule{}
}

func (r *CommitSkipsBeforeCommitRule) ID() string       { return "CONV022" }
func (r *CommitSkipsBeforeCommitRule) Name() string     { return "CommitSkipsBeforeCommit" }
func (r *CommitSkipsBeforeCommitRule) Category() string { return "quality" }
func (r *CommitSkipsBeforeCommitRule) DefaultSeverity() linter.Severity {
	return linter.SeverityWarning
}

func (r *CommitSkipsBeforeCommitRule) Description() string {
	return "A commit without events of an entity that has a before-commit event handler, which then does not run"
}

// RequiredCatalogMode: the rule reads activities, which only a full catalog
// holds.
func (r *CommitSkipsBeforeCommitRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogFull
}

func (r *CommitSkipsBeforeCommitRule) Check(ctx *linter.LintContext) []linter.Violation {
	if ctx.CatalogDB() == nil {
		return nil
	}
	before, handlers := beforeCommitHandlers(ctx)
	if len(before) == 0 {
		return nil
	}
	covers := handlerCoverage(ctx, before)
	var violations []linter.Violation
	for mf := range ctx.Microflows() {
		if mf.MicroflowType != "MICROFLOW" || mf.Excluded || ctx.IsExcluded(mf.ModuleName) {
			continue
		}
		var acts []linter.Activity
		for a := range ctx.ActivitiesIn(mf.QualifiedName, true) {
			acts = append(acts, a)
		}
		var reach map[string]map[string]bool
		for _, a := range acts {
			how := commitWithoutEvents(a)
			if how == "" || a.EntityRef == "" {
				continue
			}
			mfs := before[a.EntityRef]
			if len(mfs) == 0 || handlers[a.EntityRef][mf.QualifiedName] {
				continue
			}
			if reach == nil {
				reach = flowReach(ctx, mf.QualifiedName)
			}
			if callsHandlersBefore(a, acts, mfs, covers, reach) {
				continue
			}
			violations = append(violations, linter.Violation{
				RuleID:   r.ID(),
				Severity: r.DefaultSeverity(),
				Message: fmt.Sprintf("%s '%s' %s %s without events, so its before-commit "+
					"event handler %s does not run: the object is stored without what that handler checks or sets.",
					mf.DocumentNounTitle(), mf.QualifiedName, how, a.EntityRef, strings.Join(mfs, ", ")),
				Location: linter.Location{
					Module:       mf.ModuleName,
					DocumentType: mf.DocumentNoun(),
					DocumentName: mf.Name,
					DocumentID:   mf.ID,
				},
				Suggestion: "Commit with events. If skipping the handler is intended (a bulk or migration path), " +
					"do what the handler does explicitly before the commit (calling the handler, or a microflow it calls, " +
					"before the commit clears this), or document why it is safe to skip",
			})
		}
	}
	return violations
}

// handlerCoverage returns, per before-commit handler, the microflows whose call
// counts as doing what it does: the handler itself and each microflow it calls
// directly (ako/mxcli#3117).
func handlerCoverage(ctx *linter.LintContext, before map[string][]string) map[string]map[string]bool {
	covers := map[string]map[string]bool{}
	for _, mfs := range before {
		for _, h := range mfs {
			if covers[h] != nil {
				continue
			}
			covers[h] = map[string]bool{h: true}
			for a := range ctx.ActivitiesIn(h, true) {
				if a.ActionType == "MicroflowCallAction" && a.ActionRef != "" {
					covers[h][a.ActionRef] = true
				}
			}
		}
	}
	return covers
}

// flowReach returns, per object of the flow, the objects reachable from it
// along its sequence flows.
func flowReach(ctx *linter.LintContext, microflow string) map[string]map[string]bool {
	next := map[string][]string{}
	for f := range ctx.FlowsFor(microflow) {
		if f.FlowType == "SequenceFlow" && !f.IsErrorHandler {
			next[f.OriginID] = append(next[f.OriginID], f.DestinationID)
		}
	}
	reach := map[string]map[string]bool{}
	for from := range next {
		seen := map[string]bool{}
		queue := append([]string(nil), next[from]...)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if seen[cur] {
				continue
			}
			seen[cur] = true
			queue = append(queue, next[cur]...)
		}
		reach[from] = seen
	}
	return reach
}

// callsHandlersBefore says whether, for every handler in mfs, the flow calls the
// handler or a microflow it calls at a point from which the commit is reached.
func callsHandlersBefore(commit linter.Activity, acts []linter.Activity, mfs []string,
	covers map[string]map[string]bool, reach map[string]map[string]bool) bool {
	for _, h := range mfs {
		done := false
		for _, c := range acts {
			if c.ActionType == "MicroflowCallAction" && covers[h][c.ActionRef] && reach[c.ID][commit.ID] {
				done = true
				break
			}
		}
		if !done {
			return false
		}
	}
	return true
}

// commitWithoutEvents describes the activity when it commits without events
// ("commits" for a Commit object activity, "creates and commits" / "changes
// and commits" for a create/change with Commit "Yes without events"), and
// returns "" otherwise.
func commitWithoutEvents(a linter.Activity) string {
	switch a.ActionType {
	case "CommitObjectsAction":
		if !a.WithEvents {
			return "commits"
		}
	case "CreateObjectAction":
		if a.CommitType == "YesWithoutEvents" {
			return "creates and commits"
		}
	case "ChangeObjectAction":
		if a.CommitType == "YesWithoutEvents" {
			return "changes and commits"
		}
	}
	return ""
}

// beforeCommitHandlers returns, per entity, the before-commit handler
// microflows that run when it is committed — its own and its
// generalizations' — and, per entity, every flow that is one of its event
// handlers (any moment, any event), own or inherited.
//
// Handlers are read for every module, Marketplace ones included: a project
// entity can specialise a Marketplace entity and inherit its handler.
func beforeCommitHandlers(ctx *linter.LintContext) (map[string][]string, map[string]map[string]bool) {
	own := map[string][]string{}
	ownAny := map[string][]string{}
	rows, err := ctx.Query(`SELECT EntityQualifiedName, COALESCE(Moment, ''), COALESCE(Event, ''), COALESCE(Microflow, '')
		FROM entity_event_handlers`)
	if err != nil {
		return nil, nil
	}
	for rows.Next() {
		var entity, moment, event, mf string
		if rows.Scan(&entity, &moment, &event, &mf) != nil || mf == "" {
			continue
		}
		ownAny[entity] = append(ownAny[entity], mf)
		if moment == "Before" && event == "Commit" {
			own[entity] = append(own[entity], mf)
		}
	}
	rows.Close()

	parent := map[string]string{}
	if rows, err := ctx.Query(`SELECT QualifiedName, COALESCE(Generalization, '') FROM entities`); err == nil {
		for rows.Next() {
			var qn, gen string
			if rows.Scan(&qn, &gen) == nil && gen != "" {
				parent[qn] = gen
			}
		}
		rows.Close()
	}

	entities := map[string]bool{}
	for e := range own {
		entities[e] = true
	}
	for e := range ownAny {
		entities[e] = true
	}
	for e := range parent {
		entities[e] = true
	}
	before := map[string][]string{}
	handlers := map[string]map[string]bool{}
	for e := range entities {
		seen := map[string]bool{}
		for cur := e; cur != "" && !seen[cur]; cur = parent[cur] {
			seen[cur] = true
			before[e] = append(before[e], own[cur]...)
			for _, mf := range ownAny[cur] {
				if handlers[e] == nil {
					handlers[e] = map[string]bool{}
				}
				handlers[e][mf] = true
			}
		}
		if len(before[e]) == 0 {
			delete(before, e)
		} else {
			sort.Strings(before[e])
		}
	}
	return before, handlers
}
