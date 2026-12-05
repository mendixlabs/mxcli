// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"sort"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#2782: a commit without events of an entity with a before-commit
// handler skips the handler (measured: the handler's mark was set by `commit
// $X` and not by `commit $X without events` nor by a create with Commit "Yes
// without events"). The rule reports those, follows the generalization, and
// stays quiet for a commit with events, an entity without such a handler,
// and the entity's own event handler.
func TestCommitSkipsBeforeCommit(t *testing.T) {
	cat, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	db := cat.CatalogDB()
	for _, q := range []string{
		`INSERT INTO entities_data (Id, Name, QualifiedName, ModuleName, EntityType, Generalization) VALUES
		 ('e1', 'Order', 'S.Order', 'S', 'Persistent', ''),
		 ('e2', 'SpecialOrder', 'S.SpecialOrder', 'S', 'Persistent', 'S.Order'),
		 ('e3', 'Log', 'S.Log', 'S', 'Persistent', ''),
		 ('e4', 'Audit', 'S.Audit', 'S', 'Persistent', '')`,
		`INSERT INTO entity_event_handlers_data (Id, EntityId, EntityQualifiedName, ModuleName, Moment, Event, Microflow) VALUES
		 ('h1', 'e1', 'S.Order', 'S', 'Before', 'Commit', 'S.BCO_Order'),
		 ('h2', 'e1', 'S.Order', 'S', 'After', 'Commit', 'S.ACO_Order'),
		 ('h3', 'e4', 'S.Audit', 'S', 'After', 'Commit', 'S.ACO_Audit')`,
		`INSERT INTO microflows_data (Id, Name, QualifiedName, ModuleName, MicroflowType) VALUES
		 ('m1', 'ACT_Save', 'S.ACT_Save', 'S', 'MICROFLOW'),
		 ('m2', 'ACO_Order', 'S.ACO_Order', 'S', 'MICROFLOW'),
		 ('m3', 'NAV_Save', 'S.NAV_Save', 'S', 'NANOFLOW')`,
		`INSERT INTO activities_data (Id, ActivityType, ActionType, Sequence, MicroflowId, MicroflowQualifiedName,
			ModuleName, EntityRef, CommitType, WithEvents) VALUES
		 ('with',      'ActionActivity', 'CommitObjectsAction', 1, 'm1', 'S.ACT_Save', 'S', 'S.Order', '', 1),
		 ('without',   'ActionActivity', 'CommitObjectsAction', 2, 'm1', 'S.ACT_Save', 'S', 'S.Order', '', 0),
		 ('create',    'ActionActivity', 'CreateObjectAction',  3, 'm1', 'S.ACT_Save', 'S', 'S.Order', 'YesWithoutEvents', 0),
		 ('change',    'ActionActivity', 'ChangeObjectAction',  4, 'm1', 'S.ACT_Save', 'S', 'S.SpecialOrder', 'YesWithoutEvents', 0),
		 ('change-no', 'ActionActivity', 'ChangeObjectAction',  5, 'm1', 'S.ACT_Save', 'S', 'S.Order', 'No', 0),
		 ('log',       'ActionActivity', 'CommitObjectsAction', 6, 'm1', 'S.ACT_Save', 'S', 'S.Log', '', 0),
		 ('audit',     'ActionActivity', 'CommitObjectsAction', 7, 'm1', 'S.ACT_Save', 'S', 'S.Audit', '', 0),
		 ('own',       'ActionActivity', 'CommitObjectsAction', 1, 'm2', 'S.ACO_Order', 'S', 'S.Order', '', 0),
		 ('nf',        'ActionActivity', 'CommitObjectsAction', 1, 'm3', 'S.NAV_Save', 'S', 'S.Order', '', 0)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}

	got := NewCommitSkipsBeforeCommitRule().Check(linter.NewLintContextFromDB(db))
	var msgs []string
	for _, v := range got {
		msgs = append(msgs, v.Message)
		if v.Severity != linter.SeverityWarning || v.RuleID != "CONV022" {
			t.Errorf("finding %q: rule %s severity %v", v.Message, v.RuleID, v.Severity)
		}
	}
	sort.Strings(msgs)
	want := []string{
		"Microflow 'S.ACT_Save' changes and commits S.SpecialOrder without events, so its before-commit event handler S.BCO_Order does not run: the object is stored without what that handler checks or sets.",
		"Microflow 'S.ACT_Save' commits S.Order without events, so its before-commit event handler S.BCO_Order does not run: the object is stored without what that handler checks or sets.",
		"Microflow 'S.ACT_Save' creates and commits S.Order without events, so its before-commit event handler S.BCO_Order does not run: the object is stored without what that handler checks or sets.",
	}
	if len(msgs) != len(want) {
		t.Fatalf("got %d findings, want %d:\n%v", len(msgs), len(want), msgs)
	}
	for i := range want {
		if msgs[i] != want[i] {
			t.Errorf("finding %d:\n got  %s\n want %s", i, msgs[i], want[i])
		}
	}
}

func TestCommitSkipsBeforeCommit_RequiresFullCatalog(t *testing.T) {
	if got := NewCommitSkipsBeforeCommitRule().RequiredCatalogMode(); got != linter.CatalogFull {
		t.Errorf("RequiredCatalogMode = %v, want CatalogFull (it reads activities)", got)
	}
}
