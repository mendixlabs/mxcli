// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// PartialCommitOnErrorRule flags a step that stores data — a commit, a
// create/change with commit, a delete, or a call to a microflow that commits
// — whose error handling keeps what came before (custom without rollback, or
// continue), placed after a commit on the same path.
//
// Measured on Mendix 11.12.6 (ako/mxcli#2781): a microflow commits an object,
// then calls a sub-microflow that commits its own object and throws. With the
// call's error handling "custom without rollback" or "continue", the caller's
// commit stays and the sub-microflow's commit is undone; with rollback, or no
// handler, both are undone. So when the step fails, the objects committed
// before it are stored and the ones it would have stored are not: the set is
// stored partly.
//
// External calls (REST, web service, Java) are not reported: CONV013 asks for
// custom error handling on them, and keeping the earlier commit when an
// outside system fails is usually the point.
type PartialCommitOnErrorRule struct{}

func NewPartialCommitOnErrorRule() *PartialCommitOnErrorRule { return &PartialCommitOnErrorRule{} }

func (r *PartialCommitOnErrorRule) ID() string       { return "CONV023" }
func (r *PartialCommitOnErrorRule) Name() string     { return "PartialCommitOnError" }
func (r *PartialCommitOnErrorRule) Category() string { return "quality" }
func (r *PartialCommitOnErrorRule) DefaultSeverity() linter.Severity {
	return linter.SeverityWarning
}

func (r *PartialCommitOnErrorRule) Description() string {
	return "A step that stores data, with error handling that keeps earlier changes, after a commit on the same path: if it fails, the objects are stored partly"
}

// RequiredCatalogMode: the rule reads activities (a commit's entity) and refs
// (what a called microflow commits), which only a full catalog holds.
func (r *PartialCommitOnErrorRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogFull
}

func (r *PartialCommitOnErrorRule) Check(ctx *linter.LintContext) []linter.Violation {
	if ctx.Reader() == nil || ctx.CatalogDB() == nil {
		return nil
	}
	commits := newCalleeCommits(ctx)
	var violations []linter.Violation
	for mf := range ctx.Microflows() {
		if mf.MicroflowType != "MICROFLOW" || mf.Excluded || ctx.IsExcluded(mf.ModuleName) {
			continue
		}
		full, err := ctx.FullMicroflow(model.ID(mf.ID))
		if err != nil || full == nil || full.ObjectCollection == nil {
			continue
		}
		entities := map[string]string{}
		for a := range ctx.ActivitiesIn(mf.QualifiedName, true) {
			if a.EntityRef != "" {
				entities[a.ID] = a.EntityRef
			}
		}
		s := partialCommitScan{mf: mf, rule: r, entities: entities, calleeCommits: commits.of}
		s.walk(full.ObjectCollection, "")
		violations = append(violations, s.out...)
	}
	return violations
}

// calleeCommits answers, per microflow, the entities it or a microflow it
// calls (to depth 3) commits, from the refs table.
type calleeCommits struct {
	ctx   *linter.LintContext
	cache map[string][]string
}

func newCalleeCommits(ctx *linter.LintContext) *calleeCommits {
	return &calleeCommits{ctx: ctx, cache: map[string][]string{}}
}

func (c *calleeCommits) of(microflow string) []string {
	if got, ok := c.cache[microflow]; ok {
		return got
	}
	found := map[string]bool{}
	seen := map[string]bool{}
	frontier := []string{microflow}
	for depth := 0; depth <= 3 && len(frontier) > 0; depth++ {
		var next []string
		for _, mf := range frontier {
			if seen[mf] {
				continue
			}
			seen[mf] = true
			rows, err := c.ctx.Query(`SELECT RefKind, TargetType, TargetName FROM refs
				WHERE SourceName = ? AND RefKind IN ('commit', 'call')`, mf)
			if err != nil {
				continue
			}
			for rows.Next() {
				var kind, ttype, target string
				if rows.Scan(&kind, &ttype, &target) != nil {
					continue
				}
				switch {
				case kind == "commit" && ttype == "ENTITY":
					found[target] = true
				case kind == "call" && ttype == "MICROFLOW":
					next = append(next, target)
				}
			}
			rows.Close()
		}
		frontier = next
	}
	out := make([]string, 0, len(found))
	for e := range found {
		out = append(out, e)
	}
	sort.Strings(out)
	c.cache[microflow] = out
	return out
}

type partialCommitScan struct {
	mf            linter.Microflow
	rule          *PartialCommitOnErrorRule
	entities      map[string]string               // activity ID -> entity (from the catalog)
	calleeCommits func(microflow string) []string // entities a called microflow commits
	out           []linter.Violation

	// visit, when set, replaces CONV023's check: it is called for every
	// object outside a loop's own node, with a function returning the
	// nearest earlier commit on a path into it ("" for none). CONV024 uses it.
	visit func(obj microflows.MicroflowObject, earlier func() string)
	// commitsOnly leaves deletes out of what counts as an earlier commit.
	commitsOnly bool
}

// stores describes what an activity stores — "commits S.Order", "calls
// S.SUB_Save, which commits S.Line" — or "" when it stores nothing. A delete
// counts too: it removes a stored object.
func (s *partialCommitScan) stores(obj microflows.MicroflowObject) string {
	act, ok := obj.(*microflows.ActionActivity)
	if !ok || act.Action == nil {
		return ""
	}
	entity := s.entities[string(act.ID)]
	name := func(verb string) string {
		if entity == "" {
			return verb + " an object"
		}
		return verb + " " + entity
	}
	committing := func(c microflows.CommitType) bool {
		return c == microflows.CommitTypeYes || c == microflows.CommitTypeYesWithoutEvents
	}
	switch a := act.Action.(type) {
	case *microflows.CommitObjectsAction:
		return name("commits")
	case *microflows.CreateObjectAction:
		if committing(a.Commit) {
			if entity == "" {
				entity = a.EntityQualifiedName
			}
			return name("creates and commits")
		}
	case *microflows.ChangeObjectAction:
		if committing(a.Commit) {
			return name("changes and commits")
		}
	case *microflows.DeleteObjectAction:
		if !s.commitsOnly {
			return name("deletes")
		}
	case *microflows.MicroflowCallAction:
		if a.MicroflowCall == nil || a.MicroflowCall.Microflow == "" || a.MicroflowCall.QueueSettings != nil {
			return ""
		}
		if es := s.calleeCommits(a.MicroflowCall.Microflow); len(es) > 0 {
			return fmt.Sprintf("calls %s, which commits %s,", a.MicroflowCall.Microflow, strings.Join(es, ", "))
		}
	}
	return ""
}

// storesInside reports what a loop's body stores, at any depth.
func (s *partialCommitScan) storesInside(oc *microflows.MicroflowObjectCollection) string {
	if oc == nil {
		return ""
	}
	for _, obj := range oc.Objects {
		if what := s.stores(obj); what != "" {
			return what
		}
		if loop, ok := obj.(*microflows.LoopedActivity); ok {
			if what := s.storesInside(loop.ObjectCollection); what != "" {
				return what
			}
		}
	}
	return ""
}

// keepsEarlier is the error handling that keeps what came before the failing
// step: custom without rollback, or continue.
func keepsEarlier(obj microflows.MicroflowObject) (string, bool) {
	switch microflows.ObjectErrorHandlingType(obj) {
	case microflows.ErrorHandlingTypeCustomWithoutRollback:
		return "custom without rollback", true
	case microflows.ErrorHandlingTypeContinue:
		return "continue", true
	}
	return "", false
}

// walk scans one object collection. before describes a commit that reaches
// the collection from outside (a commit before the loop it is the body of).
func (s *partialCommitScan) walk(oc *microflows.MicroflowObjectCollection, before string) {
	if oc == nil {
		return
	}
	byID := map[model.ID]microflows.MicroflowObject{}
	preds := map[model.ID][]model.ID{}
	for _, obj := range oc.Objects {
		byID[obj.GetID()] = obj
	}
	for _, f := range oc.Flows {
		preds[f.DestinationID] = append(preds[f.DestinationID], f.OriginID)
	}
	committed := func(obj microflows.MicroflowObject) string {
		if what := s.stores(obj); what != "" {
			return what
		}
		if loop, ok := obj.(*microflows.LoopedActivity); ok {
			return s.storesInside(loop.ObjectCollection)
		}
		return ""
	}
	// earlier finds the nearest commit on a path into id (breadth first,
	// against the flows), or the commit reaching the collection from outside.
	earlier := func(id model.ID) string {
		seen := map[model.ID]bool{id: true}
		queue := append([]model.ID(nil), preds[id]...)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if seen[cur] {
				continue
			}
			seen[cur] = true
			if what := committed(byID[cur]); what != "" {
				return what
			}
			queue = append(queue, preds[cur]...)
		}
		return before
	}

	for _, obj := range oc.Objects {
		if loop, ok := obj.(*microflows.LoopedActivity); ok {
			s.walk(loop.ObjectCollection, earlier(loop.GetID()))
			continue
		}
		if s.visit != nil {
			id := obj.GetID()
			s.visit(obj, func() string { return earlier(id) })
			continue
		}
		how, ok := keepsEarlier(obj)
		if !ok {
			continue
		}
		step := s.stores(obj)
		if step == "" {
			continue
		}
		prior := earlier(obj.GetID())
		if prior == "" {
			continue
		}
		s.out = append(s.out, linter.Violation{
			RuleID:   s.rule.ID(),
			Severity: s.rule.DefaultSeverity(),
			Message: fmt.Sprintf("%s '%s' %s, then %s with error handling '%s': if that step fails, "+
				"what was committed before it stays and what the step stores is undone, so the objects are stored partly.",
				s.mf.DocumentNounTitle(), s.mf.QualifiedName, strings.TrimSuffix(prior, ","), step, how),
			Location: linter.Location{
				Module:       s.mf.ModuleName,
				DocumentType: s.mf.DocumentNoun(),
				DocumentName: s.mf.Name,
				DocumentID:   s.mf.ID,
			},
			Suggestion: "If these objects belong together, give the step error handling with rollback, or commit them together " +
				"after the step that can fail. If storing them partly is intended, document it on the activity",
		})
	}
}
