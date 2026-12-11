// SPDX-License-Identifier: Apache-2.0

package linter

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

// ActivitiesIn runs once per flow in CONV022–CONV024 and in Starlark's
// activities_for(). Without an index on the flow's name every call read the
// whole activities table, so those rules cost flows × activities: about 2.5
// minutes each on an app with 11,000 microflows and 180,000 activities
// (ako/mxcli#3021). The plan is asserted rather than the time, because a plan
// is exact on any machine and names the mechanism.
//
// The control drops the index and requires the same assertion to fail, so the
// test is shown to detect a scan rather than passing on whatever plan SQLite
// happens to choose.
func TestActivitiesInSearchesByFlowName_Issue3021(t *testing.T) {
	cat, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	db := cat.CatalogDB()

	plan := func() string {
		t.Helper()
		var lines []string
		for _, nested := range []bool{false, true} {
			rows, err := db.Query("EXPLAIN QUERY PLAN "+activitiesInQuery, "Mod.Flow", nested)
			if err != nil {
				t.Fatalf("explain: %v", err)
			}
			for rows.Next() {
				var id, parent, notUsed int
				var detail string
				if err := rows.Scan(&id, &parent, &notUsed, &detail); err != nil {
					t.Fatalf("scan plan row: %v", err)
				}
				lines = append(lines, detail)
			}
			rows.Close()
		}
		return strings.Join(lines, "\n")
	}
	searchesWithoutSort := func(p string) bool {
		return strings.Contains(p, "USING INDEX") &&
			!strings.Contains(p, "SCAN") &&
			!strings.Contains(p, "TEMP B-TREE")
	}

	if p := plan(); !searchesWithoutSort(p) {
		t.Fatalf("ActivitiesIn must search activities_data by (MicroflowQualifiedName, Sequence) "+
			"without a scan or a sort; plan:\n%s", p)
	}

	// Control: without the index the same assertion has to fail.
	if _, err := db.Exec(`DROP INDEX idx_activities_microflow_name`); err != nil {
		t.Fatalf("control: drop index: %v", err)
	}
	if p := plan(); searchesWithoutSort(p) {
		t.Fatalf("control: the plan still passes with the index dropped, so the assertion "+
			"detects nothing; plan:\n%s", p)
	}
}
