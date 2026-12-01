// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// ako/mxcli#2674 (defect 2): "`check --references` doesn't know about entities
// that `create external entities from …` will create, so a script that
// imports and then uses an entity fails without `--no-check`." Measured on
// main: exec refused the script with "microflow 'R3.ACT_Seasons' has
// reference errors: - entity not found: R3.Season (referenced by retrieve)".
const contract2674 = `<?xml version="1.0" encoding="utf-8"?>
<edmx:Edmx Version="4.0" xmlns:edmx="http://docs.oasis-open.org/odata/ns/edmx">
  <edmx:DataServices>
    <Schema Namespace="F1" xmlns="http://docs.oasis-open.org/odata/ns/edm">
      <EntityType Name="Season">
        <Key><PropertyRef Name="Id"/></Key>
        <Property Name="Id" Type="Edm.Int64" Nullable="false"/>
        <Property Name="Year" Type="Edm.Int32"/>
      </EntityType>
      <EntityType Name="Driver">
        <Key><PropertyRef Name="Id"/></Key>
        <Property Name="Id" Type="Edm.Int64" Nullable="false"/>
      </EntityType>
      <EntityContainer Name="Container">
        <EntitySet Name="Seasons" EntityType="F1.Season"/>
        <EntitySet Name="Drivers" EntityType="F1.Driver"/>
      </EntityContainer>
    </Schema>
  </edmx:DataServices>
</edmx:Edmx>`

const useSeason2674 = `
create microflow R3.ACT_Seasons () returns integer begin
  retrieve $S from R3.Season;
  $n = count($S);
  return $n;
end;`

// ctx2674 is a project holding module R3 and, when cached is set, a consumed
// service R3.Stored whose cached contract is contract2674. The contract file
// sits at contracts/live.xml next to the .mpr.
func ctx2674(t *testing.T, cached bool) *ExecContext {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "contracts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "contracts", "live.xml"), []byte(contract2674), 0o644); err != nil {
		t.Fatal(err)
	}
	mod := mkModule("R3")
	h := mkHierarchy(mod)
	var services []*model.ConsumedODataService
	if cached {
		svc := &model.ConsumedODataService{BaseElement: model.BaseElement{ID: nextID("cos")}, ContainerID: mod.ID,
			Name: "Stored", MetadataUrl: "http://localhost/$metadata", ODataVersion: "4.0", Metadata: contract2674}
		withContainer(h, svc.ContainerID, mod.ID)
		services = append(services, svc)
	}
	dm := &domainmodel.DomainModel{}
	dm.ID = nextID("dm")
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListConsumedODataServicesFunc: func() ([]*model.ConsumedODataService, error) {
			return services, nil
		},
		GetDomainModelFunc:   func(model.ID) (*domainmodel.DomainModel, error) { return dm, nil },
		ListDomainModelsFunc: func() ([]*domainmodel.DomainModel, error) { return []*domainmodel.DomainModel{dm}, nil },
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h), withMprPath(filepath.Join(dir, "App.mpr")))
	return ctx
}

func validate2674(t *testing.T, ctx *ExecContext, src string) string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	var msgs []string
	for _, e := range validateProgram(ctx, prog) {
		msgs = append(msgs, e.Error())
	}
	return strings.Join(msgs, "\n")
}

// The client is created earlier in the same script: its MetadataUrl contract,
// resolved against the project directory as exec resolves it, names the
// entities the import will create.
func TestCheckKnowsBulkImportEntities_ClientInScript_2674(t *testing.T) {
	ctx := ctx2674(t, false)
	got := validate2674(t, ctx, `
create or modify consumed odata service R3.Client (ODataVersion: OData4, MetadataUrl: './contracts/live.xml');
create or modify external entities from R3.Client into R3 entities (Season);`+useSeason2674)
	if got != "" {
		t.Fatalf("want no reference errors, got:\n%s", got)
	}
}

// The client already exists in the project: its cached contract is read.
func TestCheckKnowsBulkImportEntities_StoredClient_2674(t *testing.T) {
	ctx := ctx2674(t, true)
	got := validate2674(t, ctx, `
create or modify external entities from R3.Stored;`+useSeason2674)
	if got != "" {
		t.Fatalf("want no reference errors, got:\n%s", got)
	}
}

// Control: the ENTITIES filter leaves Season out, so it stays not found.
func TestCheckKnowsBulkImportEntities_FilterRespected_2674(t *testing.T) {
	ctx := ctx2674(t, true)
	got := validate2674(t, ctx, `
create or modify external entities from R3.Stored entities (Driver);`+useSeason2674)
	if !strings.Contains(got, "entity not found: R3.Season") {
		t.Fatalf("want entity not found: R3.Season, got:\n%s", got)
	}
}

// Control: INTO places the entities in the target module, not the service's.
func TestCheckKnowsBulkImportEntities_IntoRespected_2674(t *testing.T) {
	ctx := ctx2674(t, true)
	got := validate2674(t, ctx, `
create module Other;
create or modify external entities from R3.Stored into Other;`+useSeason2674)
	if !strings.Contains(got, "entity not found: R3.Season") {
		t.Fatalf("want entity not found: R3.Season, got:\n%s", got)
	}
}

// A contract the check cannot read registers nothing: the reference stays an
// error (the check cannot vouch for an entity it has not seen), and says why.
func TestCheckKnowsBulkImportEntities_UnreadableContract_2674(t *testing.T) {
	ctx := ctx2674(t, false)
	got := validate2674(t, ctx, `
create or modify consumed odata service R3.Client (ODataVersion: OData4, MetadataUrl: './contracts/missing.xml');
create or modify external entities from R3.Client into R3;`+useSeason2674)
	if !strings.Contains(got, "entity not found: R3.Season") || !strings.Contains(got, "could not read the contract") {
		t.Fatalf("want entity not found with the unreadable-contract reason, got:\n%s", got)
	}
}
