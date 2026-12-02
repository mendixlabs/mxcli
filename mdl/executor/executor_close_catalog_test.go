// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

// The catalog is a SQLite database that may be file-backed. An Executor that
// closed its project but left the catalog open kept .mxcli/catalog.db locked:
// the file could not be deleted on Windows, so every caller's t.TempDir cleanup
// failed ("being used by another process").
func TestExecutorClose_ClosesCatalog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.db")
	cat, err := catalog.NewFromFile(path)
	if err != nil {
		t.Fatalf("NewFromFile: %v", err)
	}

	e := New(io.Discard)
	e.catalog = cat

	if err := e.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if e.Catalog() != nil {
		t.Error("Catalog() is not nil after Close")
	}
	if _, err := cat.Query("SELECT 1"); err == nil {
		t.Error("the catalog still answers queries after Executor.Close: it was not closed")
	}
	if err := os.Remove(path); err != nil {
		t.Errorf("catalog file cannot be removed after Executor.Close: %v", err)
	}
	if err := e.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}
