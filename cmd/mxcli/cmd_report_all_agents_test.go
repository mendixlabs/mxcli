// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `report all` runs the agents report, and leaves it off the overview of an
// app with no agent: pedapp has none.
func TestReportAllLeavesAgentsOutWithoutAgents(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the catalog of a real project")
	}
	if !contains(reportAllKinds, "agents") {
		t.Fatalf("agents is not a report all kind: %v", reportAllKinds)
	}
	work := t.TempDir()
	if err := copyTree(filepath.Join("..", "..", "testdata", "pedapp"), filepath.Join(work, "app")); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(work, "reports")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	skip := map[string]bool{"readiness": true}
	for _, k := range reportAllKinds {
		skip[k] = k != "agents" && k != "security"
	}
	if err := runReportAll(reportAllCmd, filepath.Join(work, "app", "PedApp.mpr"), out, skip, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"agents.html", "agents.json"} {
		if _, err := os.Stat(filepath.Join(out, f)); err == nil {
			t.Errorf("%s is written for an app with no agent", f)
		}
	}
	index, _ := os.ReadFile(filepath.Join(out, "index.html"))
	if strings.Contains(string(index), "agents.html") {
		t.Error("the overview links an agents page for an app with no agent")
	}
	if !strings.Contains(string(index), "security.html") {
		t.Error("the other kinds are still written")
	}
}
