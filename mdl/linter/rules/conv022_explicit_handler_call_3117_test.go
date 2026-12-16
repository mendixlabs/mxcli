// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"sort"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#3117: the rule's own suggestion says to do what the before-commit
// handler does explicitly before a commit without events, and a flow that did
// so (calling the handler, or the microflow the handler calls) was still
// reported. A call of either that the flow reaches before the commit clears it;
// a call after the commit, or of anything else, does not.
func TestCommitSkipsBeforeCommit_ExplicitHandlerCall_3117(t *testing.T) {
	cat, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	db := cat.CatalogDB()
	call := func(id, mfID, mf string, seq int, callee string) string {
		return "('" + id + "', 'ActionActivity', 'MicroflowCallAction', " + string(rune('0'+seq)) + ", '" + mfID + "', '" + mf + "', 'S', '', '" + callee + "', '', 0)"
	}
	commit := func(id, mfID, mf string, seq int) string {
		return "('" + id + "', 'ActionActivity', 'CommitObjectsAction', " + string(rune('0'+seq)) + ", '" + mfID + "', '" + mf + "', 'S', 'S.Gated', '', '', 0)"
	}
	flowRow := func(id, mfID, mf, from, to string) string {
		return "('" + id + "', 'SequenceFlow', '" + mfID + "', '" + mf + "', 'S', '" + from + "', '" + to + "', 0)"
	}
	for _, q := range []string{
		`INSERT INTO entities_data (Id, Name, QualifiedName, ModuleName, EntityType, Generalization) VALUES
		 ('e1', 'Gated', 'S.Gated', 'S', 'Persistent', '')`,
		`INSERT INTO entity_event_handlers_data (Id, EntityId, EntityQualifiedName, ModuleName, Moment, Event, Microflow) VALUES
		 ('h1', 'e1', 'S.Gated', 'S', 'Before', 'Commit', 'S.SUB_Gate')`,
		`INSERT INTO microflows_data (Id, Name, QualifiedName, ModuleName, MicroflowType) VALUES
		 ('g', 'SUB_Gate', 'S.SUB_Gate', 'S', 'MICROFLOW'),
		 ('m1', 'ACT_CallsCheck', 'S.ACT_CallsCheck', 'S', 'MICROFLOW'),
		 ('m2', 'ACT_CallsHandler', 'S.ACT_CallsHandler', 'S', 'MICROFLOW'),
		 ('m3', 'ACT_CallsAfter', 'S.ACT_CallsAfter', 'S', 'MICROFLOW'),
		 ('m4', 'ACT_CallsOther', 'S.ACT_CallsOther', 'S', 'MICROFLOW')`,
		`INSERT INTO activities_data (Id, ActivityType, ActionType, Sequence, MicroflowId, MicroflowQualifiedName,
			ModuleName, EntityRef, ActionRef, CommitType, WithEvents) VALUES ` +
			call("g-call", "g", "S.SUB_Gate", 1, "S.SUB_GateCheck") + "," +
			call("c1", "m1", "S.ACT_CallsCheck", 1, "S.SUB_GateCheck") + "," + commit("k1", "m1", "S.ACT_CallsCheck", 2) + "," +
			call("c2", "m2", "S.ACT_CallsHandler", 1, "S.SUB_Gate") + "," + commit("k2", "m2", "S.ACT_CallsHandler", 2) + "," +
			commit("k3", "m3", "S.ACT_CallsAfter", 1) + "," + call("c3", "m3", "S.ACT_CallsAfter", 2, "S.SUB_GateCheck") + "," +
			call("c4", "m4", "S.ACT_CallsOther", 1, "S.SUB_Other") + "," + commit("k4", "m4", "S.ACT_CallsOther", 2),
		`INSERT INTO flows_data (Id, FlowType, MicroflowId, MicroflowQualifiedName, ModuleName, OriginId, DestinationId, Sequence) VALUES ` +
			flowRow("f1", "m1", "S.ACT_CallsCheck", "c1", "k1") + "," +
			flowRow("f2", "m2", "S.ACT_CallsHandler", "c2", "k2") + "," +
			flowRow("f3", "m3", "S.ACT_CallsAfter", "k3", "c3") + "," +
			flowRow("f4", "m4", "S.ACT_CallsOther", "c4", "k4"),
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("fixture: %v\n%s", err, q)
		}
	}

	var got []string
	for _, v := range NewCommitSkipsBeforeCommitRule().Check(linter.NewLintContextFromDB(db)) {
		got = append(got, v.Location.DocumentName)
	}
	sort.Strings(got)
	want := []string{"ACT_CallsAfter", "ACT_CallsOther"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("reported %v, want %v", got, want)
	}
}
