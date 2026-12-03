package plan

import (
	"strings"
	"testing"
)

// TestPlanAlterWorkflow covers the ALTER WORKFLOW operations: outcomes, paths,
// boundary events and the activity-level ones. An activity reference is a name,
// or name@n when several match.
func TestPlanAlterWorkflow(t *testing.T) {
	const (
		insOutcomeT1     = `alter workflow M.WF { insert into T1 { outcomes 'Rejected' { } } };`
		insOutcomeT1c    = `alter workflow M.WF { insert into T1 { outcomes 'Escalated' { } } };`
		insOutcomeT2     = `alter workflow M.WF { insert into T2 { outcomes 'Rejected' { } } };`
		dropOutcomeT1    = `alter workflow M.WF { drop T1 outcome 'Rejected'; };`
		dropOutcomeT1c   = `alter workflow M.WF { drop T1 outcome 'Escalated'; };`
		insPathS1        = `alter workflow M.WF { insert into S1 { path { } } };`
		dropPathS1       = `alter workflow M.WF { drop S1 path 2; };`
		insDecision      = `alter workflow M.WF { insert into D1 { outcomes 'M.Status.Urgent' -> { } } };`
		insDecisionB     = `alter workflow M.WF { insert into D1 { outcomes 'M.Status.Normal' -> { } } };`
		dropT1           = `alter workflow M.WF { drop T1; };`
		dropT2           = `alter workflow M.WF { drop T2; };`
		dropT1At2        = `alter workflow M.WF { drop T1@2; };`
		dropOutcomeT1At2 = `alter workflow M.WF { drop T1@2 outcome 'Rejected'; };`
		dropS1           = `alter workflow M.WF { drop S1; };`
		replT1           = `alter workflow M.WF { replace T1 with { call microflow M.F as c1 caption 'x'; } };`
		replT1b          = `alter workflow M.WF { replace T1 with { call microflow M.G as c1 caption 'x'; } };`
		setPageT1        = `alter workflow M.WF { set (Page: M.PageA) on T1; };`
		setPageT1b       = `alter workflow M.WF { set (Page: M.PageB) on T1; };`
		setDescT1        = `alter workflow M.WF { set (Description: 'd') on T1; };`
		setPageT2        = `alter workflow M.WF { set (Page: M.PageB) on T2; };`
		setPageT1At2     = `alter workflow M.WF { set (Page: M.PageB) on T1@2; };`
		setDisplayA      = `alter workflow M.WF { set (Display: 'a'); };`
		setDisplayB      = `alter workflow M.WF { set (Display: 'b'); };`
		setDueDate       = `alter workflow M.WF { set (DueDate: addDays([%CurrentDateTime%], 7)); };`
		insAfterT1       = `alter workflow M.WF { insert after T1 { call microflow M.F as c1 caption 'x'; } };`
		insAfterT1b      = `alter workflow M.WF { insert after T1 { call microflow M.G as c2 caption 'y'; } };`
		insBeforeT1      = `alter workflow M.WF { insert before T1 { call microflow M.G as c2 caption 'y'; } };`
		insAfterT1At2    = `alter workflow M.WF { insert after T1@2 { call microflow M.G as c2 caption 'y'; } };`
		boundaryT1       = `alter workflow M.WF { insert into T1 { boundary event non interrupting timer addDays([%CurrentDateTime%], 1) { } } };`
		otherWf          = `alter workflow M.Other { drop T1; };`
		wfCreate         = "create workflow M.WF\n  parameter $WorkflowContext: M.Entity\nbegin\n  user task T1 'x' outcomes 'Done' { };\nend workflow;"
		wfDrop           = `drop workflow M.WF;`
	)
	runPlanCases(t, []planCase{
		// outcomes (an insert anchors on the task and the outcome name)
		{"workflow: the same outcome inserted twice", []string{insOutcomeT1, insOutcomeT1}, []string{"ORDER"}, "same anchor"},
		{"workflow: different outcomes of one task", []string{insOutcomeT1, insOutcomeT1c}, nil, ""},
		{"workflow: outcomes of different tasks", []string{insOutcomeT1, insOutcomeT2}, nil, ""},
		{"workflow: insert and drop of one outcome", []string{insOutcomeT1, dropOutcomeT1}, nil, ""},
		{"workflow: drop of different outcomes", []string{dropOutcomeT1, dropOutcomeT1c}, nil, ""},
		{"workflow: drop the task the other adds an outcome to", []string{insOutcomeT1, dropT1}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		// the outcome is the element "act:T1/outcome:Rejected", owned by the task
		{"workflow: drop an outcome of a task the other drops", []string{dropOutcomeT1, dropT1}, []string{"CONFLICT"}, "an activity whose outcome"},
		{"workflow: drop a task and then one of its outcomes", []string{dropT1, dropOutcomeT1}, []string{"CONFLICT"}, "an activity whose outcome"},
		{"workflow: drop an outcome of a task the other replaces", []string{replT1, dropOutcomeT1}, []string{"CONFLICT"}, "an activity whose outcome"},
		{"workflow: drop a path of a split the other drops", []string{dropS1, dropPathS1}, []string{"CONFLICT"}, "an activity whose outcome"},
		{"workflow: drop an outcome of one task and another task", []string{dropOutcomeT1, dropT2}, nil, ""},
		{"workflow: drop an outcome of a task and the same task at another position", []string{dropOutcomeT1, dropT1At2}, nil, ""},
		{"workflow: drop an outcome of a task at one position and that task", []string{dropOutcomeT1At2, dropT1At2}, []string{"CONFLICT"}, "an activity whose outcome"},
		{"workflow: drop an outcome and set a property of its task", []string{dropOutcomeT1, setPageT1}, nil, ""},
		{"workflow: set a property of a task and drop one of its outcomes", []string{setPageT1, dropOutcomeT1}, nil, ""},
		{"workflow: drop an outcome of a task in another workflow's task drop", []string{dropOutcomeT1, otherWf}, nil, ""}, // decisions: an outcome with a value
		{"workflow: different decision outcomes", []string{insDecision, insDecisionB}, nil, ""},
		{"workflow: the same decision outcome twice", []string{insDecision, insDecision}, []string{"ORDER"}, "same anchor"},
		// paths
		{"workflow: two paths inserted into one split", []string{insPathS1, insPathS1}, []string{"ORDER"}, "same anchor"},
		{"workflow: path inserted and dropped", []string{insPathS1, dropPathS1}, nil, ""},
		{"workflow: drop the split the other adds a path to", []string{insPathS1, dropS1}, []string{"CONFLICT"}, ""},
		// boundary events
		// SUSPECT, current behaviour: a boundary event is not modelled by name; it becomes an
		// "other" touch of "(workflow)" (marked Guess, yet not listed as unmodelled, because
		// its unit is the workflow), so it never collides with its task being dropped.
		{"workflow: SUSPECT boundary event on a task the other drops is not reported", []string{boundaryT1, dropT1}, nil, ""},
		{"workflow: SUSPECT two boundary events on one task are not reported", []string{boundaryT1, boundaryT1}, nil, ""},
		// activities
		{"workflow: replace the same activity twice", []string{replT1, replT1b}, []string{"CONFLICT"}, ""},
		{"workflow: replace and set the same activity", []string{replT1, setPageT1}, []string{"CONFLICT"}, ""},
		{"workflow: drop and set the same activity", []string{dropT1, setPageT1}, []string{"CONFLICT"}, ""},
		{"workflow: same property of one activity", []string{setPageT1, setPageT1b}, []string{"CONFLICT"}, "same property"},
		{"workflow: different properties of one activity", []string{setPageT1, setDescT1}, nil, ""},
		{"workflow: same property of different activities", []string{setPageT1, setPageT2}, nil, ""},
		{"workflow: the same name at different positions are different activities", []string{setPageT1, setPageT1At2}, nil, ""},
		{"workflow: workflow-level property twice", []string{setDisplayA, setDisplayB}, []string{"CONFLICT"}, "same property"},
		{"workflow: different workflow-level properties", []string{setDisplayA, setDueDate}, nil, ""},
		{"workflow: workflow-level and activity-level", []string{setDisplayA, setPageT1}, nil, ""},
		{"workflow: insert after and before the same activity", []string{insAfterT1, insBeforeT1}, nil, ""},
		{"workflow: insert after the same activity twice", []string{insAfterT1, insAfterT1b}, []string{"ORDER"}, "same anchor"},
		{"workflow: insert after T1 and after T1@2", []string{insAfterT1, insAfterT1At2}, nil, ""},
		{"workflow: replace the activity the other inserts after", []string{insAfterT1, replT1}, []string{"CONFLICT"}, ""},
		{"workflow: alters of different workflows", []string{dropT1, otherWf}, nil, ""},
		// whole document
		{"workflow: create, then alter", []string{wfCreate, setPageT1}, []string{"DEPENDS", "DEPENDS"}, "create must come first"},
		{"workflow: alter, then drop", []string{setPageT1, wfDrop}, []string{"CONFLICT"}, "whole document"},
	})
}

// TestPlanMenuAndNavigation covers ALTER NAVIGATION and ALTER MENU: items
// addressed by caption path, page clauses (home, login, not found) and the move.
// A move is a "movewidget" of the item plus an insert at the destination, like
// ALTER PAGE.
func TestPlanMenuAndNavigation(t *testing.T) {
	const (
		insTop        = `alter navigation Responsive { insert { menu item 'A' (OnClick: show page M.P1) } };`
		insTopB       = `alter navigation Responsive { insert { menu item 'B' (OnClick: show page M.P2) } };`
		insAfterHome  = `alter navigation Responsive { insert after 'Home' { menu item 'A' (OnClick: show page M.P1) } };`
		insAfterHomeB = `alter navigation Responsive { insert after 'Home' { menu item 'B' (OnClick: show page M.P2) } };`
		insBefHome    = `alter navigation Responsive { insert before 'Home' { menu item 'B' (OnClick: show page M.P2) } };`
		insAfterOps   = `alter navigation Responsive { insert after 'Ops' { menu item 'B' (OnClick: show page M.P2) } };`
		dropHome      = `alter navigation Responsive { drop 'Home'; };`
		dropOps       = `alter navigation Responsive { drop 'Ops'; };`
		dropHomeOps   = `alter navigation Responsive { drop 'Home', 'Ops'; };`
		replHome      = `alter navigation Responsive { replace 'Home' with { menu item 'H2' (OnClick: show page M.P2) } };`
		setCapHome    = `alter navigation Responsive { set (Caption: 'Start') on 'Home'; };`
		setIconHome   = `alter navigation Responsive { set (Icon: none) on 'Home'; };`
		setCapHome2   = `alter navigation Responsive { set (Caption: 'Begin') on 'Home'; };`
		setCapOps     = `alter navigation Responsive { set (Caption: 'Begin') on 'Ops'; };`
		setCapAdmin   = `alter navigation Responsive { set (Caption: 'x') on 'Admin'; };`
		moveHomeAft   = `alter navigation Responsive { move 'Home' after 'Ops'; };`
		moveAdminAft  = `alter navigation Responsive { move 'Admin' after 'Ops'; };`
		moveHomeBef   = `alter navigation Responsive { move 'Home' before 'Admin'; };`
		login1        = `alter navigation Responsive { set login page M.Login1; };`
		login2        = `alter navigation Responsive { set login page M.Login2; };`
		dropLogin     = `alter navigation Responsive { drop login page; };`
		notFound1     = `alter navigation Responsive { set not found page M.NF1; };`
		homeRoleA     = `alter navigation Responsive { set home page M.P1 for M.RoleA; };`
		homeRoleA2    = `alter navigation Responsive { set home page M.P2 for M.RoleA; };`
		homeRoleB     = `alter navigation Responsive { set home page M.P2 for M.RoleB; };`
		dropHomeRole  = `alter navigation Responsive { drop home page for M.RoleA; };`
		homeDefault   = `alter navigation Responsive { set home page M.P1; };`
		otherProfile  = `alter navigation Tablet { drop 'Home'; };`
		menuInsTop    = `alter menu M.Main { insert { menu item 'A' (OnClick: show page M.P1) } };`
		menuDropHome  = `alter menu M.Main { drop 'Home'; };`
		menuSetHome   = `alter menu M.Main { set (Caption: 'Start') on 'Home'; };`
		menuOther     = `alter menu M.Other { drop 'Home'; };`
	)
	runPlanCases(t, []planCase{
		// insert
		{"navigation: two appends at the top", []string{insTop, insTopB}, []string{"ORDER"}, "same anchor"},
		{"navigation: two inserts after one item", []string{insAfterHome, insAfterHomeB}, []string{"ORDER"}, "same anchor"},
		{"navigation: insert before and after one item", []string{insAfterHome, insBefHome}, nil, ""},
		{"navigation: inserts after different items", []string{insAfterHome, insAfterOps}, nil, ""},
		{"navigation: insert after an item the other drops", []string{insAfterHome, dropHome}, []string{"CONFLICT"}, "drops/moves/wraps/replaces"},
		{"navigation: drop an item the other replaces", []string{dropHome, replHome}, []string{"CONFLICT"}, ""},
		{"navigation: drop two items, the other sets the second", []string{dropHomeOps, setCapOps}, []string{"CONFLICT"}, ""},
		{"navigation: drop two items, the other sets a third", []string{dropHomeOps, setCapAdmin}, nil, ""},
		// set
		{"navigation: same property of one item", []string{setCapHome, setCapHome2}, []string{"CONFLICT"}, "same property"},
		{"navigation: different properties of one item", []string{setCapHome, setIconHome}, nil, ""},
		{"navigation: same property of different items", []string{setCapHome, setCapOps}, nil, ""},
		{"navigation: set the caption of an item the other drops", []string{setCapHome, dropHome}, []string{"CONFLICT"}, ""},
		// move
		{"navigation: move an item the other sets", []string{moveHomeAft, setCapHome}, []string{"CONFLICT"}, ""},
		{"navigation: move to a destination the other sets", []string{moveHomeAft, setCapOps}, nil, ""},
		{"navigation: two moves to one destination", []string{moveHomeAft, moveAdminAft}, []string{"ORDER"}, "same anchor"},
		{"navigation: a move and an insert at the same destination", []string{moveHomeAft, insAfterOps}, []string{"ORDER"}, "same anchor"},
		{"navigation: move an item the other drops", []string{moveHomeAft, dropHome}, []string{"CONFLICT"}, ""},
		{"navigation: move to a destination the other drops", []string{moveHomeAft, dropOps}, []string{"CONFLICT"}, ""},
		{"navigation: one item moved to two places", []string{moveHomeAft, moveHomeBef}, []string{"CONFLICT"}, ""},
		// page clauses
		{"navigation: two login pages", []string{login1, login2}, []string{"CONFLICT"}, "same property"},
		{"navigation: set and drop the login page", []string{login1, dropLogin}, []string{"CONFLICT"}, "same property"},
		{"navigation: login page and not found page", []string{login1, notFound1}, nil, ""},
		{"navigation: home page of one role twice", []string{homeRoleA, homeRoleA2}, []string{"CONFLICT"}, "same property"},
		{"navigation: set and drop the home page of one role", []string{homeRoleA, dropHomeRole}, []string{"CONFLICT"}, "same property"},
		{"navigation: home pages of different roles", []string{homeRoleA, homeRoleB}, nil, ""},
		{"navigation: default home page and a role's", []string{homeDefault, homeRoleA}, nil, ""},
		{"navigation: alters of different profiles", []string{dropHome, otherProfile}, nil, ""},
		// menu documents
		{"menu: two appends", []string{menuInsTop, menuInsTop}, []string{"ORDER"}, "same anchor"},
		{"menu: set an item the other drops", []string{menuSetHome, menuDropHome}, []string{"CONFLICT"}, ""},
		{"menu: alters of different menu documents", []string{menuDropHome, menuOther}, nil, ""},
		{"a navigation profile and a menu document are different units", []string{dropHome, menuDropHome}, nil, ""},
	})

	// A move is two touches: the item (movewidget) and the destination (insert).
	// The source has no anchor, the destination has "<position> <target>". The
	// move code in menuTouches appends the first touch inside the case and the
	// second one through the shared append at the end of the loop, so both reach
	// the result (unlike DROP, which appends itself and `continue`s).
	t.Run("navigation: a move yields a movewidget and an insert touch", func(t *testing.T) {
		_, res := run(t, moveHomeAft)
		if len(res.Touches) != 2 {
			t.Fatalf("touches = %v, want 2 (movewidget + insert)", res.Touches)
		}
		mv, ins := res.Touches[0], res.Touches[1]
		if mv.Op != "movewidget" || mv.Elem != "'Home'" || mv.Anchor != "" {
			t.Fatalf("first touch = %+v, want movewidget of 'Home' with no anchor", mv)
		}
		if ins.Op != "insert" || ins.Elem != "'Ops'" || ins.Anchor != "after 'Ops'" {
			t.Fatalf("second touch = %+v, want insert on 'Ops' anchored \"after 'Ops'\"", ins)
		}
	})
	t.Run("navigation: page clause touches carry the clause (and role) as property", func(t *testing.T) {
		_, res := run(t, homeRoleA)
		if len(res.Touches) != 1 || strings.Join(res.Touches[0].Props, ",") != "home:M.RoleA" {
			t.Fatalf("touches = %+v, want one touch with prop home:M.RoleA", res.Touches)
		}
	})
}

func TestPlanBoundaryEventTouch(t *testing.T) {
	_, res := run(t, `alter workflow M.WF { insert into T1 { boundary event non interrupting timer addDays([%CurrentDateTime%], 1) { } } };`)
	if len(res.Touches) != 1 {
		t.Fatalf("touches = %+v, want 1", res.Touches)
	}
	x := res.Touches[0]
	if x.Op != "other" || x.Elem != "(workflow)" || !x.Guess || x.Unit != "workflow:M.WF" {
		t.Fatalf("touch = %+v, want an \"other\" guess on (workflow)", x)
	}
	if len(res.Unmodelled) != 0 {
		t.Fatalf("unmodelled = %v, want none: only a touch on module:* is listed", res.Unmodelled)
	}
}
