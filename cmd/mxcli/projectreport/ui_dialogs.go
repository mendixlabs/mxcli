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
// which widget, on which page, opens which pop-up. With flows
// (ako/mxcli#2946), a button that calls a microflow or nanoflow showing the
// pop-up is clicked too.

// UIDialogTarget is a widget on a page that opens a pop-up page.
type UIDialogTarget struct {
	Widget string `json:"widget"`
	Page   string `json:"page"`
	// Flow is the microflow or nanoflow the widget calls to show the page,
	// and Title the page's title in the model: the dialog must carry it, as
	// its DOM does not name the page.
	Flow  string `json:"flow,omitempty"`
	Title string `json:"title,omitempty"`
}

var (
	// A widget declaration in a page's MDL: `actionbutton btnNew (`.
	widgetDecl = regexp.MustCompile(`^\s*([a-z]+)\s+([A-Za-z_]\w*)\s*\(`)
	// Its action: `Action: show page X` or `Action: create object E then show page X`.
	showPageAction = regexp.MustCompile(`(?i)\baction:\s*(?:create object\s+[\w.]+\s+then\s+)?show page\s+([\w.]+)`)
	// Or a flow: `Action: call microflow F` or `Action: call nanoflow F`.
	callFlowAction = regexp.MustCompile(`(?i)\baction:\s*call (?:microflow|nanoflow)\s+([\w.]+)`)
)

// UIDialogPlan says, for each page in the plan that is loaded by URL, the
// pop-ups it can open: the buttons and links in the page, in the snippets it
// uses and in the snippets its layout uses, whose action shows a page with a
// pop-up layout — directly, or after creating an object. A create runs the
// entity's event handlers, which a dev or test app can take, as the tests
// and performance reports do. With flows, also those whose action calls a
// microflow or nanoflow that itself shows exactly one page, a pop-up: the
// flow runs, whatever else it does. Each pop-up is planned once, from the
// first page that can open it without a flow, else the first that can with
// one. Needs the catalog's source table; without it nothing is planned.
func UIDialogPlan(q Querier, plan []UIPage, flows bool) (map[string][]UIDialogTarget, error) {
	title := map[string]string{} // pop-up page → its title
	ps, err := rows(q, `SELECT p.QualifiedName AS Q, COALESCE(p.Title, '') AS T FROM pages_data p JOIN layouts_data l ON l.QualifiedName = p.LayoutRef
		WHERE l.LayoutType IN ('ModalPopup', 'Popup') AND COALESCE(p.Excluded, 0) = 0`)
	if err != nil {
		return nil, err
	}
	isPopup := map[string]bool{}
	for _, r := range ps {
		title[r["Q"]] = r["T"]
		isPopup[r["Q"]] = true
	}
	// The page each flow shows, when it shows exactly one: with two, which
	// one opens is the flow's logic.
	shows := map[string]string{}
	if flows {
		fs, err := rows(q, `SELECT SourceName, MIN(TargetName) AS T, COUNT(DISTINCT TargetName) AS N FROM refs
			WHERE RefKind = 'show_page' AND SourceType IN ('MICROFLOW', 'NANOFLOW') GROUP BY SourceName`)
		if err != nil {
			return nil, err
		}
		for _, r := range fs {
			if r["N"] == "1" {
				shows[r["SourceName"]] = r["T"]
			}
		}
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
	// The page, its layout and every snippet reached from either.
	docsOf := func(page string) []string {
		seen := map[string]bool{}
		queue := []string{page}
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
		return docs
	}

	out := map[string][]UIDialogTarget{}
	planned := map[string]bool{}
	// Without a flow first, then with: a pop-up both can open is opened
	// without running one.
	for _, viaFlow := range []bool{false, true} {
		if viaFlow && !flows {
			break
		}
		for _, p := range plan {
			if p.Status != UIPageChecked || p.Name == "" {
				continue
			}
			for _, d := range docsOf(p.Name) {
				for _, t := range dialogsIn(src[d]) {
					if (t.flow != "") != viaFlow {
						continue
					}
					page := t.page
					if t.flow != "" {
						page = shows[t.flow]
					}
					if !isPopup[page] || planned[page] {
						continue
					}
					planned[page] = true
					dt := UIDialogTarget{Widget: t.widget, Page: page}
					if t.flow != "" {
						dt.Flow, dt.Title = t.flow, title[page]
					}
					out[p.Name] = append(out[p.Name], dt)
				}
			}
		}
	}
	return out, nil
}

// dialogAction is a widget's show-page action (page) or call-flow action
// (flow).
type dialogAction struct{ widget, page, flow string }

// dialogsIn reads the show-page and call-flow actions in a page's or
// snippet's MDL, each with the widget it belongs to: the nearest declaration
// before it, since a widget's properties may run over several lines.
func dialogsIn(mdl string) []dialogAction {
	var out []dialogAction
	widget := ""
	for _, line := range strings.Split(mdl, "\n") {
		if m := widgetDecl.FindStringSubmatch(line); m != nil {
			widget = m[2]
		}
		if widget == "" {
			continue
		}
		if m := showPageAction.FindStringSubmatch(line); m != nil {
			out = append(out, dialogAction{widget: widget, page: m[1]})
		} else if m := callFlowAction.FindStringSubmatch(line); m != nil {
			out = append(out, dialogAction{widget: widget, flow: m[1]})
		}
	}
	return out
}
