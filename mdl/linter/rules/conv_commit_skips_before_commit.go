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
	var violations []linter.Violation
	for mf := range ctx.Microflows() {
		if mf.MicroflowType != "MICROFLOW" || mf.Excluded || ctx.IsExcluded(mf.ModuleName) {
			continue
		}
		for a := range ctx.ActivitiesIn(mf.QualifiedName, true) {
			how := commitWithoutEvents(a)
			if how == "" || a.EntityRef == "" {
				continue
			}
			mfs := before[a.EntityRef]
			if len(mfs) == 0 || handlers[a.EntityRef][mf.QualifiedName] {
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
					"do what the handler does explicitly before the commit, or document why it is safe to skip",
			})
		}
	}
	return violations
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
