// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"slices"
	"testing"
)

// graph_dead_assets listed pages, microflows, entities, nanoflows and snippets
// but never a Java action, though the catalog indexes Java actions and the refs
// graph carries their inbound `call` edges — so graph-report's "Dead
// documents" section could not name one (ako/mxcli#3256).
func TestGraphDeadAssetsListsAnUncalledJavaAction(t *testing.T) {
	cat, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	db := cat.CatalogDB()

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec %s: %v", q, err)
		}
	}
	exec(`INSERT INTO snapshots (SnapshotId, ProjectId) VALUES ('s','p')`)
	for _, name := range []string{"JA_Called", "JA_Dead"} {
		exec(`INSERT INTO java_actions_data (Id, Name, QualifiedName, ModuleName, ProjectId, SnapshotId)
			VALUES (?, ?, ?, 'Shop', 'p', 's')`, name, name, "Shop."+name)
	}
	exec(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId,
		TargetName, RefKind, ModuleName, ProjectId, SnapshotId)
		VALUES ('MICROFLOW', '', 'Shop.ACT_Calc', 'JAVA_ACTION', '', 'Shop.JA_Called', ?, 'Shop', 'p', 's')`,
		RefKindCall)

	res, err := cat.Query(`SELECT QualifiedName FROM graph_dead_assets WHERE ObjectType = 'JAVA_ACTION'`)
	if err != nil {
		t.Fatal(err)
	}
	var dead []string
	for _, row := range res.Rows {
		dead = append(dead, row[0].(string))
	}
	if !slices.Contains(dead, "Shop.JA_Dead") {
		t.Errorf("Shop.JA_Dead has no inbound edge and is not in graph_dead_assets; got %v", dead)
	}
	// CONTROL: the called Java action is not dead.
	if slices.Contains(dead, "Shop.JA_Called") {
		t.Errorf("control: Shop.JA_Called is called and is listed dead; got %v", dead)
	}
}
