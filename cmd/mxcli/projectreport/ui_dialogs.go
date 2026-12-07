// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"regexp"
	"strings"
)

// Pop-up pages (ako/mxcli#2918): a page with a pop-up layout has no URL and
// usually a parameter, so it cannot be loaded on its own. A page that can be
// loaded often has a button that opens it without running any logic: its
// action only shows the page, or creates an object and shows the page. The
// probe clicks that button, measures the dialog and closes it; this plans
// which widget, on which page, opens which pop-up.

// UIDialogTarget is a widget on a page that opens a pop-up page.
type UIDialogTarget struct {
	Widget string `json:"widget"`
	Page   string `json:"page"`
}

var (
	// A widget declaration in a page's MDL: `actionbutton btnNew (`.
	widgetDecl = regexp.MustCompile(`^\s*([a-z]+)\s+([A-Za-z_]\w*)\s*\(`)
	// Its action: `Action: show page X` or `Action: create object E then show page X`.
	showPageAction = regexp.MustCompile(`(?i)\baction:\s*(?:create object\s+([\w.]+)\s+then\s+)?show page\s+([\w.]+)`)
)

// UIDialogPlan says, for each page in the plan that is loaded by URL, the
// pop-ups it can open without running logic: the buttons and links in the
// page, in the snippets it uses and in the snippets its layout uses, whose
// action shows a page with a pop-up layout — directly, or after creating an
// object of an entity with no event handlers (a create runs them on the
// server). Each pop-up is planned once, from the first page that can open
// it. Needs the catalog's source table; without it nothing is planned.
func UIDialogPlan(q Querier, plan []UIPage) (map[string][]UIDialogTarget, error) {
	popups := map[string]bool{}
	ps, err := rows(q, `SELECT p.QualifiedName AS Q FROM pages_data p JOIN layouts_data l ON l.QualifiedName = p.LayoutRef
		WHERE l.LayoutType IN ('ModalPopup', 'Popup') AND COALESCE(p.Excluded, 0) = 0`)
	if err != nil {
		return nil, err
	}
	for _, r := range ps {
		popups[r["Q"]] = true
	}
	handlers := map[string]bool{}
	es, err := rows(q, `SELECT QualifiedName FROM entities_data WHERE COALESCE(HasEventHandlers, 0) <> 0`)
	if err != nil {
		return nil, err
	}
	for _, r := range es {
		handlers[r["QualifiedName"]] = true
	}
	srcRows, err := rows(q, `SELECT QualifiedName, SourceText FROM source WHERE ObjectType IN ('PAGE', 'SNIPPET')`)
	if err != nil {
		return nil, err
	}
	src := map[string]string{}
	for _, r := range srcRows {
		src[r["QualifiedName"]] = r["SourceText"]
	}
	// What each page, layout and snippet includes.
	uses := map[string][]string{}
	rs, err := rows(q, `SELECT SourceName, TargetName FROM refs WHERE RefKind IN ('layout', 'snippet_call')`)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		uses[r["SourceName"]] = append(uses[r["SourceName"]], r["TargetName"])
	}

	out := map[string][]UIDialogTarget{}
	planned := map[string]bool{}
	for _, p := range plan {
		if p.Status != UIPageChecked || p.Name == "" {
			continue
		}
		// The page, its layout and every snippet reached from either.
		seen := map[string]bool{}
		queue := []string{p.Name}
		var docs []string
		for len(queue) > 0 {
			d := queue[0]
			queue = queue[1:]
			if seen[d] {
				continue
			}
			seen[d] = true
			docs = append(docs, d)
			queue = append(queue, uses[d]...)
		}
		for _, d := range docs {
			for _, t := range dialogsIn(src[d]) {
				if !popups[t.page] || planned[t.page] || (t.entity != "" && handlers[t.entity]) {
					continue
				}
				planned[t.page] = true
				out[p.Name] = append(out[p.Name], UIDialogTarget{Widget: t.widget, Page: t.page})
			}
		}
	}
	return out, nil
}

type dialogAction struct{ widget, entity, page string }

// dialogsIn reads the show-page actions in a page's or snippet's MDL, each
// with the widget it belongs to: the nearest declaration before it, since a
// widget's properties may run over several lines.
func dialogsIn(mdl string) []dialogAction {
	var out []dialogAction
	widget := ""
	for _, line := range strings.Split(mdl, "\n") {
		if m := widgetDecl.FindStringSubmatch(line); m != nil {
			widget = m[2]
		}
		if m := showPageAction.FindStringSubmatch(line); m != nil && widget != "" {
			out = append(out, dialogAction{widget: widget, entity: m[1], page: m[2]})
		}
	}
	return out
}
