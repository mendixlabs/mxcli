// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/model"
)

// alterSnippetCallParams judges the SNIPPETCALLs an INSERT or REPLACE carries
// the way CREATE PAGE's check judges them (checkSnippetCallParams): a
// parameter left out must be supplied by a data context around the call.
//
// ALTER's outer context is not in the statement but in the stored document,
// so it is read with the function exec builds the new widgets against
// (alterEntityContext). Without this, a call that left out a parameter passed
// `check` and exec refused it, rolling back the whole script (ako/mxcli#2880,
// mendixlabs/mxcli#2058).
//
// A context it cannot work out — a data source flow the project lacks — is
// unresolved, and nothing is judged against it: check may be quieter than
// exec, never louder.
func alterSnippetCallParams(ctx *ExecContext, sc *scriptContext, mutator backend.PageMutator, target string, into bool,
	modName string, modID model.ID, widgets []*ast.WidgetV3) []string {
	if !containsSnippetCall(widgets) {
		return nil
	}
	enclosing := dataContext{}
	entity, flow := alterEntityContext(ctx, mutator, target, into, modName, modID)
	if entity == "" && flow != "" && sc != nil {
		// A flow the script creates is not in the project yet; its declared
		// return type is what exec will resolve against.
		if sig, ok := sc.flowParams[strings.ToLower(flow)]; ok && sig.Returns != "" {
			entity = sig.Returns
		}
	}
	switch {
	case entity != "":
		enclosing = enclosing.with(entity)
	case flow != "":
		enclosing = enclosing.withUnresolved()
	}

	sigs := buildFlowSignatures(ctx)
	if sc != nil {
		for name, sig := range sc.flowParams {
			sigs[name] = sig
		}
	}
	pageParams := map[string]string{}
	_, entityNames := mutator.ParamScope()
	for name, qn := range entityNames {
		if qn != "" {
			pageParams[strings.ToLower(strings.TrimPrefix(name, "$"))] = qn
		}
	}
	v := &attributeScopeValidator{
		sigs:       sigs,
		pageParams: pageParams,
		pb:         &pageBuilder{ctx: ctx, backend: ctx.Backend, execCache: ctx.Cache},
	}
	if sc != nil {
		v.generalizations = sc.entityGeneralizations
		v.sc = sc
	}
	for _, w := range widgets {
		v.walkSnippetCalls(w, enclosing)
	}
	return v.errs
}

// walkSnippetCalls is walk restricted to the snippet-call judgement: the data
// context is followed as walk follows it, and nothing else is judged.
func (v *attributeScopeValidator) walkSnippetCalls(w *ast.WidgetV3, enclosing dataContext) {
	if w == nil {
		return
	}
	inner := childContext(enclosing, w.GetDataSource(), v.sigs, v.pageParams)
	if w.Specialization != "" && !enclosing.unresolved {
		inner = inner.with(unquoteQualifiedName(w.Specialization))
	}
	if w.Type == "pluggablewidget" || w.Type == "customwidget" {
		// Slots are not modelled here: judge nothing inside rather than
		// against the wrong context.
		inner = enclosing.withUnresolved()
	}
	v.checkSnippetCallParams(w, enclosing)
	for _, c := range w.Children {
		if isControlBar(c) {
			v.walkSnippetCalls(c, enclosing)
			continue
		}
		v.walkSnippetCalls(c, inner)
	}
}

func containsSnippetCall(widgets []*ast.WidgetV3) bool {
	for _, w := range widgets {
		if w == nil {
			continue
		}
		if strings.EqualFold(w.Type, "snippetcall") || containsSnippetCall(w.Children) {
			return true
		}
	}
	return false
}
