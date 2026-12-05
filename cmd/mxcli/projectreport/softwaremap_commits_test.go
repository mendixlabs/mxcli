// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"reflect"
	"testing"
)

// ako/mxcli#2786: the software map shows, per entry point and entity, where
// the call tree commits it — with events off, keep-earlier error handling, and
// what a commit handler stores besides — and which validation the use case
// runs.
func TestMapCommitScopes(t *testing.T) {
	f := newFixture(t)
	f.module("Sales", "")
	f.entity("Sales.Order", "PERSISTENT", "")
	f.entity("Sales.Line", "PERSISTENT", "")
	f.entity("Sales.Audit", "PERSISTENT", "")
	for _, m := range []string{"Sales.ACT_Save", "Sales.VAL_Order", "Sales.SUB_Lines", "Sales.BCO_Order", "Sales.SUB_Unused"} {
		f.microflow(m, true, "")
	}
	f.page("Sales.Order_Edit")
	f.ref("Sales.Order_Edit", "PAGE", "Sales.ACT_Save", "MICROFLOW", "action")
	f.call("Sales.ACT_Save", "Sales.VAL_Order")
	f.call("Sales.ACT_Save", "Sales.SUB_Lines")
	f.exec(`INSERT INTO entity_event_handlers_data (Id, EntityQualifiedName, ModuleName, Moment, Event, Microflow)
		VALUES ('h', 'Sales.Order', 'Sales', 'Before', 'Commit', 'Sales.BCO_Order')`)
	f.exec(`INSERT INTO activities_data (Id, ActivityType, ActionType, Sequence, MicroflowQualifiedName, ModuleName,
		EntityRef, CommitType, WithEvents, ErrorHandlingType) VALUES
		('1', 'ActionActivity', 'CommitObjectsAction',      1, 'Sales.ACT_Save',   'Sales', 'Sales.Order', '',                 1, 'Rollback'),
		('2', 'ActionActivity', 'ChangeObjectAction',       1, 'Sales.SUB_Lines',  'Sales', 'Sales.Line',  'YesWithoutEvents', 0, 'Continue'),
		('3', 'ActionActivity', 'ChangeObjectAction',       2, 'Sales.SUB_Lines',  'Sales', 'Sales.Order', 'No',               0, ''),
		('4', 'ActionActivity', 'ValidationFeedbackAction', 1, 'Sales.VAL_Order',  'Sales', '',            '',                 0, ''),
		('5', 'ActionActivity', 'CreateObjectAction',       1, 'Sales.BCO_Order',  'Sales', 'Sales.Audit', 'Yes',              1, ''),
		('6', 'ActionActivity', 'CommitObjectsAction',      1, 'Sales.SUB_Unused', 'Sales', 'Sales.Line',  '',                 1, '')`)

	d, err := CollectMap(f.cat, ScopeOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	val := []string{"Sales.VAL_Order", "validation feedback in Sales.VAL_Order"}
	want := []MapCommitScope{
		{Entry: "Sales.ACT_Save", Kinds: "page button", Entity: "Sales.Audit", In: []string{"via Sales.Order event handler Sales.BCO_Order"}, Validates: val},
		{Entry: "Sales.ACT_Save", Kinds: "page button", Entity: "Sales.Line", In: []string{"Sales.SUB_Lines (without events, error handling: continue)"}, Validates: val},
		{Entry: "Sales.ACT_Save", Kinds: "page button", Entity: "Sales.Order", In: []string{"Sales.ACT_Save"}, Validates: val},
	}
	if !reflect.DeepEqual(d.CommitScopes, want) {
		t.Errorf("commit scopes:\n got  %+v\n want %+v", d.CommitScopes, want)
	}

	env, _ := NewEnvelope("map", "Shop", "now", "test", d, MapMethod, MapLimits, nil)
	doc, err := RenderMap(env, &Annotations{})
	if err != nil {
		t.Fatal(err)
	}
	var md bytes.Buffer
	_ = RenderMarkdown(&md, doc)
	mustContain(t, md.String(), "Commit scopes",
		"| `Sales.ACT_Save` | page button | `Sales.Audit` | via Sales.Order event handler Sales.BCO_Order | Sales.VAL_Order, validation feedback in Sales.VAL_Order |",
		"|  |  | `Sales.Line` | Sales.SUB_Lines (without events, error handling: continue) |  |")
	var html bytes.Buffer
	if err := RenderMapHTML(&html, env, &Annotations{}); err != nil {
		t.Fatal(err)
	}
	mustContain(t, html.String(), "['commits','Commit scopes']", `"commitScopes":`)
}
