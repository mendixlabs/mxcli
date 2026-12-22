// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// On Mendix 11.18 an app module stores every element API, whatever a statement
// says (ako/mxcli#3222): the writer rewrites an ExportLevel Hidden to API in a
// unit of an app module. `alter association … set export level hidden` then
// failed its read-back (#792's backstop) with "change not persisted — storage
// holds "API" where the statement set "Hidden"", which turned the nightly's
// Mendix 11.18.0 leg red on doctype-tests/domain-model-export-levels.mdl. The
// statement must ask for what the project stores, as the entity and
// enumeration alters do, and the backstop must keep catching a dropped write.
//
// The mock plays the writer: on 11.18 in an app module it stores API for a
// Hidden association, as modelsdk/mpr writer_app_module_export_level.go does.
func TestAlterAssociation_ExportLevelHiddenIn1118AppModule(t *testing.T) {
	for _, tc := range []struct {
		name         string
		minor        int
		moduleLevel  string // module settings ExportLevel: Source = app, Protected = add-on
		wantInStored string
	}{
		{"app module on 11.18", 18, "Source", "API"},
		{"add-on module on 11.18", 18, "Protected", "Hidden"},
		{"app module on 11.17", 17, "Source", "Hidden"},
	} {
		for _, cross := range []bool{false, true} {
			kind := "same-module"
			if cross {
				kind = "cross-module"
			}
			t.Run(tc.name+"/"+kind, func(t *testing.T) {
				ctx := storeLikeAssocFixture(t, cross, true)
				mb := ctx.Backend.(*mock.MockBackend)
				appModuleOn1118 := tc.minor >= 18 && tc.moduleLevel == "Source"
				var stored *domainmodel.DomainModel
				persist := mb.UpdateDomainModelFunc
				mb.UpdateDomainModelFunc = func(dm *domainmodel.DomainModel) error {
					if appModuleOn1118 {
						for _, a := range dm.Associations {
							if a.ExportLevel == "Hidden" {
								a.ExportLevel = "API"
							}
						}
						for _, ca := range dm.CrossAssociations {
							if ca.ExportLevel == "Hidden" {
								ca.ExportLevel = "API"
							}
						}
					}
					stored = copyDomainModelForTest(dm)
					return persist(dm)
				}
				mb.ProjectVersionFunc = func() *types.ProjectVersion {
					return &types.ProjectVersion{MajorVersion: 11, MinorVersion: tc.minor}
				}
				mb.GetModuleSettingsFunc = func(id model.ID) (*types.ModuleSettings, error) {
					return &types.ModuleSettings{ContainerID: id, ExportLevel: tc.moduleLevel, ProtectedModuleType: "AddOn"}, nil
				}

				err := execAlterAssociation(ctx, &ast.AlterAssociationStmt{
					Name:        ast.QualifiedName{Module: "M", Name: "Child_Parent"},
					Operation:   ast.AlterAssociationSetExportLevel,
					ExportLevel: "Hidden",
				})
				assertNoError(t, err)

				got := ""
				if cross {
					got = stored.CrossAssociations[0].ExportLevel
				} else {
					got = stored.Associations[0].ExportLevel
				}
				if got != tc.wantInStored {
					t.Errorf("stored export level %q, want %q", got, tc.wantInStored)
				}
			})
		}
	}
}

// The backstop still refuses a write that did not land in an 11.18 app module:
// asking for what the writer stores must not make it accept anything.
func TestAlterAssociation_ExportLevelIn1118AppModuleStillVerified(t *testing.T) {
	ctx := storeLikeAssocFixture(t, false, false) // the backend drops every write
	mb := ctx.Backend.(*mock.MockBackend)
	mb.ProjectVersionFunc = func() *types.ProjectVersion {
		return &types.ProjectVersion{MajorVersion: 11, MinorVersion: 18}
	}
	mb.GetModuleSettingsFunc = func(id model.ID) (*types.ModuleSettings, error) {
		return &types.ModuleSettings{ContainerID: id, ExportLevel: "Source"}, nil
	}
	err := execAlterAssociation(ctx, &ast.AlterAssociationStmt{
		Name:        ast.QualifiedName{Module: "M", Name: "Child_Parent"},
		Operation:   ast.AlterAssociationSetExportLevel,
		ExportLevel: "Hidden",
	})
	assertError(t, err)
}
