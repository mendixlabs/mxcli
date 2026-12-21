// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/model"
)

// A relative OpenAPI source written inside a script names a file next to that
// script, the same rule ResolveScriptRelative applies to toolbox bitmaps.
//
// The doctype example 20-openapi-import-examples.mdl used to read the live
// Petstore spec from petstore3.swagger.io, so the nightly failed whenever that
// host refused a runner (HTTP 403 on the 11.17.0 leg). A vendored copy can
// only replace it if the script can name it relatively: the harness runs the
// script against a temporary copy of the project, so a path relative to the
// .mpr file names nothing.

// writeSpec writes the minimal fixture to dir/rel and returns dir.
func writeSpec(t *testing.T, dir, rel string) string {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(minimalOpenAPISpec), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDescribeContractFromOpenAPI_RelativePathResolvesNextToScript(t *testing.T) {
	scriptDir := writeSpec(t, t.TempDir(), "specs/pets.json")
	mprDir := t.TempDir() // holds no spec: the .mpr-relative reading names nothing

	ctx, buf := newMockCtx(t)
	ctx.ScriptDir = scriptDir
	ctx.MprPath = filepath.Join(mprDir, "App.mpr")

	stmt := &ast.DescribeContractFromOpenAPIStmt{SpecPath: "specs/pets.json"}
	assertNoError(t, describeContractFromOpenAPI(ctx, stmt))
	assertContainsStr(t, buf.String(), "listPets")
}

func TestCreateRestClientFromSpec_RelativePathResolvesNextToScript(t *testing.T) {
	scriptDir := writeSpec(t, t.TempDir(), "specs/pets.json")

	mod := mkModule("PetModule")
	var created *model.ConsumedRestService
	mb := newOpenAPIMockBackend()
	mb.ListModulesFunc = func() ([]*model.Module, error) { return []*model.Module{mod}, nil }
	mb.CreateConsumedRestServiceFunc = func(svc *model.ConsumedRestService) error {
		created = svc
		return nil
	}

	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(mkHierarchy(mod)))
	ctx.ScriptDir = scriptDir
	ctx.MprPath = filepath.Join(t.TempDir(), "App.mpr")

	stmt := &ast.CreateRestClientStmt{
		Name:        ast.QualifiedName{Module: "PetModule", Name: "PetStoreAPI"},
		OpenApiPath: "specs/pets.json",
	}
	assertNoError(t, createRestClient(ctx, stmt))
	if created == nil || len(created.Operations) == 0 {
		t.Fatalf("expected a service with operations from the script-relative spec, got %+v", created)
	}
}

// The documented reading — relative to the .mpr file — still holds when no
// such file is next to the script, so existing scripts keep working.
func TestDescribeContractFromOpenAPI_RelativePathFallsBackToProject(t *testing.T) {
	mprDir := writeSpec(t, t.TempDir(), "specs/pets.json")

	ctx, buf := newMockCtx(t)
	ctx.ScriptDir = t.TempDir() // a script directory without the spec
	ctx.MprPath = filepath.Join(mprDir, "App.mpr")

	stmt := &ast.DescribeContractFromOpenAPIStmt{SpecPath: "specs/pets.json"}
	assertNoError(t, describeContractFromOpenAPI(ctx, stmt))
	assertContainsStr(t, buf.String(), "listPets")
}
