// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

func TestModuleMicroflowCounts_OnlyMicroflows(t *testing.T) {
	cat, err := catalog.New()
	if err != nil {
		t.Fatalf("failed to create catalog: %v", err)
	}
	defer cat.Close()

	db := cat.CatalogDB()
	rows := []struct{ id, name, module, kind string }{
		{"1", "A", "Sales", "MICROFLOW"},
		{"2", "B", "Sales", "MICROFLOW"},
		{"3", "C", "Sales", "NANOFLOW"},
		{"4", "D", "Sales", "RULE"},
		{"5", "E", "Stock", "NANOFLOW"},
		{"6", "F", "Stock", "MICROFLOW"},
	}
	for _, r := range rows {
		_, err := db.Exec(`INSERT INTO microflows_data (Id, Name, QualifiedName, ModuleName, MicroflowType)
			VALUES (?, ?, ?, ?, ?)`, r.id, r.name, r.module+"."+r.name, r.module, r.kind)
		if err != nil {
			t.Fatalf("seed %s: %v", r.name, err)
		}
	}

	ctx, _ := newMockCtx(t)
	ctx.Catalog = cat

	got := moduleMicroflowCounts(ctx)
	if got["Sales"] != 2 {
		t.Errorf("Sales: got %d microflows, want 2 (a nanoflow and a rule are not microflows)", got["Sales"])
	}
	if got["Stock"] != 1 {
		t.Errorf("Stock: got %d microflows, want 1", got["Stock"])
	}
}
