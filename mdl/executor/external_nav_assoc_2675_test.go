// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// ako/mxcli#2675: "`create external entities from C into M entities (A, B)`
// creates an association for every navigation property between imported
// entities. … A navigation property named like an entity yields an
// association with that name. For example `Race.season` next to the entity
// `Season` gives the association `M.season`. Mendix refuses this (CE0065)", and
// "the next run of the import creates `M.season` again".
//
// Measured with mx check 11.14.0: the import gave CE0065 "Duplicate name
// 'Season' in module 'F1'". An association the user made between the two
// external entities in its place is CE6597 "A local association between two
// external entities is not allowed", and the next import added `season` beside
// it.
const raceContract2675 = `<?xml version="1.0" encoding="utf-8"?>
<edmx:Edmx Version="4.0" xmlns:edmx="http://docs.oasis-open.org/odata/ns/edmx">
  <edmx:DataServices>
    <Schema Namespace="F1" xmlns="http://docs.oasis-open.org/odata/ns/edm">
      <EntityType Name="Race">
        <Key><PropertyRef Name="Id"/></Key>
        <Property Name="Id" Type="Edm.Int64" Nullable="false"/>
        <NavigationProperty Name="season" Type="F1.Season"/>
      </EntityType>
      <EntityType Name="Season">
        <Key><PropertyRef Name="Id"/></Key>
        <Property Name="Id" Type="Edm.Int64" Nullable="false"/>
      </EntityType>
      <EntityContainer Name="Container">
        <EntitySet Name="Races" EntityType="F1.Race"/>
        <EntitySet Name="Seasons" EntityType="F1.Season"/>
      </EntityContainer>
    </Schema>
  </edmx:DataServices>
</edmx:Edmx>`

type navImport2675 struct {
	dm      *domainmodel.DomainModel
	created []*domainmodel.Association
	updates int
	out     string
}

// run2675 imports raceContract2675 into module F1, over whatever dm holds.
func run2675(t *testing.T, r *navImport2675) {
	t.Helper()
	mod := mkModule("F1")
	svc := &model.ConsumedODataService{BaseElement: model.BaseElement{ID: nextID("cos")}, ContainerID: mod.ID,
		Name: "Client", MetadataUrl: "http://localhost/$metadata", ODataVersion: "4.0", Metadata: raceContract2675}
	h := mkHierarchy(mod)
	withContainer(h, svc.ContainerID, mod.ID)
	if r.dm == nil {
		r.dm = &domainmodel.DomainModel{}
		r.dm.ID = nextID("dm")
	}
	r.created = nil
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListConsumedODataServicesFunc: func() ([]*model.ConsumedODataService, error) {
			return []*model.ConsumedODataService{svc}, nil
		},
		GetDomainModelFunc: func(model.ID) (*domainmodel.DomainModel, error) { return r.dm, nil },
		CreateEntityFunc: func(_ model.ID, e *domainmodel.Entity) error {
			r.dm.Entities = append(r.dm.Entities, e)
			return nil
		},
		UpdateEntityFunc: func(model.ID, *domainmodel.Entity) error { return nil },
		CreateAssociationFunc: func(_ model.ID, a *domainmodel.Association) error {
			r.created = append(r.created, a)
			r.dm.Associations = append(r.dm.Associations, a)
			return nil
		},
		UpdateDomainModelFunc: func(*domainmodel.DomainModel) error { r.updates++; return nil },
		ProjectVersionFunc: func() *types.ProjectVersion {
			return &types.ProjectVersion{MajorVersion: 11, MinorVersion: 14, ProductVersion: "11.14.0"}
		},
	}
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))
	assertNoError(t, createExternalEntities(ctx, &ast.CreateExternalEntitiesStmt{
		ServiceRef:     ast.QualifiedName{Module: "F1", Name: "Client"},
		TargetModule:   "F1",
		CreateOrModify: true,
	}))
	r.out = buf.String()
}

func entityID2675(t *testing.T, dm *domainmodel.DomainModel, name string) model.ID {
	t.Helper()
	for _, e := range dm.Entities {
		if e.Name == name {
			return e.ID
		}
	}
	t.Fatalf("entity %s not imported", name)
	return ""
}

// Mendix compares names in a module without regard to case.
func TestUniqueAssocNameIgnoresCase_2675(t *testing.T) {
	dm := &domainmodel.DomainModel{Entities: []*domainmodel.Entity{{Name: "Race"}, {Name: "Season"}}}
	if got := uniqueAssocName("season", "Race", dm, map[assocKey]bool{}); got != "Race_season" {
		t.Errorf("nav season beside entity Season = %q, want Race_season (CE0065)", got)
	}
	taken := map[assocKey]bool{{parent: "Driver", name: "Race_Season"}: true}
	if got := uniqueAssocName("season", "Race", dm, taken); got != "Race_season_2" {
		t.Errorf("with Race_Season taken = %q, want Race_season_2", got)
	}
}

func TestImportNamesNavAssociationApartFromEntity_2675(t *testing.T) {
	r := &navImport2675{}
	run2675(t, r)
	if len(r.created) != 1 || r.created[0].Name != "Race_season" {
		var names []string
		for _, a := range r.created {
			names = append(names, a.Name)
		}
		t.Fatalf("associations created = %v, want [Race_season]: `season` beside the entity Season is CE0065", names)
	}
}

// An association between the two entities with no OData mapping (made by hand
// in its place, or rebuilt from describe output) is CE6597 as it stands. The
// import maps it to the navigation property, under the name the user gave it,
// instead of adding a second association beside it.
func TestReimportAdoptsUnmappedAssociation_2675(t *testing.T) {
	r := &navImport2675{}
	run2675(t, r)
	race, season := entityID2675(t, r.dm, "Race"), entityID2675(t, r.dm, "Season")
	local := &domainmodel.Association{Name: "Race_Season", ParentID: race, ChildID: season,
		Type: domainmodel.AssociationTypeReference, Owner: domainmodel.AssociationOwnerDefault}
	local.ID = nextID("assoc")
	r.dm.Associations = []*domainmodel.Association{local}

	run2675(t, r)
	if len(r.created) != 0 {
		t.Errorf("re-import created %d association(s) (%s) beside Race_Season", len(r.created), r.created[0].Name)
	}
	if local.Name != "Race_Season" || local.Source != "Rest$ODataRemoteAssociationSource" ||
		local.RemoteParentNavigationProperty != "season" {
		t.Errorf("Race_Season = name %q source %q nav %q, want it mapped to Race.season (CE6597)",
			local.Name, local.Source, local.RemoteParentNavigationProperty)
	}
	if r.updates != 1 {
		t.Errorf("domain model written %d times, want 1", r.updates)
	}
	if !strings.Contains(r.out, "Race_Season") {
		t.Errorf("the output does not say which association was mapped:\n%s", r.out)
	}
}

// Control: an association the import mapped earlier, renamed since, is left
// alone and nothing is written.
func TestReimportKeepsRenamedMappedAssociation_2675(t *testing.T) {
	r := &navImport2675{}
	run2675(t, r)
	r.created = nil
	r.dm.Associations[0].Name = "Race_Season"
	run2675(t, r)
	if len(r.created) != 0 || r.updates != 0 {
		t.Errorf("re-import created %d association(s), wrote the domain model %d time(s); want neither", len(r.created), r.updates)
	}
}
