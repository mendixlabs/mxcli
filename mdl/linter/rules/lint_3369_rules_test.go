// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3369: four rules for defects that only show under concurrency,
// misuse or failure. Each case pairs a model that must fire with a control
// that differs in the one property the rule is about.

// effectsOf serves flowEffects for named test flows: parsed microflows, and
// raw units for nanoflows.
func effectsOf(flows map[string]*microflows.Microflow, raws map[string]map[string]any) func(string) *flowEffects {
	return func(name string) *flowEffects {
		if mf, ok := flows[name]; ok {
			return microflowEffects(mf)
		}
		if raw, ok := raws[name]; ok {
			return rawFlowEffects(raw)
		}
		return nil
	}
}

// --- CONV033: a saving button not disabled during its action ---------------

func buttonWithAction(name string, action map[string]any) map[string]any {
	return map[string]any{
		"$Type": "Forms$Page",
		"LayoutCall": map[string]any{"Arguments": []any{map[string]any{
			"$Type":   "Forms$FormCallArgument",
			"Widgets": []any{map[string]any{"$Type": "Forms$ActionButton", "Name": name, "Action": action}},
		}}},
	}
}

func microflowAction(mf string, disabled any) map[string]any {
	a := map[string]any{
		"$Type":             "Forms$MicroflowAction",
		"MicroflowSettings": map[string]any{"$Type": "Forms$MicroflowSettings", "Microflow": mf},
	}
	if disabled != nil {
		a["DisabledDuringExecution"] = disabled
	}
	return a
}

func TestEnabledDuringSave_3369(t *testing.T) {
	saves := flowWith(orderParam(), activity(&microflows.CommitObjectsAction{CommitVariable: "Order"}))
	deletes := flowWith(orderParam(), activity(&microflows.DeleteObjectAction{DeleteVariable: "Order"}))
	onlyChanges := flowWith(orderParam(), activity(&microflows.ChangeObjectAction{ChangeVariable: "Order", Commit: microflows.CommitTypeNo}))
	callsSave := flowWith(nil, activity(&microflows.MicroflowCallAction{MicroflowCall: &microflows.MicroflowCall{Microflow: "Shop.ACT_Save"}}))
	flows := map[string]*microflows.Microflow{
		"Shop.ACT_Save": saves, "Shop.ACT_Delete": deletes, "Shop.ACT_Change": onlyChanges, "Shop.ACT_Outer": callsSave,
	}
	nanoflow := map[string]any{"$Type": "Microflows$Nanoflow", "ObjectCollection": map[string]any{"Objects": []any{
		map[string]any{"$Type": "Microflows$ActionActivity", "Action": map[string]any{
			"$Type": "Microflows$MicroflowCallAction", "MicroflowCall": map[string]any{"Microflow": "Shop.ACT_Save"}}},
	}}}
	effects := effectsOf(flows, map[string]map[string]any{"Shop.NF_Save": nanoflow})

	cases := []struct {
		name   string
		action map[string]any
		want   string // "flow|writer", "" = no finding
	}{
		{"commit, switched off", microflowAction("Shop.ACT_Save", false), "Shop.ACT_Save|Shop.ACT_Save"},
		{"delete, switched off", microflowAction("Shop.ACT_Delete", false), "Shop.ACT_Delete|Shop.ACT_Delete"},
		{"commit in a sub-microflow", microflowAction("Shop.ACT_Outer", false), "Shop.ACT_Outer|Shop.ACT_Save"},
		{"nanoflow calling a committing microflow",
			map[string]any{"$Type": "Forms$CallNanoflowClientAction", "Nanoflow": "Shop.NF_Save", "DisabledDuringExecution": false},
			"Shop.NF_Save|Shop.ACT_Save"},
		// Controls.
		{"commit, left on", microflowAction("Shop.ACT_Save", true), ""},
		{"no stored setting", microflowAction("Shop.ACT_Save", nil), ""},
		{"switched off, but nothing is stored", microflowAction("Shop.ACT_Change", false), ""},
		{"switched off, unknown flow", microflowAction("Shop.Missing", false), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := enabledSavingActions(buttonWithAction("btnSave", tc.action), effects)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no finding, got %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Widget != "btnSave" || got[0].Flow+"|"+got[0].Writer != tc.want {
				t.Fatalf("want btnSave %s, got %+v", tc.want, got)
			}
		})
	}
}

// --- CONV032: one failing record stops the scheduled batch ------------------

func retrieveOrders(where string) *microflows.ActionActivity {
	return activity(&microflows.RetrieveAction{OutputVariable: "Orders",
		Source: &microflows.DatabaseRetrieveSource{EntityQualifiedName: "Shop.Order", XPathConstraint: where}})
}

func batchLoopOver(list string, body ...microflows.MicroflowObject) *microflows.LoopedActivity {
	return &microflows.LoopedActivity{
		LoopSource:       &microflows.IterableList{ListVariableName: list, VariableName: "O"},
		ObjectCollection: &microflows.MicroflowObjectCollection{Objects: body},
	}
}

func callMicroflow(name string) *microflows.ActionActivity {
	return activity(&microflows.MicroflowCallAction{MicroflowCall: &microflows.MicroflowCall{Microflow: name}})
}

func TestBatchStopsOnFailure_3369(t *testing.T) {
	changeO := func() *microflows.ActionActivity {
		return activity(&microflows.ChangeObjectAction{ChangeVariable: "O", Commit: microflows.CommitTypeYes})
	}
	oParam := []*microflows.MicroflowParameter{{Name: "O", Type: &microflows.ObjectType{EntityQualifiedName: "Shop.Order"}}}
	handled := activity(&microflows.CommitObjectsAction{CommitVariable: "O"})
	handled.ErrorHandlingType = microflows.ErrorHandlingTypeCustomWithoutRollback
	subs := map[string]*microflows.Microflow{
		"Shop.SUB_Move":     flowWith(oParam, changeO()),
		"Shop.SUB_MoveSafe": flowWith(oParam, handled),
		"Shop.SUB_Log":      flowWith(oParam, activity(&microflows.LogMessageAction{})),
	}
	effects := effectsOf(subs, nil)

	queued := activity(&microflows.MicroflowCallAction{MicroflowCall: &microflows.MicroflowCall{
		Microflow: "Shop.SUB_Move", QueueSettings: &microflows.QueueSettings{}}})
	cases := []struct {
		name string
		mf   *microflows.Microflow
		want string // "list|writer", "" = no finding
	}{
		{"change in the loop", flowWith(nil, retrieveOrders("[Status = 'Open']"), batchLoopOver("Orders", changeO())), "Orders|"},
		{"change in a sub-microflow", flowWith(nil, retrieveOrders(""), batchLoopOver("Orders", callMicroflow("Shop.SUB_Move"))), "Orders|Shop.SUB_Move"},
		{"list handed in as a parameter", flowWith([]*microflows.MicroflowParameter{{Name: "Orders",
			Type: &microflows.ListType{EntityQualifiedName: "Shop.Order"}}}, batchLoopOver("Orders", changeO())), "Orders|"},
		// Controls.
		{"sub-microflow catches the error", flowWith(nil, retrieveOrders(""), batchLoopOver("Orders", callMicroflow("Shop.SUB_MoveSafe"))), ""},
		{"loop only reads", flowWith(nil, retrieveOrders(""), batchLoopOver("Orders", callMicroflow("Shop.SUB_Log"))), ""},
		{"list not retrieved", flowWith(nil, batchLoopOver("Orders", changeO())), ""},
		{"call runs in a task queue", flowWith(nil, retrieveOrders(""), batchLoopOver("Orders", queued)), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := batchLoops(tc.mf, effects)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no finding, got %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].List+"|"+got[0].Writer != tc.want {
				t.Fatalf("want %s, got %+v", tc.want, got)
			}
		})
	}
}

// A Java action that takes a microflow parameter calls that microflow: the
// benchmark's tick was started that way.
func TestFlowEffects_JavaActionMicroflowParameter_3369(t *testing.T) {
	mf := flowWith(nil, activity(&microflows.JavaActionCallAction{JavaAction: "Lib.RunInBatches",
		ParameterMappings: []*microflows.JavaActionParameterMapping{{Parameter: "Lib.RunInBatches.Flow",
			Value: &microflows.MicroflowParameterValue{Microflow: "Shop.SE_Tick"}}}}))
	if got := microflowEffects(mf).Calls; !reflect.DeepEqual(got, []string{"Shop.SE_Tick"}) {
		t.Fatalf("calls = %v, want [Shop.SE_Tick]", got)
	}
}

// --- CONV031: last number + 1 with no unique rule ---------------------------

func lastOrder(where string) *microflows.ActionActivity {
	return activity(&microflows.RetrieveAction{OutputVariable: "Last", Source: &microflows.DatabaseRetrieveSource{
		EntityQualifiedName: "Shop.Order", XPathConstraint: where,
		Range: &microflows.Range{RangeType: microflows.RangeTypeFirst}}})
}

func createOrderWith(attr, value string) *microflows.ActionActivity {
	return activity(&microflows.CreateObjectAction{EntityQualifiedName: "Shop.Order", OutputVariable: "New",
		InitialMembers: []*microflows.MemberChange{{AttributeQualifiedName: attr, Type: microflows.MemberChangeTypeSet, Value: value}}})
}

func TestUnprotectedNumbering_3369(t *testing.T) {
	cases := []struct {
		name string
		mf   *microflows.Microflow
		want string // "entity|attribute", "" = no finding
	}{
		{"last plus one into a new object", flowWith(nil, lastOrder(""),
			createOrderWith("Shop.Order.Number", "$Last/Number + 1")), "Shop.Order|Shop.Order.Number"},
		{"inside if-then-else, through a variable", flowWith(nil, lastOrder(""),
			activity(&microflows.CreateVariableAction{VariableName: "Next", InitialValue: "if $Last = empty then 1 else $Last/Number + 1"}),
			createOrderWith("Shop.Order.Number", "$Next")), "Shop.Order|Shop.Order.Number"},
		{"maximum over the whole table", flowWith(nil,
			activity(&microflows.RetrieveAction{OutputVariable: "All", Source: &microflows.DatabaseRetrieveSource{EntityQualifiedName: "Shop.Order"}}),
			activity(&microflows.AggregateListAction{InputVariable: "All", OutputVariable: "Max", Function: microflows.AggregateFunctionMax,
				AttributeQualifiedName: "Shop.Order.Number"}),
			createOrderWith("Shop.Order.Number", "$Max + 1")), "Shop.Order|Shop.Order.Number"},
		{"set by a change on the new object", flowWith(nil, lastOrder(""),
			activity(&microflows.CreateObjectAction{EntityQualifiedName: "Shop.Order", OutputVariable: "New"}),
			activity(&microflows.ChangeObjectAction{ChangeVariable: "New", Changes: []*microflows.MemberChange{
				{AttributeQualifiedName: "Shop.Order.Number", Value: "$Last/Number + 1"}}})), "Shop.Order|Shop.Order.Number"},
		// Controls.
		{"number within a parent", flowWith(orderParam(),
			activity(&microflows.RetrieveAction{OutputVariable: "Last", Source: &microflows.DatabaseRetrieveSource{
				EntityQualifiedName: "Shop.Line", XPathConstraint: "[Shop.Line_Order = $Order]"}}),
			activity(&microflows.CreateObjectAction{EntityQualifiedName: "Shop.Line", InitialMembers: []*microflows.MemberChange{
				{AttributeQualifiedName: "Shop.Line.LineNo", Value: "$Last/LineNo + 1"}}})), ""},
		{"counter on an existing object", flowWith(orderParam(), lastOrder(""),
			activity(&microflows.ChangeObjectAction{ChangeVariable: "Order", Changes: []*microflows.MemberChange{
				{AttributeQualifiedName: "Shop.Order.Attempts", Value: "$Last/Attempts + 1"}}})), ""},
		{"plus one on a parameter, not a stored row", flowWith(orderParam(),
			createOrderWith("Shop.Order.Number", "$Order/Number + 1")), ""},
		{"value not derived from the last row", flowWith(nil, lastOrder(""),
			createOrderWith("Shop.Order.Number", "1")), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := counterNumberings(tc.mf)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no finding, got %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Entity+"|"+got[0].Attribute != tc.want {
				t.Fatalf("want %s, got %+v", tc.want, got)
			}
		})
	}
}

// --- SEC014: write access without an input ----------------------------------

func TestEditedAttributes_3369(t *testing.T) {
	textBox := func(name, attr, editable string) map[string]any {
		w := map[string]any{"$Type": "Forms$TextBox", "Name": name,
			"AttributeRef": map[string]any{"$Type": "DomainModels$AttributeRef", "Attribute": attr}}
		if editable != "" {
			w["Editable"] = editable
		}
		return w
	}
	label := map[string]any{"$Type": "Forms$DynamicText", "Name": "txtTotal",
		"AttributeRef": map[string]any{"Attribute": "Shop.Order.Total"}}
	pluggable := func(widgetID, attr string) map[string]any {
		return map[string]any{"$Type": "CustomWidgets$CustomWidget", "Name": "w1",
			"Type": map[string]any{"WidgetId": widgetID},
			"Object": map[string]any{"Properties": []any{map[string]any{"Value": map[string]any{
				"$Type": "CustomWidgets$WidgetValue", "AttributeRef": map[string]any{"Attribute": attr}, "DataSource": nil}}}}}
	}
	page := map[string]any{"$Type": "Forms$Page", "Widgets": []any{
		textBox("txtNote", "Shop.Order.Note", "Always"),
		textBox("txtStatus", "Shop.Order.Status", "Never"),
		label,
		pluggable("com.mendix.widget.web.combobox.Combobox", "Shop.Order.Kind"),
		pluggable("com.mendix.widget.web.datagrid.Datagrid", "Shop.Order.Number"),
		map[string]any{"$Type": "Forms$SnippetCallWidget", "Name": "snip", "FormCall": map[string]any{"Form": "Shop.Snip"}},
	}}
	snippet := map[string]any{"$Type": "Forms$Snippet", "Widgets": []any{textBox("txtCity", "Shop.Order.City", "")}}
	got := sortedKeys(editedAttributes(page, func(qn string) map[string]any {
		if qn == "Shop.Snip" {
			return snippet
		}
		return nil
	}))
	want := []string{"Shop.Order.City", "Shop.Order.Kind", "Shop.Order.Note"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("edited = %v, want %v (a read-only box, a text, and a grid column do not edit)", got, want)
	}
}

func TestRawMemberChanges_3369(t *testing.T) {
	nf := map[string]any{"$Type": "Microflows$Nanoflow", "ObjectCollection": map[string]any{"Objects": []any{
		map[string]any{"$Type": "Microflows$ActionActivity", "Action": map[string]any{"$Type": "Microflows$ChangeAction",
			"Items": []any{map[string]any{"$Type": "Microflows$ChangeActionItem", "Attribute": "Shop.Order.Status"}}}},
	}}}
	if got := sortedKeys(rawMemberChanges(nf)); !reflect.DeepEqual(got, []string{"Shop.Order.Status"}) {
		t.Fatalf("changes = %v", got)
	}
}

func TestWriteGrants_3369(t *testing.T) {
	g := writeGrants{}
	// A default ReadWrite rule is expanded with bare names, an explicit member
	// access with qualified ones: both must land on one key.
	g.add("Shop.Guest", "Shop.Order", "Total")
	g.add("Shop.Guest", "Shop.Order", "Shop.Order.Total")
	g.add("Shop.Clerk", "Shop.Order", "Shop.Order.Status")
	got := g.members([]string{"Shop.Guest", "Shop.Clerk"}, "Shop.Order")
	want := []grantedMember{
		{Attribute: "Shop.Order.Status", ModuleRoles: []string{"Shop.Clerk"}},
		{Attribute: "Shop.Order.Total", ModuleRoles: []string{"Shop.Guest"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("members = %+v, want %+v", got, want)
	}
	if e := g.entities([]string{"Shop.Other"}); len(e) != 0 {
		t.Fatalf("a role without grants has entities %v", e)
	}
}

func TestSortWritableMembers_NumbersFirst_3369(t *testing.T) {
	ms := []writableMember{{Name: "Note", DataType: "String"}, {Name: "Total", DataType: "Decimal"},
		{Name: "Status", DataType: "Enumeration"}, {Name: "Code", DataType: "String"}}
	sortWritableMembers(ms)
	var names []string
	for _, m := range ms {
		names = append(names, m.Name)
	}
	if got := strings.Join(names, ","); got != "Status,Total,Code,Note" {
		t.Fatalf("order = %s", got)
	}
}
