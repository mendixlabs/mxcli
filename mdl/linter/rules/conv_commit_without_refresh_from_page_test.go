// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// CONV030 (ako/mxcli#2769, upstream mendixlabs/mxcli#2027): a microflow a page
// action calls commits an entity a database source on that page lists, without
// Refresh in client, so the list stays stale until a reload.

func overviewPage(actions ...map[string]any) map[string]any {
	widgets := []any{
		map[string]any{
			"$Type": "Forms$ListView", "Name": "listView1",
			"DataSource": map[string]any{
				"$Type":     "Forms$ListViewXPathSource",
				"EntityRef": map[string]any{"$Type": "DomainModels$DirectEntityRef", "Entity": "Shop.Order"},
			},
		},
	}
	for _, a := range actions {
		widgets = append(widgets, a)
	}
	return map[string]any{"$Type": "Forms$Page", "LayoutCall": map[string]any{"Arguments": []any{
		map[string]any{"$Type": "Forms$FormCallArgument", "Widgets": widgets},
	}}}
}

func microflowButton(name, mf string) map[string]any {
	return map[string]any{
		"$Type": "Forms$ActionButton", "Name": name,
		"Action": map[string]any{
			"$Type":             "Forms$MicroflowAction",
			"MicroflowSettings": map[string]any{"$Type": "Forms$MicroflowSettings", "Microflow": mf},
		},
	}
}

func nanoflowButton(name, nf string) map[string]any {
	return map[string]any{
		"$Type": "Forms$ActionButton", "Name": name,
		"Action": map[string]any{"$Type": "Forms$CallNanoflowClientAction", "Nanoflow": nf},
	}
}

func activity(a microflows.MicroflowAction) *microflows.ActionActivity {
	return &microflows.ActionActivity{Action: a}
}

func flowWith(params []*microflows.MicroflowParameter, objs ...microflows.MicroflowObject) *microflows.Microflow {
	return &microflows.Microflow{
		Parameters:       params,
		ObjectCollection: &microflows.MicroflowObjectCollection{Objects: objs},
	}
}

func orderParam() []*microflows.MicroflowParameter {
	return []*microflows.MicroflowParameter{{Name: "Order", Type: &microflows.ObjectType{EntityQualifiedName: "Shop.Order"}}}
}

func summaries(flows map[string]*microflows.Microflow, nanoflows map[string]map[string]any) func(string) *commitSummary {
	return func(name string) *commitSummary {
		if mf, ok := flows[name]; ok {
			return summarizeMicroflowCommits(name, mf)
		}
		if raw, ok := nanoflows[name]; ok {
			return &commitSummary{Calls: rawMicroflowCalls(raw)}
		}
		return nil
	}
}

func TestCommitWithoutRefreshFromPage_2769(t *testing.T) {
	changeCommit := func(refresh bool) *microflows.Microflow {
		return flowWith(orderParam(), activity(&microflows.ChangeObjectAction{
			ChangeVariable: "Order", Commit: microflows.CommitTypeYes, RefreshInClient: refresh}))
	}
	cases := []struct {
		name      string
		page      map[string]any
		flows     map[string]*microflows.Microflow
		nanoflows map[string]map[string]any
		want      []string // widget|entity|flow
	}{
		{
			name:  "change with commit, no refresh",
			page:  overviewPage(microflowButton("btnApprove", "Shop.ACT_Approve")),
			flows: map[string]*microflows.Microflow{"Shop.ACT_Approve": changeCommit(false)},
			want:  []string{"btnApprove|Shop.Order|"},
		},
		{
			name:  "change with commit refresh is fine",
			page:  overviewPage(microflowButton("btnApprove", "Shop.ACT_Approve")),
			flows: map[string]*microflows.Microflow{"Shop.ACT_Approve": changeCommit(true)},
		},
		{
			name: "create with commit, no refresh",
			page: overviewPage(microflowButton("btnNew", "Shop.ACT_New")),
			flows: map[string]*microflows.Microflow{"Shop.ACT_New": flowWith(nil, activity(&microflows.CreateObjectAction{
				EntityQualifiedName: "Shop.Order", OutputVariable: "New", Commit: microflows.CommitTypeYes}))},
			want: []string{"btnNew|Shop.Order|"},
		},
		{
			name: "create without commit is not a commit",
			page: overviewPage(microflowButton("btnNew", "Shop.ACT_New")),
			flows: map[string]*microflows.Microflow{"Shop.ACT_New": flowWith(nil, activity(&microflows.CreateObjectAction{
				EntityQualifiedName: "Shop.Order", OutputVariable: "New", Commit: microflows.CommitTypeNo}))},
		},
		{
			name: "commit in a sub-microflow, reached from a nanoflow",
			page: overviewPage(nanoflowButton("btnReject", "Shop.NF_Reject")),
			flows: map[string]*microflows.Microflow{
				"Shop.SUB_Commit": flowWith(orderParam(), activity(&microflows.CommitObjectsAction{CommitVariable: "Order"})),
				"Shop.ACT_Reject": flowWith(orderParam(), activity(&microflows.MicroflowCallAction{
					MicroflowCall: &microflows.MicroflowCall{Microflow: "Shop.SUB_Commit"}})),
			},
			nanoflows: map[string]map[string]any{"Shop.NF_Reject": {"ObjectCollection": map[string]any{"Objects": []any{
				map[string]any{"$Type": "Microflows$ActionActivity", "Action": map[string]any{
					"$Type": "Microflows$MicroflowCallAction", "MicroflowCall": map[string]any{"Microflow": "Shop.ACT_Reject"}}},
			}}}},
			want: []string{"btnReject|Shop.Order|Shop.SUB_Commit"},
		},
		{
			name: "a refreshing commit of the entity elsewhere in the call tree refreshes the list",
			page: overviewPage(microflowButton("btnApprove", "Shop.ACT_Approve")),
			flows: map[string]*microflows.Microflow{"Shop.ACT_Approve": flowWith(orderParam(),
				activity(&microflows.CommitObjectsAction{CommitVariable: "Order"}),
				activity(&microflows.ChangeObjectAction{ChangeVariable: "Order", Commit: microflows.CommitTypeYes, RefreshInClient: true}))},
		},
		{
			name: "an entity the page does not list",
			page: overviewPage(microflowButton("btnLog", "Shop.ACT_Log")),
			flows: map[string]*microflows.Microflow{"Shop.ACT_Log": flowWith(nil, activity(&microflows.CreateObjectAction{
				EntityQualifiedName: "Shop.AuditLog", OutputVariable: "L", Commit: microflows.CommitTypeYes}))},
		},
		{
			name: "commit of a retrieved list in a loop",
			page: overviewPage(microflowButton("btnCloseAll", "Shop.ACT_CloseAll")),
			flows: map[string]*microflows.Microflow{"Shop.ACT_CloseAll": flowWith(nil,
				activity(&microflows.RetrieveAction{OutputVariable: "Orders",
					Source: &microflows.DatabaseRetrieveSource{EntityQualifiedName: "Shop.Order"}}),
				&microflows.LoopedActivity{
					LoopSource: &microflows.IterableList{ListVariableName: "Orders", VariableName: "O"},
					ObjectCollection: &microflows.MicroflowObjectCollection{Objects: []microflows.MicroflowObject{
						activity(&microflows.ChangeObjectAction{ChangeVariable: "O", Commit: microflows.CommitTypeYesWithoutEvents}),
					}},
				})},
			want: []string{"btnCloseAll|Shop.Order|"},
		},
		{
			name: "an untyped variable is not guessed at",
			page: overviewPage(microflowButton("btnX", "Shop.ACT_X")),
			flows: map[string]*microflows.Microflow{"Shop.ACT_X": flowWith(nil,
				activity(&microflows.CommitObjectsAction{CommitVariable: "Unknown"}))},
		},
		{
			name: "recursion ends",
			page: overviewPage(microflowButton("btnLoop", "Shop.A")),
			flows: map[string]*microflows.Microflow{
				"Shop.A": flowWith(orderParam(),
					activity(&microflows.MicroflowCallAction{MicroflowCall: &microflows.MicroflowCall{Microflow: "Shop.A"}}),
					activity(&microflows.CommitObjectsAction{CommitVariable: "Order"})),
			},
			want: []string{"btnLoop|Shop.Order|"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, f := range staleCommitsOnPage(tc.page, nil, summaries(tc.flows, tc.nanoflows)) {
				got = append(got, f.Widget+"|"+f.Entity+"|"+f.Flow)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// A list in a snippet the page places is the page's list.
func TestCommitWithoutRefreshFromPage_SnippetList_2769(t *testing.T) {
	page := map[string]any{"$Type": "Forms$Page", "Widgets": []any{
		map[string]any{"$Type": "Forms$SnippetCallWidget", "Name": "snippetCall1",
			"FormCall": map[string]any{"Form": "Shop.SNIP_Orders"}},
		microflowButton("btnApprove", "Shop.ACT_Approve"),
	}}
	snippet := func(qn string) map[string]any {
		if qn != "Shop.SNIP_Orders" {
			return nil
		}
		return map[string]any{"Widgets": []any{map[string]any{
			"$Type": "Forms$DataGrid", "Name": "grid1",
			"DataSource": map[string]any{"$Type": "Forms$GridXPathSource",
				"EntityRef": map[string]any{"Entity": "Shop.Order"}},
		}}}
	}
	flows := map[string]*microflows.Microflow{"Shop.ACT_Approve": flowWith(orderParam(),
		activity(&microflows.CommitObjectsAction{CommitVariable: "Order"}))}
	got := staleCommitsOnPage(page, snippet, summaries(flows, nil))
	if len(got) != 1 || got[0].Source != "grid1" {
		t.Fatalf("want one finding naming grid1, got %+v", got)
	}
	if staleCommitsOnPage(page, nil, summaries(flows, nil)) != nil {
		t.Error("without the snippet's list the page lists nothing and nothing should be reported")
	}
}
