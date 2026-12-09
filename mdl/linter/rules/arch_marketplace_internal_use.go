// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// MarketplaceInternalUseRule reports an app document that uses a Marketplace
// module's internals rather than its public API (ako/mxcli#2954, part 3).
//
// What is "internal" has no model-level answer for an ordinary Marketplace
// module. Every document carries an ExportLevel, but in a module shipped as
// source it stays at its default (Hidden) whatever the author intended, and in
// a protected add-on or solution module Studio Pro already refuses a call into
// a Hidden document. What is left is the folder convention module authors
// follow: a public folder (USE_ME, _USE_ME, UseMe, Public, API, Examples) and a
// private one (Private, Internal).
//
// For each reference from outside the Marketplace modules (an app module,
// navigation, project settings) to a document in a Marketplace module:
//   - in a public folder: fine;
//   - in a private folder: reported;
//   - in neither: reported only when the module has a public folder, because
//     its author marked what is public and this is not it.
//
// A module with neither kind of folder has no convention to judge against and
// is never reported. Entities and associations live in the domain model, not
// in a folder, and are not judged; neither are folders named for
// documentation (_Docs).
type MarketplaceInternalUseRule struct{}

// NewMarketplaceInternalUseRule creates the rule.
func NewMarketplaceInternalUseRule() *MarketplaceInternalUseRule {
	return &MarketplaceInternalUseRule{}
}

func (r *MarketplaceInternalUseRule) ID() string                       { return "ARCH005" }
func (r *MarketplaceInternalUseRule) Name() string                     { return "MarketplaceInternalUse" }
func (r *MarketplaceInternalUseRule) Category() string                 { return "architecture" }
func (r *MarketplaceInternalUseRule) DefaultSeverity() linter.Severity { return linter.SeverityInfo }
func (r *MarketplaceInternalUseRule) Description() string {
	return "An app document uses a Marketplace module's internals: a document in its Private or Internal folder, or one outside the public folder (USE_ME, Public, API, Examples) of a module that has one"
}

// RequiredCatalogMode asks for the refs table.
func (r *MarketplaceInternalUseRule) RequiredCatalogMode() linter.CatalogMode {
	return linter.CatalogFull
}

// folderVisibility is what a folder name says about the documents under it.
type folderVisibility int

const (
	folderNeutral folderVisibility = iota
	folderPublic
	folderPrivate
)

// classifyFolderName reads a single folder name. Separators and case are
// ignored, so _USE_ME, USE ME, UseMe and use-me are one convention.
func classifyFolderName(name string) folderVisibility {
	n := strings.Map(func(r rune) rune {
		switch r {
		case '_', ' ', '-', '.':
			return -1
		}
		return r
	}, strings.ToLower(name))
	switch n {
	case "useme", "public", "api", "example", "examples":
		return folderPublic
	case "private", "internal":
		return folderPrivate
	}
	return folderNeutral
}

// classifyFolderPath reads a document's folder path: the outermost folder
// with a convention name decides.
func classifyFolderPath(path string) folderVisibility {
	if path == "" {
		return folderNeutral
	}
	for _, seg := range strings.Split(path, "/") {
		if v := classifyFolderName(seg); v != folderNeutral {
			return v
		}
	}
	return folderNeutral
}

// unjudgedTargetTypes live outside folders (the domain model) or are not
// something an app calls.
var unjudgedTargetTypes = map[string]bool{
	"MODULE": true, "ENTITY": true, "ASSOCIATION": true, "EXTERNAL_ENTITY": true,
	"CONTRACT_ENTITY": true, "CONTRACT_ACTION": true, "CONTRACT_MESSAGE": true,
}

func (r *MarketplaceInternalUseRule) Check(ctx *linter.LintContext) []linter.Violation {
	if !ctx.HasRefsTable() {
		return nil
	}
	market, err := marketplaceModuleDocs(ctx)
	if err != nil || len(market) == 0 {
		return nil
	}
	hasPublic, err := modulesWithPublicFolder(ctx, market)
	if err != nil {
		return nil
	}
	folders, err := marketplaceDocumentFolders(ctx, market)
	if err != nil {
		return nil
	}

	rows, err := ctx.Query(`SELECT SourceType, SourceName, TargetName FROM refs`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	type key struct{ src, tgt string }
	seen := map[key]bool{}
	var out []linter.Violation
	for rows.Next() {
		var srcType, src, tgt string
		if rows.Scan(&srcType, &src, &tgt) != nil {
			continue
		}
		folder, ok := folders[tgt]
		if !ok {
			continue
		}
		tm := moduleOfName(tgt)
		sm := moduleOfName(src)
		if _, srcMarket := market[sm]; srcMarket || sm == "System" || sm == tm {
			continue
		}
		if sm != "" && ctx.IsExcluded(sm) {
			continue
		}
		var why string
		switch classifyFolderPath(folder) {
		case folderPublic:
			continue
		case folderPrivate:
			why = fmt.Sprintf("it is in %s's private folder %q", tm, folder)
		default:
			if !hasPublic[tm] {
				continue
			}
			where := "at the module's top level"
			if folder != "" {
				where = fmt.Sprintf("in folder %q", folder)
			}
			why = fmt.Sprintf("it is %s, outside the public folder %s marks", where, tm)
		}
		k := key{src, tgt}
		if seen[k] {
			continue
		}
		seen[k] = true
		name, label := src, src
		if sm != "" {
			name = strings.TrimPrefix(src, sm+".")
		} else {
			// navigation or project settings: say which
			label = strings.ToLower(strings.ReplaceAll(srcType, "_", " ")) + " " + src
		}
		out = append(out, linter.Violation{
			RuleID:   r.ID(),
			Severity: r.DefaultSeverity(),
			Message: fmt.Sprintf("%s uses %s, which is internal to Marketplace module %s: %s. Internals can change or disappear in any update of the module.",
				label, tgt, tm, why),
			Location: linter.Location{Module: sm, DocumentType: strings.ToLower(srcType), DocumentName: name},
			Suggestion: fmt.Sprintf("Use what %s exposes in its public folder (`show folders in %s`) instead. "+
				"If nothing there does the job, copy the logic into your own module rather than depend on an internal document.", tm, tm),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Location.Module != out[j].Location.Module {
			return out[i].Location.Module < out[j].Location.Module
		}
		return out[i].Message < out[j].Message
	})
	return out
}

// modulesWithPublicFolder is the set of Marketplace modules with a folder
// whose name marks it public, at any depth.
func modulesWithPublicFolder(ctx *linter.LintContext, market map[string]int) (map[string]bool, error) {
	rows, err := ctx.Query(`SELECT COALESCE(ModuleName, ''), COALESCE(Name, '') FROM folders`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var module, name string
		if err := rows.Scan(&module, &name); err != nil {
			return nil, err
		}
		if _, ok := market[module]; ok && classifyFolderName(name) == folderPublic {
			out[module] = true
		}
	}
	return out, rows.Err()
}

// marketplaceDocumentFolders maps each judged document of a Marketplace module
// to its folder path.
func marketplaceDocumentFolders(ctx *linter.LintContext, market map[string]int) (map[string]string, error) {
	rows, err := ctx.Query(`SELECT ObjectType, QualifiedName, COALESCE(ModuleName, ''), COALESCE(Folder, '') FROM objects`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var typ, qn, module, folder string
		if err := rows.Scan(&typ, &qn, &module, &folder); err != nil {
			return nil, err
		}
		if _, ok := market[module]; !ok || unjudgedTargetTypes[typ] {
			continue
		}
		out[qn] = folder
	}
	return out, rows.Err()
}
