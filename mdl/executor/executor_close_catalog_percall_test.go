// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/mendixlabs/mxcli/internal/testutil"
	"github.com/mendixlabs/mxcli/mdl/backend"
	modelsdkbackend "github.com/mendixlabs/mxcli/mdl/backend/modelsdk"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// A method that loads a catalog for one call through a throwaway ExecContext
// owns that catalog: nothing else holds it, so Executor.Close cannot reach it
// and the file-backed .mxcli/catalog.db stays locked (not removable on Windows).
// A catalog built fresh lives in memory and is only saved to the file, so the
// lock comes from loading the cache: a first executor writes the cache, and the
// executor under test, which shares no catalog, loads it.
func connectedFixtureWithCache(t *testing.T) (*Executor, string) {
	t.Helper()
	dst := t.TempDir()
	if err := testutil.CopyFixture(dst, "../../testdata/expr-checker"); err != nil {
		t.Fatalf("copy fixture: %v", err)
	}
	proj := filepath.Join(dst, "minimal.mpr")

	connect := func() *Executor {
		exec := New(&bytes.Buffer{})
		exec.SetQuiet(true)
		exec.SetBackendFactory(func() backend.FullBackend { return modelsdkbackend.New() })
		t.Cleanup(func() { exec.Close() })
		run(t, exec, "CONNECT LOCAL '"+visitor.QuoteString(proj)+"'")
		return exec
	}

	seed := connect()
	run(t, seed, "REFRESH CATALOG FULL SOURCE FORCE")
	if err := seed.Close(); err != nil {
		t.Fatalf("closing the executor that wrote the cache: %v", err)
	}
	return connect(), filepath.Join(dst, ".mxcli", "catalog.db")
}

func requireCatalogFileRemovable(t *testing.T, exec *Executor, cachePath string) {
	t.Helper()
	if exec.Catalog() != nil {
		t.Fatal("fixture: the executor shares a catalog, so the call's own catalog is not what is under test")
	}
	if err := exec.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("fixture: the call left no catalog file to lock, so it proves nothing: %v", err)
	}
	if err := os.Remove(cachePath); err != nil {
		t.Errorf("catalog file cannot be removed after the call and Executor.Close: %v", err)
	}
}

func TestSearchWith_ClosesTheCatalogItOpened(t *testing.T) {
	exec, cachePath := connectedFixtureWithCache(t)
	if _, err := exec.SearchWith("Module", "names", SearchOptions{}); err != nil {
		t.Fatalf("SearchWith: %v", err)
	}
	requireCatalogFileRemovable(t, exec, cachePath)
}

func TestSearchReport_ClosesTheCatalogItOpened(t *testing.T) {
	exec, cachePath := connectedFixtureWithCache(t)
	if _, err := exec.SearchReport("Module", "names", SearchOptions{}); err != nil {
		t.Fatalf("SearchReport: %v", err)
	}
	requireCatalogFileRemovable(t, exec, cachePath)
}

func TestModuleOverview_ClosesTheCatalogItOpened(t *testing.T) {
	exec, cachePath := connectedFixtureWithCache(t)
	if err := exec.ModuleOverview(); err != nil {
		t.Fatalf("ModuleOverview: %v", err)
	}
	requireCatalogFileRemovable(t, exec, cachePath)
}
