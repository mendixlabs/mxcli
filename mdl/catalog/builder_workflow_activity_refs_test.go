// SPDX-License-Identifier: Apache-2.0

package catalog

import "testing"

// A workflow activity is a member of its workflow, not a document: the edge a
// notify makes must not list it as an asset in graph_god_nodes, as an
// ATTRIBUTE's does not. The microflow's out-degree still counts it.
func TestWorkflowActivityRefsStayOffTheGodNodeAssetList(t *testing.T) {
	cat, err := New()
	if err != nil {
		t.Fatalf("catalog.New: %v", err)
	}
	defer cat.Close()
	if _, err := cat.CatalogDB().Exec(
		`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ModuleName, ProjectId, SnapshotId)
		 VALUES ('MICROFLOW', '', 'M.ACT_Paid', ?, '', 'M.WF.waitPay', ?, 'M', 'p', 's')`,
		RefObjectWorkflowActivity, RefKindNotify); err != nil {
		t.Fatalf("seed: %v", err)
	}
	var asAsset, outDeg int
	if err := cat.CatalogDB().QueryRow(`SELECT COUNT(*) FROM graph_god_nodes WHERE Asset = 'M.WF.waitPay'`).Scan(&asAsset); err != nil {
		t.Fatalf("query: %v", err)
	}
	if asAsset != 0 {
		t.Errorf("graph_god_nodes lists the activity as an asset")
	}
	if err := cat.CatalogDB().QueryRow(`SELECT OutDegree FROM graph_god_nodes WHERE Asset = 'M.ACT_Paid'`).Scan(&outDeg); err != nil {
		t.Fatalf("query: %v", err)
	}
	if outDeg != 1 {
		t.Errorf("M.ACT_Paid OutDegree = %d, want 1", outDeg)
	}
}
