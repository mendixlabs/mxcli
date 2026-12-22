// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"testing"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3259: a flow that names another flow in a string literal — the
// shape used to invoke a microflow dynamically from a Java action — left no
// refs row, so QUAL004 and graph-report called the target dead and `refs`
// found nothing, while the same name held in a constant got a `by_name` edge.
func TestLiteralByNameRefs(t *testing.T) {
	var flows []*microflows.Microflow
	for _, n := range []string{"Act_Dispatch", "Sub_Tick", "Sub_Other"} {
		mf := &microflows.Microflow{ContainerID: loopTestModule, Name: n, ObjectCollection: &microflows.MicroflowObjectCollection{}}
		mf.ID = model.ID("mf-" + n)
		flows = append(flows, mf)
	}
	nf := &microflows.Nanoflow{ContainerID: loopTestModule, Name: "NF_Client", ObjectCollection: &microflows.MicroflowObjectCollection{}}
	nf.ID = "nf-client"
	cat := buildFlowsForTest(t, flows, []*microflows.Nanoflow{nf}, nil)
	db := cat.CatalogDB()
	for i, c := range [][3]string{
		{"Loops.Act_Dispatch", "expression", "'Loops.Sub_Tick'"},                     // the reported case
		{"Loops.Act_Dispatch", "expression", "'Loops.Sub_Tick'"},                     // twice: one edge
		{"Loops.Act_Dispatch", "expression", "if $x then 'loops.sub_other' else ''"}, // case-insensitive, stored spelling
		{"Loops.Act_Dispatch", "expression", "'Loops.Sub_' + $Suffix"},               // assembled: never resolvable
		{"Loops.Act_Dispatch", "expression", "'see Loops.Sub_Tick'"},                 // prose mentioning a name
		{"Loops.Act_Dispatch", "expression", "'Loops.Missing'"},                      // resolves to nothing
		{"Loops.Act_Dispatch", "expression", "'Loops.Order'"},                        // not a flow
		{"Loops.Act_Dispatch", "xpath", "[Name = 'Loops.Sub_Tick']"},                 // a value compared, not a call
		{"Loops.NF_Client", "expression", "'Loops.Sub_Tick'"},                        // a nanoflow names it too
	} {
		if _, err := db.Exec(`INSERT INTO flow_expressions_data (Id, MicroflowQualifiedName, ModuleName, Kind, Text)
			VALUES (?, ?, 'Loops', ?, ?)`, i, c[0], c[1], c[2]); err != nil {
			t.Fatal(err)
		}
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	b := &Builder{catalog: cat, snapshot: &Snapshot{ID: "snap"}, fullMode: true}
	b.tx = wrapTx(tx)
	stmt, err := b.tx.Prepare(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ModuleName, ProjectId, SnapshotId)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	n := b.extractLiteralByNameRefs(stmt, "p", "snap")
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	res, err := cat.Query(`SELECT SourceType, SourceName, TargetType, TargetName, RefKind, ModuleName FROM refs ORDER BY SourceName, TargetName`)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]any{
		{"MICROFLOW", "Loops.Act_Dispatch", "MICROFLOW", "Loops.Sub_Other", "by_name", "Loops"},
		{"MICROFLOW", "Loops.Act_Dispatch", "MICROFLOW", "Loops.Sub_Tick", "by_name", "Loops"},
		{"NANOFLOW", "Loops.NF_Client", "MICROFLOW", "Loops.Sub_Tick", "by_name", "Loops"},
	}
	if n != len(want) || len(res.Rows) != len(want) {
		t.Fatalf("emitted %d, refs = %v; want %v", n, res.Rows, want)
	}
	for i, w := range want {
		for j := range w {
			if res.Rows[i][j] != w[j] {
				t.Errorf("row %d = %v, want %v", i, res.Rows[i], w)
				break
			}
		}
	}
}
