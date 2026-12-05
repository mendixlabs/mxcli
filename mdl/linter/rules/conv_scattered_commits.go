// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ScatteredCommitsRule reports an entry point whose call tree commits the
// same entity in more than one microflow (ako/mxcli#2785). Commits spread
// across sub-microflows make it hard to see what a use case stores together,
// and easy to change one part without the other; the commit-scope pattern
// keeps the decision in one process microflow that commits the set once.
//
// An entry point is a microflow a page, a menu or a home page runs (`action`,
// `menu_item`, `home_page` refs), one a published service runs (`publish`),
// one a scheduled event runs (`schedule`), or one whose name starts with ACT_.
//
// Off by default and info: whether a commit belongs in the process microflow
// is a design decision, and logging, staging and bulk paths legitimately
// commit as they go. Enable it in lint-config.yaml, excluding what should
// commit as it goes:
//
//	rules:
//	  CONV025:
//	    options:
//	      exclude_modules: [Logging]
//	      exclude_entities: [Staging.ImportRow]
type ScatteredCommitsRule struct {
	excludeModules  map[string]bool
	excludeEntities map[string]bool
}

func NewScatteredCommitsRule() *ScatteredCommitsRule {
	return &ScatteredCommitsRule{excludeModules: map[string]bool{}, excludeEntities: map[string]bool{}}
}

func (r *ScatteredCommitsRule) ID() string       { return "CONV025" }
func (r *ScatteredCommitsRule) Name() string     { return "ScatteredCommits" }
func (r *ScatteredCommitsRule) Category() string { return "architecture" }
func (r *ScatteredCommitsRule) DefaultSeverity() linter.Severity {
	return linter.SeverityInfo
}
func (r *ScatteredCommitsRule) OffByDefault() bool { return true }

func (r *ScatteredCommitsRule) Description() string {
	return "An entry point whose call tree commits the same entity in several microflows (opt-in)"
}

// RequiredCatalogMode: the rule walks refs, which only a full catalog holds.
func (r *ScatteredCommitsRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogFull
}

// Configure takes exclude_modules and exclude_entities, each a list or a
// comma-separated string. An excluded module's commits and an excluded
// entity are not counted.
func (r *ScatteredCommitsRule) Configure(options map[string]any) {
	for _, m := range optionList(options["exclude_modules"]) {
		r.excludeModules[m] = true
	}
	for _, e := range optionList(options["exclude_entities"]) {
		r.excludeEntities[e] = true
	}
}

func optionList(v any) []string {
	var out []string
	switch v := v.(type) {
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
	return out
}

const scatteredMaxDepth = 10

func (r *ScatteredCommitsRule) Check(ctx *linter.LintContext) []linter.Violation {
	if ctx.CatalogDB() == nil {
		return nil
	}
	calls := map[string][]string{}
	commits := map[string][]string{}
	entry := map[string]string{} // microflow -> why it is an entry point
	rows, err := ctx.Query(`SELECT SourceType, SourceName, TargetType, TargetName, RefKind FROM refs
		WHERE RefKind IN ('call', 'commit', 'action', 'menu_item', 'home_page', 'publish', 'schedule')`)
	if err != nil {
		return nil
	}
	for rows.Next() {
		var stype, source, ttype, target, kind string
		if rows.Scan(&stype, &source, &ttype, &target, &kind) != nil {
			continue
		}
		switch {
		case kind == "call" && stype == "MICROFLOW" && ttype == "MICROFLOW":
			calls[source] = append(calls[source], target)
		case kind == "commit" && stype == "MICROFLOW" && ttype == "ENTITY":
			commits[source] = append(commits[source], target)
		case ttype == "MICROFLOW" && kind != "call" && kind != "commit":
			if _, ok := entry[target]; !ok {
				entry[target] = entryReason(kind)
			}
		}
	}
	rows.Close()

	var violations []linter.Violation
	for mf := range ctx.Microflows() {
		if mf.MicroflowType != "MICROFLOW" || mf.Excluded || ctx.IsExcluded(mf.ModuleName) {
			continue
		}
		why, ok := entry[mf.QualifiedName]
		if !ok && strings.HasPrefix(mf.Name, "ACT_") {
			why, ok = "an ACT_ microflow", true
		}
		if !ok {
			continue
		}
		where := map[string]map[string]bool{} // entity -> microflows committing it
		seen := map[string]bool{}
		frontier := []string{mf.QualifiedName}
		for depth := 0; depth <= scatteredMaxDepth && len(frontier) > 0; depth++ {
			var next []string
			for _, cur := range frontier {
				if seen[cur] {
					continue
				}
				seen[cur] = true
				if !r.excludeModules[moduleOf(cur)] {
					for _, e := range commits[cur] {
						if r.excludeEntities[e] || r.excludeModules[moduleOf(e)] {
							continue
						}
						if where[e] == nil {
							where[e] = map[string]bool{}
						}
						where[e][cur] = true
					}
				}
				next = append(next, calls[cur]...)
			}
			frontier = next
		}
		var entities []string
		for e, mfs := range where {
			if len(mfs) > 1 {
				entities = append(entities, e)
			}
		}
		sort.Strings(entities)
		for _, e := range entities {
			var mfs []string
			for m := range where[e] {
				mfs = append(mfs, m)
			}
			sort.Strings(mfs)
			violations = append(violations, linter.Violation{
				RuleID:   r.ID(),
				Severity: r.DefaultSeverity(),
				Message: fmt.Sprintf("%s '%s' (%s) commits %s in %d microflows of its call tree: %s. "+
					"Spread commits make it hard to see what this use case stores together.",
					mf.DocumentNounTitle(), mf.QualifiedName, why, e, len(mfs), strings.Join(mfs, ", ")),
				Location: linter.Location{
					Module:       mf.ModuleName,
					DocumentType: mf.DocumentNoun(),
					DocumentName: mf.Name,
					DocumentID:   mf.ID,
				},
				Suggestion: "Let the sub-microflows change the objects and return them, and commit the set once in " +
					mf.QualifiedName + ". If this entity is a log or staging record that commits as it goes, exclude it " +
					"with the rule's exclude_entities or exclude_modules option",
			})
		}
	}
	return violations
}

func entryReason(kind string) string {
	switch kind {
	case "action", "menu_item", "home_page":
		return "run from the UI"
	case "publish":
		return "run by a published service"
	case "schedule":
		return "run by a scheduled event"
	}
	return "an entry point"
}

func moduleOf(qn string) string {
	if i := strings.Index(qn, "."); i > 0 {
		return qn[:i]
	}
	return qn
}
