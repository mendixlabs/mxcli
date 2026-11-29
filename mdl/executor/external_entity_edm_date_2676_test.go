// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// ako/mxcli#2676: "`create external entities from …` imports an `Edm.Date`
// property as a **localized** DateTime. Mendix allows an `Edm.Date` attribute
// only unlocalized, so the build fails: CE4598 Cannot localize this attribute."
// Measured on mx check 11.14.0: "Cannot localize this attribute. The remote
// type of this attribute is 'Edm.Date', which does not support Localize."
// Edm.DateTimeOffset stays localized, as Studio Pro imports it.
const clientContract2676 = `<?xml version="1.0" encoding="utf-8"?>
<edmx:Edmx Version="4.0" xmlns:edmx="http://docs.oasis-open.org/odata/ns/edmx">
  <edmx:DataServices>
    <Schema Namespace="Crm" xmlns="http://docs.oasis-open.org/odata/ns/edm">
      <EntityType Name="Client">
        <Key><PropertyRef Name="Id"/></Key>
        <Property Name="Id" Type="Edm.Int64" Nullable="false"/>
        <Property Name="dateOfBirth" Type="Edm.Date"/>
        <Property Name="lastSeen" Type="Edm.DateTimeOffset"/>
      </EntityType>
      <EntityContainer Name="Container"><EntitySet Name="Clients" EntityType="Crm.Client"/></EntityContainer>
    </Schema>
  </edmx:DataServices>
</edmx:Edmx>`

type import2676 struct {
	created map[string]*domainmodel.Entity
	updated map[string]*domainmodel.Entity
}

func backend2676(t *testing.T, existing []*domainmodel.Entity) (*ExecContext, import2676) {
	t.Helper()
	mod := mkModule("M")
	svc := &model.ConsumedODataService{BaseElement: model.BaseElement{ID: nextID("cos")}, ContainerID: mod.ID,
		Name: "Crm", MetadataUrl: "http://localhost/$metadata", ODataVersion: "4.0", Metadata: clientContract2676}
	h := mkHierarchy(mod)
	withContainer(h, svc.ContainerID, mod.ID)
	dm := &domainmodel.DomainModel{Entities: existing}
	dm.ID = nextID("dm")
	r := import2676{created: map[string]*domainmodel.Entity{}, updated: map[string]*domainmodel.Entity{}}
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListConsumedODataServicesFunc: func() ([]*model.ConsumedODataService, error) {
			return []*model.ConsumedODataService{svc}, nil
		},
		GetDomainModelFunc: func(model.ID) (*domainmodel.DomainModel, error) { return dm, nil },
		CreateEntityFunc: func(_ model.ID, e *domainmodel.Entity) error {
			r.created[e.Name] = e
			dm.Entities = append(dm.Entities, e)
			return nil
		},
		UpdateEntityFunc: func(_ model.ID, e *domainmodel.Entity) error { r.updated[e.Name] = e; return nil },
		ProjectVersionFunc: func() *types.ProjectVersion {
			return &types.ProjectVersion{MajorVersion: 11, MinorVersion: 14, ProductVersion: "11.14.0"}
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
	return ctx, r
}

// assertDateLocalize2676 checks dateOfBirth (Edm.Date) is not localized and
// lastSeen (Edm.DateTimeOffset) still is.
func assertDateLocalize2676(t *testing.T, e *domainmodel.Entity) {
	t.Helper()
	if e == nil {
		t.Fatal("entity not written")
	}
	want := map[string]bool{"dateOfBirth": false, "lastSeen": true}
	for _, a := range e.Attributes {
		w, ok := want[a.Name]
		if !ok {
			continue
		}
		delete(want, a.Name)
		dt, isDT := a.Type.(*domainmodel.DateTimeAttributeType)
		if !isDT {
			t.Errorf("%s: type %T, want DateTime", a.Name, a.Type)
			continue
		}
		if dt.LocalizeDate != w {
			t.Errorf("%s (%s): LocalizeDate = %v, want %v — CE4598 Cannot localize this attribute",
				a.Name, a.RemoteType, dt.LocalizeDate, w)
		}
	}
	if len(want) != 0 {
		t.Errorf("attributes missing: %v", want)
	}
}

func TestBulkImportEdmDateNotLocalized_2676(t *testing.T) {
	ctx, r := backend2676(t, nil)
	stmt := &ast.CreateExternalEntitiesStmt{
		ServiceRef:     ast.QualifiedName{Module: "M", Name: "Crm"},
		TargetModule:   "M",
		CreateOrModify: true,
	}
	assertNoError(t, createExternalEntities(ctx, stmt))
	assertDateLocalize2676(t, r.created["Client"])
}

func runSingle2676(t *testing.T, existing []*domainmodel.Entity) import2676 {
	t.Helper()
	ctx, r := backend2676(t, existing)
	prog, errs := visitor.Build(`create or modify external entity M.Client from consumed odata service M.Crm (EntitySet: 'Clients') (
  ClientId: Long,
  dateOfBirth: DateTime,
  lastSeen: DateTime
);`)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	assertNoError(t, execCreateExternalEntity(ctx, prog.Statements[0].(*ast.CreateExternalEntityStmt)))
	return r
}

func TestSingleExternalEntityEdmDateNotLocalized_2676(t *testing.T) {
	assertDateLocalize2676(t, runSingle2676(t, nil).created["Client"])
}

// An entity imported by an earlier build holds dateOfBirth localized. A rewrite
// that does not state `localized` keeps a stored LocalizeDate (#1373), which
// would keep the CE4598 an import put there: the remote type decides instead.
func TestSingleExternalEntityRewriteRepairsEdmDate_2676(t *testing.T) {
	stored := &domainmodel.Entity{
		Name:              "Client",
		Source:            "Rest$ODataRemoteEntitySource",
		RemoteServiceName: "M.Crm",
		RemoteEntitySet:   "Clients",
		RemoteEntityName:  "Client",
		Attributes: []*domainmodel.Attribute{
			{Name: "ClientId", Type: &domainmodel.LongAttributeType{}, RemoteName: "Id", RemoteType: "Edm.Int64"},
			{Name: "dateOfBirth", Type: &domainmodel.DateTimeAttributeType{LocalizeDate: true}, RemoteName: "dateOfBirth", RemoteType: "Edm.Date"},
			{Name: "lastSeen", Type: &domainmodel.DateTimeAttributeType{LocalizeDate: true}, RemoteName: "lastSeen", RemoteType: "Edm.DateTimeOffset"},
		},
	}
	stored.ID = nextID("ent")
	for _, a := range stored.Attributes {
		a.ID = nextID("attr")
	}
	assertDateLocalize2676(t, runSingle2676(t, []*domainmodel.Entity{stored}).updated["Client"])
}
