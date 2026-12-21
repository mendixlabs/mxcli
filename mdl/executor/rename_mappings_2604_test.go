// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// RENAME had no form for an export mapping, an import mapping or a JSON
// structure, though MOVE had all three (ako/mxcli#2604, upstream
// mendixlabs/mxcli#1955). Each is a top-level document referenced by
// qualified name — a mapping activity names its mapping, a mapping names its
// JSON structure — so the same document rename plus reference sweep applies.
func TestRename_MappingsAndJsonStructures_2604(t *testing.T) {
	mod := mkModule("Api")
	imp := &model.ImportMapping{ContainerID: mod.ID, Name: "IMM_Old"}
	imp.ID = "imm-1"
	exp := &model.ExportMapping{ContainerID: mod.ID, Name: "EMP_Run"}
	exp.ID = "exm-1"
	js := &types.JsonStructure{ContainerID: mod.ID, Name: "JS_Old"}
	js.ID = "js-1"

	cases := []struct {
		objectType, oldName, newName string
		id                           model.ID
		label                        string
	}{
		{"importmapping", "IMM_Old", "IMM_New", imp.ID, "import mapping"},
		{"exportmapping", "EMP_Run", "EXM_Run", exp.ID, "export mapping"},
		{"jsonstructure", "JS_Old", "JS_New", js.ID, "JSON structure"},
	}
	for _, tc := range cases {
		t.Run(tc.objectType, func(t *testing.T) {
			var renamedID model.ID
			var sweptOld, sweptNew string
			mb := &mock.MockBackend{
				IsConnectedFunc:        func() bool { return true },
				ListModulesFunc:        func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
				ListFoldersFunc:        func() ([]*types.FolderInfo, error) { return nil, nil },
				ListImportMappingsFunc: func() ([]*model.ImportMapping, error) { return []*model.ImportMapping{imp}, nil },
				ListExportMappingsFunc: func() ([]*model.ExportMapping, error) { return []*model.ExportMapping{exp}, nil },
				ListJsonStructuresFunc: func() ([]*types.JsonStructure, error) { return []*types.JsonStructure{js}, nil },
				RenameDocumentFunc: func(id model.ID, old, new string) error {
					if old != tc.oldName || new != tc.newName {
						t.Errorf("RenameDocument(%q, %q, %q), want (%q, %q, %q)", id, old, new, tc.id, tc.oldName, tc.newName)
					}
					renamedID = id
					return nil
				},
				RenameReferencesFunc: func(old, new string, dryRun bool) ([]types.RenameHit, error) {
					sweptOld, sweptNew = old, new
					return []types.RenameHit{{UnitID: "mf", Name: "ACT_Run", Count: 1}}, nil
				},
			}
			h := mkHierarchy(mod)
			ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))
			assertNoError(t, execRename(ctx, &ast.RenameStmt{
				ObjectType: tc.objectType,
				Name:       ast.QualifiedName{Module: "Api", Name: tc.oldName},
				NewName:    tc.newName,
			}))
			if renamedID != tc.id {
				t.Errorf("renamed unit %q, want %q", renamedID, tc.id)
			}
			if sweptOld != "Api."+tc.oldName || sweptNew != "Api."+tc.newName {
				t.Errorf("reference sweep %q -> %q, want Api.%s -> Api.%s", sweptOld, sweptNew, tc.oldName, tc.newName)
			}
			assertContainsStr(t, buf.String(), "Renamed "+tc.label)
			assertContainsStr(t, buf.String(), "Updated 1 reference(s)")
		})
	}
}

// A rename onto a name another document of the same kind already has must be
// refused before anything is written.
func TestRename_ExportMapping_Collision_2604(t *testing.T) {
	mod := mkModule("Api")
	a := &model.ExportMapping{ContainerID: mod.ID, Name: "EMP_Run"}
	a.ID = "a"
	b := &model.ExportMapping{ContainerID: mod.ID, Name: "EXM_Run"}
	b.ID = "b"
	mb := &mock.MockBackend{
		IsConnectedFunc:        func() bool { return true },
		ListModulesFunc:        func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListFoldersFunc:        func() ([]*types.FolderInfo, error) { return nil, nil },
		ListExportMappingsFunc: func() ([]*model.ExportMapping, error) { return []*model.ExportMapping{a, b}, nil },
		RenameDocumentFunc: func(model.ID, string, string) error {
			t.Error("RenameDocument called despite a name collision")
			return nil
		},
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
	err := execRename(ctx, &ast.RenameStmt{
		ObjectType: "exportmapping",
		Name:       ast.QualifiedName{Module: "Api", Name: "EMP_Run"},
		NewName:    "EXM_Run",
	})
	assertError(t, err)
	assertContainsStr(t, err.Error(), "already exists")
}
