// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/modulecontext"
)

// MultiContextModuleRule reports a module whose documents fall into more than
// one cluster of the reference graph, each holding at least a fifth of them:
// the module may hold more than one bounded context (ako/mxcli#2953).
//
// It is the architecture report's "Modules that may hold more than one
// context", brought to the lint gate an agent runs on every change; both read
// the decision from mdl/modulecontext, so they agree. There is no size or
// document-count threshold: one module is right for an app that is one
// context.
//
// A check that cannot run says so rather than passing: with no cluster data,
// or with every cluster under three documents (a small or early app), the rule
// reports that the check did not run.
type MultiContextModuleRule struct{}

// NewMultiContextModuleRule creates the rule.
func NewMultiContextModuleRule() *MultiContextModuleRule { return &MultiContextModuleRule{} }

func (r *MultiContextModuleRule) ID() string                       { return "ARCH004" }
func (r *MultiContextModuleRule) Name() string                     { return "MultiContextModule" }
func (r *MultiContextModuleRule) Category() string                 { return "architecture" }
func (r *MultiContextModuleRule) DefaultSeverity() linter.Severity { return linter.SeverityInfo }
func (r *MultiContextModuleRule) Description() string {
	return "A module whose documents fall into several clusters of the reference graph, each with at least a fifth of them, so it may hold more than one bounded context"
}

// RequiredCatalogMode asks for the communities pass, which clusters the graph.
func (r *MultiContextModuleRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogCommunities
}

func (r *MultiContextModuleRule) Check(ctx *linter.LintContext) []linter.Violation {
	app, err := r.appModules(ctx)
	if err != nil {
		return []linter.Violation{r.notChecked("the module list could not be read: " + err.Error())}
	}
	members, err := r.members(ctx)
	if err != nil || len(members) == 0 {
		return []linter.Violation{r.notChecked("no cluster data in the catalog; run `refresh catalog communities`")}
	}
	clusters, small := modulecontext.Build(members, func(m modulecontext.Member) bool { return app[m.Module] })
	if len(clusters) == 0 {
		return []linter.Violation{r.notChecked(fmt.Sprintf(
			"the app's documents form %d cluster(s), all under %d documents, which is too few to tell contexts apart; split modules by business area while planning instead",
			small, modulecontext.MinClusterSize))}
	}
	var out []linter.Violation
	for _, s := range modulecontext.MultiContext(clusters) {
		out = append(out, linter.Violation{
			RuleID:   r.ID(),
			Severity: r.DefaultSeverity(),
			Message: fmt.Sprintf("Module %s may hold more than one context: at least a fifth of its clustered documents fall in each of %d clusters of the reference graph.",
				s.Module, s.Clusters),
			Location: linter.Location{Module: s.Module, DocumentType: "module", DocumentName: s.Module},
			Suggestion: "Read the Bounded contexts section of `mxcli report architecture` to see which documents form each cluster, then move each cluster into a module named for its business area (`move`). " +
				"If it is one context, record that decision: `mxcli brain capture \"<why>\" --accepts \"ARCH004:<reason>\"`.",
		})
	}
	return out
}

func (r *MultiContextModuleRule) notChecked(why string) linter.Violation {
	return linter.Violation{
		RuleID:     r.ID(),
		Severity:   linter.SeverityInfo,
		Message:    "Multi-context module check did not run: " + why + ". This is not a pass.",
		Location:   linter.Location{DocumentType: "project"},
		Suggestion: "Plan one module per business area up front (bootstrap-app); re-run lint once the app has grown.",
	}
}

// appModules is the set the architecture report assesses by default: no
// Marketplace or platform module, and none lint is told to skip.
func (r *MultiContextModuleRule) appModules(ctx *linter.LintContext) (map[string]bool, error) {
	rows, err := ctx.Query(`SELECT Name, COALESCE(Source, '') FROM modules`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	app := map[string]bool{}
	for rows.Next() {
		var name, source string
		if err := rows.Scan(&name, &source); err != nil {
			return nil, err
		}
		if modulecontext.IsAppModule(name, source, false) && !ctx.IsExcluded(name) {
			app[name] = true
		}
	}
	return app, rows.Err()
}

// members reads cluster membership in the order the report reads it, so a
// cluster's key member is the same in both.
func (r *MultiContextModuleRule) members(ctx *linter.LintContext) ([]modulecontext.Member, error) {
	rows, err := ctx.Query(`SELECT c.AssetName, c.ModuleName, CAST(c.CommunityId AS TEXT)
		FROM communities c LEFT JOIN graph_centrality_data gc ON gc.AssetName = c.AssetName
		ORDER BY c.CommunityId, COALESCE(gc.PageRank, 0) DESC, c.AssetName`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []modulecontext.Member
	for rows.Next() {
		var m modulecontext.Member
		if err := rows.Scan(&m.Asset, &m.Module, &m.Community); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
