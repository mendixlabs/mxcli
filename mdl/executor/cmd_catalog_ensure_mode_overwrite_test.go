// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// A context that asks for a catalog more than once must not strand the one it
// loaded from the cache file on the first call: ensureCatalogMode used to load
// the file again and overwrite ctx.Catalog, so the first handle was never closed
// and the file stayed locked (not removable on Windows).
func TestEnsureCatalogMode_RepeatedUseKeepsOneCatalogHandle(t *testing.T) {
	for _, mode := range []string{"fast", "full", "source"} {
		t.Run(mode, func(t *testing.T) {
			exec, cachePath := connectedFixtureWithCache(t)
			ctx := exec.newExecContext(t.Context())
			for i := 0; i < 3; i++ {
				if err := ensureCatalogMode(ctx, mode); err != nil {
					t.Fatalf("ensureCatalogMode #%d: %v", i+1, err)
				}
			}
			if ctx.Catalog == nil {
				t.Fatal("fixture: no catalog was loaded")
			}
			ctx.Catalog.Close()
			ctx.Catalog = nil
			requireCatalogFileRemovable(t, exec, cachePath)
		})
	}
}
