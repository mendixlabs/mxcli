// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// A context that searches more than once must not strand the catalog it loaded
// from the cache file on the first search: the second search used to load the
// file again and overwrite ctx.Catalog, so the first handle was never closed
// and the file stayed locked (not removable on Windows).
func TestEnsureSearchCatalog_RepeatedUseKeepsOneCatalogHandle(t *testing.T) {
	exec, cachePath := connectedFixtureWithCache(t)
	ctx := exec.newExecContext(t.Context())
	for i := 0; i < 3; i++ {
		if _, err := ensureSearchCatalog(ctx, SearchOptions{}); err != nil {
			t.Fatalf("ensureSearchCatalog #%d: %v", i+1, err)
		}
	}
	if ctx.Catalog == nil {
		t.Fatal("fixture: no catalog was loaded")
	}
	ctx.Catalog.Close()
	ctx.Catalog = nil
	requireCatalogFileRemovable(t, exec, cachePath)
}
