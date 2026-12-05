// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// CommitBeforeValidationRule flags a microflow that validates only after it
// has committed, on the same path: a call to a validation microflow (name
// prefix VAL_, configurable) or a Validation feedback activity reached from a
// commit — a Commit activity, a create/change with commit, a loop that
// commits, or a call to a microflow that commits.
//
// "Validate before you commit" (ako/mxcli#2783): the commit has already
// stored the object when the validation runs, so it cannot keep an invalid
// object out of the database — at best a later rollback undoes it, which
// depends on how the flow ends. Info, not warning: re-checking after a
// commit is sometimes deliberate, and the rule cannot tell the validation
// is about the object committed.
type CommitBeforeValidationRule struct {
	prefixes []string
}

func NewCommitBeforeValidationRule() *CommitBeforeValidationRule {
	return &CommitBeforeValidationRule{prefixes: []string{"VAL_"}}
}

func (r *CommitBeforeValidationRule) ID() string       { return "CONV024" }
func (r *CommitBeforeValidationRule) Name() string     { return "CommitBeforeValidation" }
func (r *CommitBeforeValidationRule) Category() string { return "quality" }
func (r *CommitBeforeValidationRule) DefaultSeverity() linter.Severity {
	return linter.SeverityInfo
}

func (r *CommitBeforeValidationRule) Description() string {
	return "A validation microflow call or validation feedback after a commit on the same path: validate before committing"
}

// RequiredCatalogMode: the rule reads activities and refs (full catalog).
func (r *CommitBeforeValidationRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogFull
}

// Configure takes validation_prefixes: the name prefixes of validation
// microflows, a list or a comma-separated string. Default VAL_.
func (r *CommitBeforeValidationRule) Configure(options map[string]any) {
	var out []string
	switch v := options["validation_prefixes"].(type) {
	case string:
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	case []any:
		for _, p := range v {
			if s, ok := p.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []string:
		out = v
	}
	if len(out) > 0 {
		r.prefixes = out
	}
}

func (r *CommitBeforeValidationRule) Check(ctx *linter.LintContext) []linter.Violation {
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
		violations = append(violations, r.scan(mf, full.ObjectCollection, entities, commits.of)...)
	}
	return violations
}

// validation describes obj when it validates — "calls S.VAL_Order",
// "shows validation feedback on S.Order.Name" — and "" otherwise.
func (r *CommitBeforeValidationRule) validation(obj microflows.MicroflowObject) string {
	act, ok := obj.(*microflows.ActionActivity)
	if !ok || act.Action == nil {
		return ""
	}
	switch a := act.Action.(type) {
	case *microflows.MicroflowCallAction:
		if a.MicroflowCall == nil {
			return ""
		}
		qn := a.MicroflowCall.Microflow
		name := qn[strings.LastIndex(qn, ".")+1:]
		for _, p := range r.prefixes {
			if strings.HasPrefix(name, p) {
				return "calls " + qn
			}
		}
	case *microflows.ValidationFeedbackAction:
		switch {
		case a.AttributeName != "":
			return "shows validation feedback on " + a.AttributeName
		case a.AssociationName != "":
			return "shows validation feedback on " + a.AssociationName
		}
		return "shows validation feedback"
	}
	return ""
}

func (r *CommitBeforeValidationRule) scan(mf linter.Microflow, oc *microflows.MicroflowObjectCollection,
	entities map[string]string, calleeCommits func(string) []string) []linter.Violation {

	s := partialCommitScan{mf: mf, entities: entities, calleeCommits: calleeCommits, commitsOnly: true}
	s.visit = func(obj microflows.MicroflowObject, earlier func() string) {
		check := r.validation(obj)
		if check == "" {
			return
		}
		prior := strings.TrimSuffix(earlier(), ",")
		if prior == "" {
			return
		}
		s.out = append(s.out, linter.Violation{
			RuleID:   r.ID(),
			Severity: r.DefaultSeverity(),
			Message: fmt.Sprintf("%s '%s' %s and only then %s: the commit has already stored the object "+
				"when the validation runs, so it cannot keep an invalid object out of the database.",
				mf.DocumentNounTitle(), mf.QualifiedName, prior, check),
			Location: linter.Location{
				Module:       mf.ModuleName,
				DocumentType: mf.DocumentNoun(),
				DocumentName: mf.Name,
				DocumentID:   mf.ID,
			},
			Suggestion: "Validate first and commit only when the whole set is valid",
		})
	}
	s.walk(oc, "")
	return s.out
}
