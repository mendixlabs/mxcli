// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// ako/mxcli#2674: `drop odata client M.Client` removed every external entity
// created from that client without saying so, skipped the reference warning
// and the access-rule reconcile `drop entity` does, and looked only in the
// client's own module — an entity imported `into` another module kept a
// RemoteServiceName naming a client that no longer exists.

type dropClientFixture struct {
	ctx        *ExecContext
	out        func() string
	deleted    *[]model.ID
	reconciled *[]string
	svcDropped *bool
	ents       map[string]*domainmodel.Entity
}

// newDropClientFixture: module Sales holds the client Sales.Client, its
// external entities Customer and Order (Order_Customer between them), a local
// Note with Note_Customer, and Supplier from another client Sales.Other. Module
// Crm holds Lead, imported from Sales.Client `into` Crm, and a local Contact
// with Contact_Lead. The catalog says microflow Crm.ACT_Leads retrieves
// Crm.Lead and page Sales.Customer_Overview shows Sales.Customer.
func newDropClientFixture(t *testing.T, withCatalog bool) *dropClientFixture {
	t.Helper()
	sales, crm := mkModule("Sales"), mkModule("Crm")
	ext := func(mod *model.Module, name, svc string) *domainmodel.Entity {
		e := mkEntity(mod.ID, name)
		e.Source = "Rest$ODataRemoteEntitySource"
		e.RemoteServiceName = svc
		return e
	}
	customer, order := ext(sales, "Customer", "Sales.Client"), ext(sales, "Order", "Sales.Client")
	supplier := ext(sales, "Supplier", "Sales.Other")
	note := mkEntity(sales.ID, "Note")
	lead := ext(crm, "Lead", "Sales.Client")
	contact := mkEntity(crm.ID, "Contact")

	salesDM := mkDomainModel(sales.ID, customer, order, note, supplier)
	salesDM.Associations = []*domainmodel.Association{
		mkAssociation(sales.ID, "Order_Customer", order.ID, customer.ID),
		mkAssociation(sales.ID, "Note_Customer", note.ID, customer.ID),
	}
	crmDM := mkDomainModel(crm.ID, lead, contact)
	crmDM.Associations = []*domainmodel.Association{mkAssociation(crm.ID, "Contact_Lead", contact.ID, lead.ID)}

	mods := []*model.Module{sales, crm}
	dms := map[model.ID]*domainmodel.DomainModel{sales.ID: salesDM, crm.ID: crmDM}
	client := &model.ConsumedODataService{ContainerID: sales.ID, Name: "Client"}
	client.ID = nextID("cos")
	other := &model.ConsumedODataService{ContainerID: sales.ID, Name: "Other"}
	other.ID = nextID("cos")

	var deleted []model.ID
	var reconciled []string
	svcDropped := false
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return mods, nil },
		ListConsumedODataServicesFunc: func() ([]*model.ConsumedODataService, error) {
			return []*model.ConsumedODataService{client, other}, nil
		},
		GetDomainModelFunc: func(id model.ID) (*domainmodel.DomainModel, error) { return dms[id], nil },
		ListDomainModelsFunc: func() ([]*domainmodel.DomainModel, error) {
			return []*domainmodel.DomainModel{salesDM, crmDM}, nil
		},
		DeleteEntityFunc: func(_ model.ID, id model.ID) error {
			deleted = append(deleted, id)
			return nil
		},
		ReconcileMemberAccessesFunc: func(_ model.ID, moduleName string) (int, error) {
			reconciled = append(reconciled, moduleName)
			return 0, nil
		},
		DeleteConsumedODataServiceFunc: func(id model.ID) error {
			if id == client.ID {
				svcDropped = true
			}
			return nil
		},
	}
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mods...)))
	if withCatalog {
		cat, err := catalog.New()
		if err != nil {
			t.Fatalf("catalog.New: %v", err)
		}
		t.Cleanup(func() { cat.Close() })
		if _, err := cat.CatalogDB().Exec(`INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ProjectId, SnapshotId) VALUES
			('MICROFLOW', '', 'Crm.ACT_Leads', 'ENTITY', '', 'Crm.Lead', 'retrieve', 'p', 's'),
			('PAGE', '', 'Sales.Customer_Overview', 'ENTITY', '', 'Sales.Customer', 'datasource', 'p', 's')`); err != nil {
			t.Fatalf("seed: %v", err)
		}
		cat.SetBuilt(true)
		ctx.Catalog = cat
	}
	return &dropClientFixture{ctx: ctx, out: buf.String, deleted: &deleted, reconciled: &reconciled, svcDropped: &svcDropped,
		ents: map[string]*domainmodel.Entity{"Customer": customer, "Order": order, "Supplier": supplier, "Note": note,
			"Lead": lead, "Contact": contact}}
}

func dropSalesClient(t *testing.T, f *dropClientFixture) string {
	t.Helper()
	assertNoError(t, dropODataClient(f.ctx, &ast.DropODataClientStmt{Name: ast.QualifiedName{Module: "Sales", Name: "Client"}}))
	if !*f.svcDropped {
		t.Fatalf("the client itself was not deleted")
	}
	return f.out()
}

func TestDropODataClient_DropsItsExternalEntitiesInEveryModule(t *testing.T) {
	f := newDropClientFixture(t, false)
	dropSalesClient(t, f)
	byID := map[model.ID]string{}
	for n, e := range f.ents {
		byID[e.ID] = n
	}
	var got []string
	for _, id := range *f.deleted {
		got = append(got, byID[id])
	}
	sort.Strings(got)
	// Lead is the entity imported `into` Crm: it was left behind, naming a
	// client that no longer exists. Note, Contact (local) and Supplier (another
	// client) are the control: they stay.
	if strings.Join(got, ",") != "Customer,Lead,Order" {
		t.Fatalf("deleted entities %v, want [Customer Lead Order]", got)
	}
}

func TestDropODataClient_ListsWhatItDropsAndWhatBreaks(t *testing.T) {
	f := newDropClientFixture(t, true)
	out := dropSalesClient(t, f)
	for _, want := range []string{
		"Dropped external entity: Sales.Customer",
		"Dropped external entity: Sales.Order",
		"Dropped external entity: Crm.Lead",
		// associations that went with the entities
		"Sales.Order_Customer", "Sales.Note_Customer", "Crm.Contact_Lead",
		// what refers to them — the dangling references the reporter hit
		"warning: Crm.Lead is referenced by 1 element(s)", "MICROFLOW Crm.ACT_Leads",
		"warning: Sales.Customer is referenced by 1 element(s)", "PAGE Sales.Customer_Overview",
		"Dropped OData client: Sales.Client",
		// a drop is not how a contract is refreshed
		"create or modify consumed odata service", "create or modify external entities",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, notWant := range []string{"Sales.Supplier", "Sales.Note:", "Crm.Contact:"} {
		if strings.Contains(out, "Dropped external entity: "+strings.TrimSuffix(notWant, ":")) {
			t.Errorf("output reports %s as dropped:\n%s", notWant, out)
		}
	}
}

func TestDropODataClient_ReconcilesEveryModuleItDroppedFrom(t *testing.T) {
	f := newDropClientFixture(t, false)
	dropSalesClient(t, f)
	seen := map[string]bool{}
	for _, m := range *f.reconciled {
		seen[m] = true
	}
	// Crm.Contact keeps a member entry for Crm.Contact_Lead (CE1613) unless Crm
	// is reconciled; Sales.Note likewise for Sales.Note_Customer.
	if !seen["Sales"] || !seen["Crm"] {
		t.Fatalf("reconciled modules %v, want Sales and Crm", *f.reconciled)
	}
}

// Control: a client with no external entities says so plainly and lists none.
func TestDropODataClient_NoEntities(t *testing.T) {
	f := newDropClientFixture(t, true)
	assertNoError(t, dropODataClient(f.ctx, &ast.DropODataClientStmt{Name: ast.QualifiedName{Module: "Sales", Name: "Other"}}))
	out := f.out()
	if strings.Contains(out, "Sales.Customer") || strings.Contains(out, "Crm.Lead") {
		t.Fatalf("dropping Sales.Other touched Sales.Client's entities:\n%s", out)
	}
	if !strings.Contains(out, "Dropped external entity: Sales.Supplier") || !strings.Contains(out, "Dropped OData client: Sales.Other") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}
