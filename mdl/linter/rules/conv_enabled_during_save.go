// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"sort"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
)

// EnabledDuringSaveRule flags a button or other client action that calls a
// microflow or nanoflow whose call tree commits or deletes, with "Disabled
// during action" switched off (ako/mxcli#3369, rule 4).
//
// A second click while the first call is still running starts the same call
// again: two orders, two payments, a delete of an object the first call is
// still using. mxcli and Studio Pro both default the setting to on, so the rule
// only finds an action someone deliberately switched off, or one imported that
// way. It is the static half of the double-click check proposed in #3371.
//
// The action's own DisabledDuringExecution is read as stored; a missing key is
// not reported, since that is not "off". Pages and snippets are both walked,
// each for its own widgets, so a button in a snippet is reported once, on the
// snippet.
type EnabledDuringSaveRule struct{}

// NewEnabledDuringSaveRule creates the rule.
func NewEnabledDuringSaveRule() *EnabledDuringSaveRule { return &EnabledDuringSaveRule{} }

func (r *EnabledDuringSaveRule) ID() string       { return "CONV033" }
func (r *EnabledDuringSaveRule) Name() string     { return "EnabledDuringSave" }
func (r *EnabledDuringSaveRule) Category() string { return "correctness" }
func (r *EnabledDuringSaveRule) DefaultSeverity() linter.Severity {
	return linter.SeverityWarning
}

func (r *EnabledDuringSaveRule) Description() string {
	return "A button calls a flow that commits or deletes, with 'Disabled during action' switched off, so a second click runs it again while the first is still busy"
}

// Check walks every non-excluded page and snippet.
func (r *EnabledDuringSaveRule) Check(ctx *linter.LintContext) []linter.Violation {
	reader := ctx.Reader()
	if reader == nil {
		return nil
	}
	ix := newFlowEffectsIndex(ctx)
	type doc struct {
		id, name, qn, module, kind string
	}
	var docs []doc
	for p := range ctx.Pages() {
		docs = append(docs, doc{p.ID, p.Name, p.QualifiedName, p.ModuleName, "page"})
	}
	for s := range ctx.Snippets() {
		docs = append(docs, doc{s.ID, s.Name, s.QualifiedName, s.ModuleName, "snippet"})
	}
	var violations []linter.Violation
	for _, d := range docs {
		if ctx.IsExcluded(d.module) {
			continue
		}
		raw, err := reader.GetRawUnit(model.ID(d.id))
		if err != nil || raw == nil {
			continue
		}
		for _, f := range enabledSavingActions(raw, ix.effects) {
			where := ""
			if f.Writer != f.Flow {
				where = fmt.Sprintf(" (in %s)", f.Writer)
			}
			violations = append(violations, linter.Violation{
				RuleID:   r.ID(),
				Severity: r.DefaultSeverity(),
				Message: fmt.Sprintf("%s %s: '%s' calls %s %s, which commits or deletes%s, and its 'Disabled during action' is off. "+
					"A second click while the first call runs starts it again.",
					capitalize(d.kind), d.qn, f.Widget, f.Kind, f.Flow, where),
				Location: linter.Location{
					Module:       d.module,
					DocumentType: d.kind,
					DocumentName: d.name,
					DocumentID:   d.id,
				},
				Suggestion: "Switch 'Disabled during action' back on for this action (in MDL, drop `DisabledDuringExecution: false` from the action's `with (…)` list).",
			})
		}
	}
	return violations
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}

// enabledSavingAction is one finding: the widget, the flow its action calls,
// and the flow in that call tree that commits or deletes.
type enabledSavingAction struct {
	Widget, Kind, Flow, Writer string
}

// enabledSavingActions is every flow-calling action in raw (not following
// snippet calls) whose DisabledDuringExecution is stored false and whose call
// tree persists something.
func enabledSavingActions(raw map[string]any, effects func(string) *flowEffects) []enabledSavingAction {
	var out []enabledSavingAction
	var walk func(v any, widget string)
	walk = func(v any, widget string) {
		switch val := v.(type) {
		case map[string]any:
			if isWidgetMap(val) {
				widget = extractStr(val["Name"])
			}
			kind, flow := "", ""
			switch extractStr(val["$Type"]) {
			case "Forms$MicroflowAction":
				settings, _ := val["MicroflowSettings"].(map[string]any)
				kind, flow = "microflow", extractStr(settings["Microflow"])
			case "Forms$CallNanoflowClientAction":
				kind, flow = "nanoflow", extractStr(val["Nanoflow"])
			}
			if flow != "" {
				if off, ok := val["DisabledDuringExecution"].(bool); ok && !off {
					if w := callTreeFind(flow, effects, func(e *flowEffects) bool { return e.Persists }); w != "" {
						out = append(out, enabledSavingAction{Widget: widget, Kind: kind, Flow: flow, Writer: w})
					}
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
	return out
}
