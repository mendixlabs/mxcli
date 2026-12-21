// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// mendixlabs/mxcli#2176 (ako/mxcli#3140): `structure -d 2 --json` returned
// exactly the depth-1 shape (counts per module), whatever -d said, so the
// signatures the text listing shows at depth 2 and 3 were not available as
// JSON. Depth 2 and 3 now answer with one row per element.

func structureJSONCtx(t *testing.T) *ExecContext {
	t.Helper()
	const mod = model.ID("mod-sales")
	ctx, _ := newMockCtx(t)
	ctx.Catalog = pageWidgetsCatalog(t) // module Sales, pages Home and Order_Overview
	ctx.Catalog.SetBuilt(true)
	ctx.Format = FormatJSON
	ctx.Backend = &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) {
			return []*model.Module{{BaseElement: model.BaseElement{ID: mod}, Name: "Sales"}}, nil
		},
		ListDomainModelsFunc: func() ([]*domainmodel.DomainModel, error) {
			return []*domainmodel.DomainModel{{
				ContainerID: mod,
				Entities: []*domainmodel.Entity{
					{BaseElement: model.BaseElement{ID: "e-order"}, Name: "Order", Attributes: []*domainmodel.Attribute{{Name: "Number"}}},
					{BaseElement: model.BaseElement{ID: "e-cust"}, Name: "Customer"},
				},
				Associations: []*domainmodel.Association{{Name: "Order_Customer", ParentID: "e-order", ChildID: "e-cust"}},
			}}, nil
		},
		ListMicroflowsFunc: func() ([]*microflows.Microflow, error) {
			return []*microflows.Microflow{{ContainerID: mod, Name: "ACT_Create"}}, nil
		},
	}
	return ctx
}

func runStructureJSON(t *testing.T, depth int) []map[string]any {
	t.Helper()
	ctx := structureJSONCtx(t)
	buf := ctx.Output.(interface{ String() string })
	if err := execShowStructure(ctx, &ast.ShowStmt{Depth: depth}); err != nil {
		t.Fatalf("show structure depth %d: %v", depth, err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(buf.String()), &rows); err != nil {
		t.Fatalf("depth %d: output is not a JSON array: %v\n%s", depth, err, buf.String())
	}
	return rows
}

func findStructureRow(rows []map[string]any, kind, name string) map[string]any {
	for _, r := range rows {
		if r["Kind"] == kind && r["Name"] == name {
			return r
		}
	}
	return nil
}

func TestStructureJSONDepth2HasElements_Issue3140(t *testing.T) {
	rows := runStructureJSON(t, 2)
	want := map[string]any{
		"Module": "Sales", "Folder": "", "Kind": "Entity", "Name": "Sales.Order",
		"Detail": "[Number]", "Associations": "→ Customer (1)",
	}
	if got := findStructureRow(rows, "Entity", "Sales.Order"); !reflect.DeepEqual(got, want) {
		t.Errorf("entity row:\n got %v\nwant %v\nall rows: %v", got, want, rows)
	}
	if got := findStructureRow(rows, "Microflow", "Sales.ACT_Create"); got == nil {
		t.Errorf("no microflow row; rows: %v", rows)
	}
	page := findStructureRow(rows, "Page", "Sales.Order_Overview")
	if page == nil || page["Detail"] != "[DataView<Customer>, Datagrid<Order>]" {
		t.Errorf("page row = %v; rows: %v", page, rows)
	}
}

// Depth 3 is the depth-2 listing with types; it must not fall back to counts.
func TestStructureJSONDepth3HasElements_Issue3140(t *testing.T) {
	rows := runStructureJSON(t, 3)
	if got := findStructureRow(rows, "Entity", "Sales.Order"); got == nil {
		t.Errorf("no entity row at depth 3; rows: %v", rows)
	}
}

// CONTROL: depth 1 keeps its documented shape, one row of counts per module.
func TestStructureJSONDepth1StillCounts_Issue3140(t *testing.T) {
	rows := runStructureJSON(t, 1)
	if len(rows) != 1 || rows[0]["Module"] != "Sales" || rows[0]["Pages"] != float64(2) {
		t.Errorf("depth 1 rows = %v, want one Sales row with Pages 2", rows)
	}
}
