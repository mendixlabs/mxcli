package plan

import (
	"strings"
	"testing"
)

// planCase is one row of a table: scripts applied in the order given, the sorted
// levels expected, and (optionally) a text some finding's Why must hold.
type planCase struct {
	name    string
	scripts []string
	want    []string
	wantWhy string
}

func runPlanCases(t *testing.T, cases []planCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, res := run(t, c.scripts...)
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("findings = %v, want %v\n%s", got, c.want, flowFindings(res))
			}
			if c.wantWhy == "" {
				return
			}
			for _, f := range res.Findings {
				if strings.Contains(f.Why, c.wantWhy) {
					return
				}
			}
			t.Fatalf("no finding says %q\n%s", c.wantWhy, flowFindings(res))
		})
	}
}

// TestPlanAlterPage covers ALTER PAGE / ALTER SNIPPET operations other than a
// plain set: insert, move, wrap, replace, layout, parameters and variables.
// A move is two touches (movewidget on the source, insert at the destination);
// destructive operations collide with any touch of the same element, or of an
// element named in the other's anchor.
func TestPlanAlterPage(t *testing.T) {
	const (
		insAfterW1  = `alter page M.P { insert after w1 { actionbutton b1 (Caption: 'a') }; };`
		insAfterW1b = `alter page M.P { insert after w1 { actionbutton b2 (Caption: 'b') }; };`
		insBeforeW1 = `alter page M.P { insert before w1 { actionbutton b2 (Caption: 'b') }; };`
		insAfterW2  = `alter page M.P { insert after w2 { actionbutton b2 (Caption: 'b') }; };`
		insIntoC1   = `alter page M.P { insert into c1 { actionbutton b1 (Caption: 'a') }; };`
		insIntoC1b  = `alter page M.P { insert into c1 { actionbutton b2 (Caption: 'b') }; };`
		insAfterW10 = `alter page M.P { insert after w10 { actionbutton b2 (Caption: 'b') }; };`
		setW1       = `alter page M.P { set (Class: 'x') on w1; };`
		setW2       = `alter page M.P { set (Class: 'x') on w2; };`
		setW3       = `alter page M.P { set (Class: 'x') on w3; };`
		dropW1      = `alter page M.P { drop w1; };`
		dropW2      = `alter page M.P { drop w2; };`
		dropW1W2    = `alter page M.P { drop w1, w2; };`
		moveW1AfW2  = `alter page M.P { move w1 after w2; };`
		moveW3AfW2  = `alter page M.P { move w3 after w2; };`
		moveW1AfW9  = `alter page M.P { move w1 after w9; };`
		wrapW1      = `alter page M.P { wrap w1 in { container c9 { } }; };`
		wrapW2      = `alter page M.P { wrap w2 in { container c9 { } }; };`
		replW1      = `alter page M.P { replace w1 with { actionbutton b1 (Caption: 'a') }; };`
		replW1b     = `alter page M.P { replace w1 with { actionbutton b2 (Caption: 'b') }; };`
		replW2      = `alter page M.P { replace w2 with { actionbutton b2 (Caption: 'b') }; };`
		layoutA     = `alter page M.P { set Layout = M.LayoutA; };`
		layoutB     = `alter page M.P { set Layout = M.LayoutB; };`
		titleA      = `alter page M.P { set (Title: 'a'); };`
		titleB      = `alter page M.P { set (Title: 'b'); };`
		classPage   = `alter page M.P { set (Class: 'b'); };`
		addParam1   = `alter page M.P { add parameters $Order: M.Order; };`
		addParam1b  = `alter page M.P { add parameters $Order: M.Order2; };`
		addParam2   = `alter page M.P { add parameters $Other: M.Order; };`
		dropParam1  = `alter page M.P { drop parameters $Order; };`
		addVar1     = `alter page M.P { add variables $show: Boolean = true; };`
		addVar1b    = `alter page M.P { add variables $show: Boolean = false; };`
		dropVar1    = `alter page M.P { drop variables $show; };`
		snipSetW1   = `alter snippet M.P { set (Class: 'x') on w1; };`
		otherPage   = `alter page M.Q { set (Class: 'x') on w1; };`
		pageCreate  = `create page M.P (Title: 'T', Layout: Atlas_Core.Atlas_Default) { };`
		pageModify  = `create or modify page M.P (Title: 'T', Layout: Atlas_Core.Atlas_Default) { };`
		pageDrop    = `drop page M.P;`
	)
	runPlanCases(t, []planCase{
		// insert: the apply order decides the final order only at the same anchor.
		{"page: insert after the same widget", []string{insAfterW1, insAfterW1b}, []string{"ORDER"}, "same anchor"},
		{"page: insert into the same container", []string{insIntoC1, insIntoC1b}, []string{"ORDER"}, "same anchor"},
		{"page: insert before and after the same widget", []string{insAfterW1, insBeforeW1}, nil, ""},
		{"page: insert after different widgets", []string{insAfterW1, insAfterW2}, nil, ""},
		{"page: insert after a widget the other sets", []string{insAfterW1, setW1}, nil, ""},
		{"page: insert after a widget the other drops", []string{insAfterW1, dropW1}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		{"page: drop a widget the other inserts after", []string{dropW1, insAfterW1}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		// drop with several targets is one touch per target.
		{"page: drop two widgets, the other sets the second", []string{dropW1W2, setW2}, []string{"CONFLICT"}, ""},
		{"page: drop two widgets, the other sets a third", []string{dropW1W2, setW3}, nil, ""},
		// move: movewidget on the source plus an insert at the destination.
		{"page: move a widget the other sets", []string{moveW1AfW2, setW1}, []string{"CONFLICT"}, ""},
		{"page: set a widget the other moves", []string{setW1, moveW1AfW2}, []string{"CONFLICT"}, ""},
		{"page: move to a destination the other sets", []string{moveW1AfW2, setW2}, nil, ""},
		{"page: two moves to the same destination", []string{moveW1AfW2, moveW3AfW2}, []string{"ORDER"}, "same anchor"},
		{"page: move to the anchor of an insert", []string{moveW1AfW2, insAfterW2}, []string{"ORDER"}, "same anchor"},
		{"page: move a widget the other inserts after", []string{moveW1AfW2, insAfterW1}, []string{"CONFLICT"}, ""},
		{"page: drop the destination of a move", []string{moveW1AfW2, dropW2}, []string{"CONFLICT"}, ""},
		// wrap
		{"page: wrap a widget the other sets", []string{wrapW1, setW1}, []string{"CONFLICT"}, ""},
		{"page: wrap a widget the other drops", []string{wrapW1, dropW1}, []string{"CONFLICT"}, ""},
		{"page: wrap a widget the other inserts after", []string{wrapW1, insAfterW1}, []string{"CONFLICT"}, ""},
		{"page: wrap different widgets", []string{wrapW1, wrapW2}, nil, ""},
		{"page: wrap and set on different widgets", []string{wrapW1, setW2}, nil, ""},
		// replace
		{"page: replace the same widget twice", []string{replW1, replW1b}, []string{"CONFLICT"}, ""},
		{"page: replace different widgets", []string{replW1, replW2}, nil, ""},
		{"page: replace a widget the other sets", []string{setW1, replW1}, []string{"CONFLICT"}, ""},
		{"page: replace a widget the other inserts after", []string{replW1, insAfterW1}, []string{"CONFLICT"}, ""},
		// layout and page-level properties (the page itself is the element "(page)")
		{"page: two layouts", []string{layoutA, layoutB}, []string{"CONFLICT"}, "both change the layout"},
		{"page: the same layout twice is still a conflict", []string{layoutA, layoutA}, []string{"CONFLICT"}, "both change the layout"},
		{"page: layout and a widget property", []string{layoutA, setW1}, nil, ""},
		{"page: same page-level property", []string{titleA, titleB}, []string{"CONFLICT"}, "same property"},
		{"page: different page-level properties", []string{titleA, classPage}, nil, ""},
		{"page: a page-level and a widget property of one name", []string{classPage, setW1}, nil, ""},
		// parameters and variables
		{"page: the same parameter added twice", []string{addParam1, addParam1b}, []string{"CONFLICT"}, "same property"},
		{"page: different parameters", []string{addParam1, addParam2}, nil, ""},
		{"page: add and drop the same parameter", []string{addParam1, dropParam1}, []string{"CONFLICT"}, ""},
		{"page: the same variable added twice", []string{addVar1, addVar1b}, []string{"CONFLICT"}, "same property"},
		{"page: add and drop the same variable", []string{addVar1, dropVar1}, []string{"CONFLICT"}, ""},
		{"page: a parameter and a variable of one name do not collide", []string{addParam1, addVar1}, nil, ""},
		// units
		{"page and snippet of one name are different documents", []string{setW1, snipSetW1}, nil, ""},
		{"alters of different pages", []string{setW1, otherPage}, nil, ""},
		// whole-document statements against an alter
		{"page: create, then alter", []string{pageCreate, setW1}, []string{"DEPENDS", "DEPENDS"}, "create must come first"},
		{"page: create or modify, then alter", []string{pageModify, setW1}, []string{"CONFLICT"}, "whole document"},
		{"page: alter, then create or modify", []string{setW1, pageModify}, []string{"CONFLICT"}, "whole document"},
		{"page: alter, then drop", []string{setW1, pageDrop}, []string{"CONFLICT"}, "whole document"},
		{"page: create or modify by both", []string{pageModify, pageModify}, []string{"CONFLICT"}, "whole document"},
	})

	// An anchor names one widget: dropping w1 does not collide with an insert
	// after w10, a different widget whose name only starts the same way. Run
	// in series, the two compose (w1 is dropped and the widget lands after w10).
	t.Run("page: drop w1 vs insert after w10 compose", func(t *testing.T) {
		got, res := run(t, dropW1, insAfterW10)
		if len(got) != 0 {
			t.Fatalf("findings = %v, want none\n%s", got, flowFindings(res))
		}
	})
	t.Run("page: moving one widget to two places", func(t *testing.T) {
		got, res := run(t, moveW1AfW2, moveW1AfW9)
		if strings.Join(got, ",") != "CONFLICT" {
			t.Fatalf("findings = %v, want [CONFLICT]\n%s", got, flowFindings(res))
		}
	})
}

// TestPlanWidgetContainment covers a widget that holds other widgets: dropping
// or replacing it takes the widgets inside it along, so a change of one of them
// collides with it. The planner knows only the nesting the scripts write out
// (an insert, a replace, a wrap, a create page), so the tree comes from one of
// the scripts of the batch. Wrapping or moving the outer widget leaves the
// inner ones where they can be found, and a widget of another page, or of the
// outside of the container, is not held.
func TestPlanWidgetContainment(t *testing.T) {
	const (
		tree         = `alter page M.P { insert after w0 { container c1 { listview lv (DataSource: database from M.E) { dynamictext dt (Content: 'x') } } } };`
		treeSnippet  = `alter snippet M.P { insert after w0 { container c1 { listview lv (DataSource: database from M.E) { dynamictext dt (Content: 'x') } } } };`
		treeInto     = `alter page M.P { insert into c1 { listview lv2 (DataSource: database from M.E) { } } };`
		treeMove     = `alter page M.P { move w1 into c1; };`
		treeReplace  = `alter page M.P { replace w5 with { container c5 { dynamictext d5 (Content: 'x') } } };`
		treeWrap     = `alter page M.P { wrap w6 in { container c6 { } } };`
		dropC1       = `alter page M.P { drop widget c1; };`
		dropC5       = `alter page M.P { drop widget c5; };`
		dropC1Other  = `alter page M.Q { drop widget c1; };`
		dropC1Snip   = `alter snippet M.P { drop widget c1; };`
		dropLv       = `alter page M.P { drop widget lv; };`
		dropTpl      = `alter page M.P { drop template for M.E in lv; };`
		setLv        = `alter page M.P { set (Class: 'x') on lv; };`
		setDt        = `alter page M.P { set (Class: 'x') on dt; };`
		setLv2       = `alter page M.P { set (Class: 'x') on lv2; };`
		setW1        = `alter page M.P { set (Class: 'x') on w1; };`
		setC1        = `alter page M.P { set (Class: 'x') on c1; };`
		setD5        = `alter page M.P { set (Class: 'x') on d5; };`
		insAfterLv   = `alter page M.P { insert after lv { dynamictext t2 (Content: 'y') } };`
		replaceC1    = `alter page M.P { replace c1 with { dynamictext t3 (Content: 'x') } };`
		replaceKeeps = `alter page M.P { replace c1 with { container c1 { listview lv (DataSource: database from M.E) { } } } };`
		wrapC1       = `alter page M.P { wrap c1 in { container c9 { } }; };`
		moveC1       = `alter page M.P { move c1 after w1; };`
		replaceC5    = `alter page M.P { replace c5 with { dynamictext t5 (Content: 'x') } };`
		createTree   = `create page M.P (title: 't', layout: 'A.B') { container c1 { listview lv (DataSource: database from M.E) { template for M.F { dynamictext dtf (Content: 'f') } dynamictext dt (Content: 'x') } } placeholder Side { container cs { dynamictext ds (Content: 's') } } };`
		createSnip   = `create snippet M.S { container c1 { dynamictext dt (Content: 'x') } };`
	)
	runPlanCases(t, []planCase{
		{"containment: the container dropped, then a template of a list view in it", []string{tree, dropC1, dropTpl}, []string{"CONFLICT"}, "holds a widget the other changes"},
		{"containment: a template dropped, then the container", []string{tree, dropTpl, dropC1}, []string{"CONFLICT"}, "holds a widget the other changes"},
		{"containment: the container dropped, then a property of the list view", []string{tree, dropC1, setLv}, []string{"CONFLICT"}, "holds a widget"},
		{"containment: a property of the list view, then the container dropped", []string{tree, setLv, dropC1}, []string{"CONFLICT"}, "holds a widget"},
		{"containment: a widget two levels down", []string{tree, dropC1, setDt}, []string{"CONFLICT"}, "holds a widget"},
		{"containment: an insert after a widget of the container", []string{tree, dropC1, insAfterLv}, []string{"CONFLICT"}, "holds a widget"},
		{"containment: the container dropped, then a widget inside it dropped", []string{tree, dropC1, dropLv}, []string{"CONFLICT"}, "holds a widget"},
		{"containment: a widget inside dropped, then the container", []string{tree, dropLv, dropC1}, nil, ""},
		{"containment: the container replaced, then a property of a widget in it", []string{tree, replaceC1, setLv}, []string{"CONFLICT"}, "holds a widget"},
		{"containment: the container replaced by one with the same widgets", []string{tree, replaceKeeps, setLv}, nil, ""},
		{"containment: the container wrapped, then a widget in it changed", []string{tree, wrapC1, setLv}, nil, ""},
		{"containment: the container moved, then a widget in it changed", []string{tree, moveC1, setLv}, nil, ""},
		{"containment: a property of the container itself", []string{tree, dropC1, setC1}, []string{"CONFLICT"}, "drops/moves/wraps/replaces an element"},
		{"containment: a widget outside the container", []string{tree, dropC1, setW1}, nil, ""},
		{"containment: the same widget names on another page", []string{tree, dropC1Other, setLv}, nil, ""},
		{"containment: the same widget names in a snippet", []string{tree, dropC1Snip, setLv}, nil, ""},
		{"containment: the container of a snippet", []string{treeSnippet, dropC1Snip, setLv}, nil, ""},
		{"containment: no script shows what the container holds", []string{dropC1, dropTpl}, nil, ""},
		{"containment: an insert into the container, then the container dropped and the new widget changed", []string{tree, treeInto, dropC1, setLv2}, []string{"CONFLICT", "CONFLICT"}, "holds a widget"},
		{"containment: a widget a replace brings", []string{treeReplace, dropC5, setD5}, []string{"CONFLICT"}, "holds a widget"},
		{"containment: the container the replace brings replaced again", []string{treeReplace, replaceC5, setD5}, []string{"CONFLICT"}, "holds a widget"},
	})
	// Which widgets a drop is shown to take along, from what a create page writes
	// out: through an unnamed list view template, through a placeholder, and of a
	// snippet.
	below := func(src, unit, elem string) string {
		_, res := run(t, src, `alter `+strings.SplitN(unit, ":", 2)[0]+` `+strings.SplitN(unit, ":", 2)[1]+` { drop widget `+elem+`; };`)
		for _, tc := range res.Touches {
			if tc.Op == "dropwidget" {
				return strings.Join(tc.Below, ",")
			}
		}
		return "?"
	}
	for _, c := range []struct{ name, src, unit, elem, want string }{
		{"a create page: through the list view and its template", createTree, "page:M.P", "c1", "dt,dtf,lv"},
		{"a create page: the list view", createTree, "page:M.P", "lv", "dt,dtf"},
		{"a create page: a widget with nothing inside", createTree, "page:M.P", "dt", ""},
		{"a create page: a placeholder", createTree, "page:M.P", "cs", "ds"},
		{"a create snippet", createSnip, "snippet:M.S", "c1", "dt"},
		{"another page", createTree, "page:M.Q", "c1", ""},
		{"a widget moved into it", treeMove, "page:M.P", "c1", "w1"},
		{"a widget an insert into it brings", treeInto, "page:M.P", "c1", "lv2"},
		{"a wrap does not say where the widget goes", treeWrap, "page:M.P", "c6", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := below(c.src, c.unit, c.elem); got != c.want {
				t.Fatalf("below = %q, want %q", got, c.want)
			}
		})
	}
}
