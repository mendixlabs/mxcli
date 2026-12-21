// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// The EXPORT LEVEL clause on an entity, attribute, association and enumeration
// (mendixlabs/mxcli#1498). It is the microflow clause and means what it means
// there: whether the element is usable outside a Protected (add-on) module. In an
// ordinary module mxbuild ignores it, as it does a microflow's.

// authoredExportLevel is the level a clause stated, or "" when the statement had
// none — which every writer reads as "keep what is stored" (Hidden on a new
// element).
func authoredExportLevel(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// exportLevelKeyword is the MDL spelling of a stored level: `api` or `hidden`.
func exportLevelKeyword(level string) string {
	return strings.ToLower(level)
}

// exportLevelClause is what describe prints after a domain-model element: the
// clause for a Usable one, nothing for Hidden — the default an absent clause
// writes on create, the way describe treats a microflow's level.
func exportLevelClause(level string) string {
	if level == types.ExportLevelAPI {
		return "export level api"
	}
	return ""
}

// exportLevelClauseIn is exportLevelClause for an element held by container
// (a module, folder or document's container): nothing in a module that stores
// only API (moduleStoresOnlyAPI), where the clause would say nothing.
func exportLevelClauseIn(ctx *ExecContext, container model.ID, level string) string {
	if moduleStoresOnlyAPI(ctx, container) {
		return ""
	}
	return exportLevelClause(level)
}

// moduleStoresOnlyAPI reports whether the module holding container stores
// every element API: an app module on Mendix 11.18+ (ako/mxcli#3222). There
// the writer stores API whatever a statement says (modelsdk/mpr
// writer_app_module_export_level.go), so describe leaves the clause out and
// re-executing the output elsewhere writes that project's own default: API in
// an 11.18 app module, Hidden in an add-on or before 11.18. Measured with
// mx convert 11.18.0: an app module's Hidden elements became API, an add-on
// kept them. The answer is cached per module for the context's lifetime.
func moduleStoresOnlyAPI(ctx *ExecContext, container model.ID) bool {
	if ctx == nil || ctx.Backend == nil || container == "" {
		return false
	}
	pv := ctx.Backend.ProjectVersion()
	if pv == nil || !pv.IsAtLeast(11, 18) {
		return false
	}
	moduleID := container
	if h, err := getHierarchy(ctx); err == nil && h != nil {
		if m := h.FindModuleID(container); m != "" {
			moduleID = m
		}
	}
	if v, ok := ctx.apiOnlyModules[moduleID]; ok {
		return v
	}
	ms, err := ctx.Backend.GetModuleSettings(moduleID)
	apiOnly := err == nil && ms != nil && moduleTypeOf(ms) == moduleTypeApp
	if ctx.apiOnlyModules == nil {
		ctx.apiOnlyModules = map[model.ID]bool{}
	}
	ctx.apiOnlyModules[moduleID] = apiOnly
	return apiOnly
}
