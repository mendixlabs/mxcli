// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// A tab container's behaviour.
//
// Forms$TabControl stores three settings that describe never printed and the
// builder never read: DefaultPagePointer (the tab shown first), an
// ActivePageAttributeRef (the attribute that holds the active tab) and an
// ActivePageOnChangeAction (the action run when the active tab changes). So a
// describe → exec rewrite of a Studio Pro page reset all three, mx check
// clean. The MDL spelling, on the tabcontainer header and only when set:
//
//	tabcontainer tc (DefaultTab: tpTwo, ActiveTabAttribute: ActiveTab, OnActiveTabChange: close page) { … }
//
// DefaultTab names a tab page of this container; the writer resolves it to
// that tab page's id, which the builder already holds (the tab pages are built
// before the container returns). It is printed only when it is not the first
// tab page, which is what the writer stores when none is given. The
// ActiveTabAttribute is an attribute of the enclosing data context's entity,
// spelled like a text box's Attribute; OnActiveTabChange is any client action,
// spelled like OnChange, and omitted when it is the empty NoAction.
//
// The keys are a tab container's only. They are kept out of
// staticWidgetKnownProps (the union every widget type shares) so on any other
// widget they still draw MDL-WIDGET07; the per-type exemption is
// isTabContainerBehaviorProp, the same arrangement as tabpage_badge.go and
// input_submit_width.go, and this file holds the reads, the emits and the
// refusals.

// tabContainerBehaviorProps are the behaviour keys, in canonical spelling and
// describe order.
var tabContainerBehaviorProps = []string{"DefaultTab", "ActiveTabAttribute", "OnActiveTabChange"}

// tabContainerBehaviorRule refuses a behaviour key written in a shape, or
// naming a tab page, the tab container cannot store.
const tabContainerBehaviorRule = "MDL-WIDGET59"

const tabContainerBehaviorExample = "DefaultTab: tpTwo, ActiveTabAttribute: ActiveTab, OnActiveTabChange: close page"

// isTabContainerBehaviorProp reports whether key is a behaviour property of
// the MDL widget type widgetType.
func isTabContainerBehaviorProp(widgetType, key string) bool {
	if !strings.EqualFold(widgetType, "tabcontainer") {
		return false
	}
	for _, p := range tabContainerBehaviorProps {
		if strings.EqualFold(p, key) {
			return true
		}
	}
	return false
}

// tabContainerDefaultTab reads a tab container's DefaultTab and finds the tab
// page it names among the container's own children. set is false when the
// statement gives none; a value that is not a name, or names no tab page of
// this container, is an error, the same one check reports.
func tabContainerDefaultTab(w *ast.WidgetV3) (tab *ast.WidgetV3, set bool, err error) {
	raw, ok := lookupPropCI(w, "DefaultTab")
	if !ok {
		return nil, false, nil
	}
	name, isText := raw.(string)
	if !isText || name == "" {
		return nil, false, fmt.Errorf("tabcontainer %s: DefaultTab is the name of one of its tab pages (%s)",
			w.Name, tabContainerBehaviorExample)
	}
	var names []string
	for _, child := range w.Children {
		if child == nil || !strings.EqualFold(child.Type, "tabpage") {
			continue
		}
		if strings.EqualFold(child.Name, name) {
			return child, true, nil
		}
		names = append(names, child.Name)
	}
	return nil, false, fmt.Errorf("tabcontainer %s: DefaultTab `%s` names no tab page of this container (its tab pages: %s)",
		w.Name, name, listOrNone(names))
}

func listOrNone(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// tabContainerActiveAttributeText reads ActiveTabAttribute as the text the
// input builders resolve: the attribute as written, or `$Root/Assoc/Attr` for a
// path read from a named object. set is false when none is given.
func tabContainerActiveAttributeText(w *ast.WidgetV3) (text string, set bool, err error) {
	raw, ok := lookupPropCI(w, "ActiveTabAttribute")
	if !ok {
		return "", false, nil
	}
	if s, isText := raw.(string); isText && s != "" {
		return s, true, nil
	}
	if root, path, rooted := rootedAttributeValue(raw); rooted {
		return "$" + root + "/" + path, true, nil
	}
	return "", false, fmt.Errorf("tabcontainer %s: ActiveTabAttribute is an attribute of the enclosing data context, written like a text box's Attribute (%s)",
		w.Name, tabContainerBehaviorExample)
}

// tabContainerActiveChangeAction reads OnActiveTabChange. set is false when
// none is given.
func tabContainerActiveChangeAction(w *ast.WidgetV3) (action *ast.ActionV3, set bool, err error) {
	raw, ok := lookupPropCI(w, "OnActiveTabChange")
	if !ok {
		return nil, false, nil
	}
	if a, isAction := raw.(*ast.ActionV3); isAction && a != nil {
		return a, true, nil
	}
	return nil, false, fmt.Errorf("tabcontainer %s: OnActiveTabChange is a client action, written like OnChange (%s)",
		w.Name, tabContainerBehaviorExample)
}

// buildTabContainerBehavior applies the behaviour keys to tc, whose tab pages
// are already built and so already carry the ids the default tab resolves to.
// tabStmts are the container's tab page statements, in the order tc.TabPages
// was built from them.
func (pb *pageBuilder) buildTabContainerBehavior(w *ast.WidgetV3, tc *pages.TabContainer, tabStmts []*ast.WidgetV3) error {
	tab, set, err := tabContainerDefaultTab(w)
	if err != nil {
		return mdlerrors.NewValidationf("%v [%s]", err, tabContainerBehaviorRule)
	}
	if set {
		for i, stmt := range tabStmts {
			if stmt == tab && i < len(tc.TabPages) {
				tc.DefaultPageID = tc.TabPages[i].ID
				// Said, so the write keeps it even when it is the first tab
				// page, the value the writer also stores when none is given.
				pb.authoredDefaultTabs = append(pb.authoredDefaultTabs, w.Name)
				break
			}
		}
	}

	attr, set, err := tabContainerActiveAttributeText(w)
	if err != nil {
		return mdlerrors.NewValidationf("%v [%s]", err, tabContainerBehaviorRule)
	}
	if set {
		path, steps, sv, err := pb.resolveInputBinding(w, attr)
		if err != nil {
			return err
		}
		tc.ActiveAttributePath, tc.ActiveAttributeRefSteps, tc.ActiveSourceVariable = path, steps, sv
	}

	action, set, err := tabContainerActiveChangeAction(w)
	if err != nil {
		return mdlerrors.NewValidationf("%v [%s]", err, tabContainerBehaviorRule)
	}
	if set {
		act, err := pb.buildClientActionV3(action)
		if err != nil {
			return err
		}
		tc.ActiveOnChangeAction = act
	}
	return nil
}

// validateTabContainerBehavior is the check-time half of the refusals above.
func validateTabContainerBehavior(w *ast.WidgetV3, locationPrefix string) []linter.Violation {
	if w == nil || !strings.EqualFold(w.Type, "tabcontainer") {
		return nil
	}
	var out []linter.Violation
	report := func(err error) {
		if err == nil {
			return
		}
		out = append(out, linter.Violation{
			RuleID:   tabContainerBehaviorRule,
			Severity: linter.SeverityError,
			Message:  fmt.Sprintf("%s: %v", locationPrefix, err),
		})
	}
	_, _, err := tabContainerDefaultTab(w)
	report(err)
	_, _, err = tabContainerActiveAttributeText(w)
	report(err)
	_, _, err = tabContainerActiveChangeAction(w)
	report(err)
	return out
}

// readTabContainerBehavior reads a stored tab container's behaviour for
// describe. tabIDs and tabNames are the container's tab pages, in stored order.
// A default tab that is the first tab page is not printed: it is what the
// writer stores when none is given.
func readTabContainerBehavior(ctx *ExecContext, tc map[string]any, w *rawWidget, tabIDs, tabNames []string) {
	if pointer := extractBinaryID(tc["DefaultPagePointer"]); pointer != "" {
		for i, id := range tabIDs {
			if id != "" && id == pointer && i > 0 {
				w.TabDefault = tabNames[i]
			}
		}
	}
	if _, bound := tc["ActivePageAttributeRef"].(map[string]any); bound {
		w.TabActiveAttribute = extractInputAttribute(ctx, map[string]any{
			"AttributeRef":   tc["ActivePageAttributeRef"],
			"SourceVariable": tc["ActivePageSourceVariable"],
		})
	}
	w.TabActiveChange = renderClientActionMDL(ctx, actionMapForKey(tc, "ActivePageOnChangeAction"))
}

// describeTabContainerBehavior appends a stored tab container's behaviour to
// its header properties.
func describeTabContainerBehavior(props []string, w rawWidget) []string {
	if w.TabDefault != "" {
		props = append(props, "DefaultTab: "+mdlIdent(w.TabDefault))
	}
	if attr := w.TabActiveAttribute; attr != "" {
		// Only a plain or `$Root/Assoc/Attr` binding has an MDL spelling here;
		// `$Param.Attr` has none on a generic key, so it is said, not dropped.
		if strings.HasPrefix(attr, "$") && !strings.Contains(attr, "/") {
			props = append(props, fmt.Sprintf("-- ActiveTabAttribute %s cannot be written; the binding is dropped on re-execution", attr))
		} else {
			props = append(props, "ActiveTabAttribute: "+attr)
		}
	}
	if w.TabActiveChange != "" {
		props = append(props, actionProp("OnActiveTabChange", w.TabActiveChange))
	}
	return props
}
