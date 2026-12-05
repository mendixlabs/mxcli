// SPDX-License-Identifier: Apache-2.0

package linter_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#2784: CONV016 reported every entity event handler alike, as info.
// A handler that commits, changes or deletes objects of another entity widens
// what a commit stores — committing one object silently writes others — so it
// is now a warning that names what it writes, also through a microflow it
// calls. A handler working only on its own object, or on it through its
// generalization, stays info.
func TestConv016GradesHandlersThatWriteOtherEntities(t *testing.T) {
	for _, dir := range []string{".claude/lint-rules", "cmd/mxcli/lint-rules"} {
		t.Run(dir, func(t *testing.T) {
			cat, err := catalog.New()
			if err != nil {
				t.Fatal(err)
			}
			defer cat.Close()
			db := cat.CatalogDB()
			for _, q := range []string{
				`INSERT INTO modules_data (Id, Name) VALUES ('m', 'S')`,
				`INSERT INTO entities_data (Id, Name, QualifiedName, ModuleName, EntityType, Generalization, HasEventHandlers) VALUES
				 ('e1', 'Order',   'S.Order',   'S', 'PERSISTENT', '', 1),
				 ('e2', 'Invoice', 'S.Invoice', 'S', 'PERSISTENT', '', 1),
				 ('e3', 'Special', 'S.Special', 'S', 'PERSISTENT', 'S.Base', 1),
				 ('e4', 'Base',    'S.Base',    'S', 'PERSISTENT', '', 0),
				 ('e5', 'Line',    'S.Line',    'S', 'PERSISTENT', '', 0),
				 ('e6', 'Audit',   'S.Audit',   'S', 'PERSISTENT', '', 0)`,
				`INSERT INTO entity_event_handlers_data (Id, EntityId, EntityQualifiedName, ModuleName, Moment, Event, Microflow) VALUES
				 ('h1', 'e1', 'S.Order',   'S', 'Before', 'Commit', 'S.BCO_Order'),
				 ('h2', 'e1', 'S.Order',   'S', 'After',  'Commit', 'S.ACO_Order'),
				 ('h3', 'e2', 'S.Invoice', 'S', 'Before', 'Commit', 'S.BCO_Invoice'),
				 ('h4', 'e3', 'S.Special', 'S', 'Before', 'Commit', 'S.BCO_Special')`,
				`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ModuleName) VALUES
				 ('MICROFLOW', '', 'S.BCO_Order',   'ENTITY',    '', 'S.Order',     'change', 'S'),
				 ('MICROFLOW', '', 'S.ACO_Order',   'ENTITY',    '', 'S.Audit',     'commit', 'S'),
				 ('MICROFLOW', '', 'S.ACO_Order',   'MICROFLOW', '', 'S.SUB_Lines', 'call',   'S'),
				 ('MICROFLOW', '', 'S.SUB_Lines',   'ENTITY',    '', 'S.Line',      'change', 'S'),
				 ('MICROFLOW', '', 'S.BCO_Invoice', 'ENTITY',    '', 'S.Invoice',   'change', 'S'),
				 ('MICROFLOW', '', 'S.BCO_Invoice', 'ENTITY',    '', 'S.Line',      'retrieve', 'S'),
				 ('MICROFLOW', '', 'S.BCO_Special', 'ENTITY',    '', 'S.Base',      'change', 'S')`,
			} {
				if _, err := db.Exec(q); err != nil {
					t.Fatalf("fixture: %v", err)
				}
			}
			r, err := linter.LoadStarlarkRule(filepath.Join("..", "..", dir, "conv016_no_event_handlers.star"))
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]linter.Violation{}
			for _, v := range r.Check(linter.NewLintContextFromDB(db)) {
				for _, e := range []string{"S.Order", "S.Invoice", "S.Special"} {
					if strings.Contains(v.Message, "'"+e+"'") {
						got[e] = v
					}
				}
			}
			if len(got) != 3 {
				t.Fatalf("got findings for %d entities, want 3: %v", len(got), got)
			}
			order := got["S.Order"]
			if order.Severity != linter.SeverityWarning {
				t.Errorf("S.Order: severity %v, want warning", order.Severity)
			}
			want := "S.ACO_Order (after commit) changes S.Line (in S.SUB_Lines), commits S.Audit"
			if !strings.Contains(order.Message, want) {
				t.Errorf("S.Order message %q lacks %q", order.Message, want)
			}
			if strings.Contains(order.Message, "BCO_Order") {
				t.Errorf("S.Order message names the handler that only changes its own object: %q", order.Message)
			}
			for _, e := range []string{"S.Invoice", "S.Special"} {
				if got[e].Severity != linter.SeverityInfo {
					t.Errorf("%s: severity %v, want info (%s)", e, got[e].Severity, got[e].Message)
				}
			}
		})
	}
}
