// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#2620 (upstream mendixlabs/mxcli#1961): `alter navigation` had no
// operation for a profile's offline sync settings, so adding one entity meant
// rewriting the whole profile with `create or modify navigation`.
func TestAlterNavigation_SetDropSync_2620(t *testing.T) {
	s := buildOneStmt[*ast.AlterNavigationStmt](t, `alter navigation NativePhone {
  set sync MyModule.NewTransaction never;
  set sync MyModule.Order where [Status = 'Open'];
  set sync MyModule.Cache none preserve data
  drop sync MyModule.OldEntity;
}`)
	if len(s.Operations) != 4 {
		t.Fatalf("want 4 operations, got %d", len(s.Operations))
	}
	want := []struct{ entity, mode, constraint string }{
		{"MyModule.NewTransaction", "Never", ""},
		{"MyModule.Order", "Constrained", "[Status = 'Open']"},
		{"MyModule.Cache", "NoneAndPreserveData", ""},
	}
	for i, w := range want {
		op, ok := s.Operations[i].(*ast.SetNavSyncOp)
		if !ok {
			t.Fatalf("op %d: got %T, want *ast.SetNavSyncOp", i, s.Operations[i])
		}
		if op.Entry.Entity.String() != w.entity || op.Entry.Mode != w.mode || op.Entry.Constraint != w.constraint {
			t.Errorf("op %d: got %+v, want %s %s %q", i, op.Entry, w.entity, w.mode, w.constraint)
		}
	}
	drop, ok := s.Operations[3].(*ast.DropNavSyncOp)
	if !ok {
		t.Fatalf("op 3: got %T, want *ast.DropNavSyncOp", s.Operations[3])
	}
	if drop.Entity.String() != "MyModule.OldEntity" {
		t.Errorf("drop entity %s", drop.Entity)
	}
	if got := drop.String(); got != "drop sync MyModule.OldEntity" {
		t.Errorf("String() = %q", got)
	}
}
