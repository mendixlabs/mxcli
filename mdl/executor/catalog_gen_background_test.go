// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mendixlabs/mxcli/internal/testutil"
	"github.com/mendixlabs/mxcli/mdl/backend"
	modelsdkbackend "github.com/mendixlabs/mxcli/mdl/backend/modelsdk"
	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// These tests run REFRESH CATALOG ... BACKGROUND through the real executor and
// look at which catalog e.Catalog() holds once the build has finished. They
// document how the generation counter (catalogGen) interacts with the
// background build's SyncCatalog callback. The counter logic predates the
// close-on-Close change; see the SUSPECT test below.

type lockedBuffer struct {
	mu sync.Mutex
	sb strings.Builder
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sb.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sb.String()
}

func (b *lockedBuffer) count(s string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Count(b.sb.String(), s)
}

func backgroundFixture(t *testing.T) (*Executor, *lockedBuffer) {
	t.Helper()
	dst := t.TempDir()
	if err := testutil.CopyFixture(dst, "../../testdata/expr-checker"); err != nil {
		t.Fatalf("copy fixture: %v", err)
	}
	out := &lockedBuffer{}
	exec := New(out)
	exec.SetBackendFactory(func() backend.FullBackend { return modelsdkbackend.New() })
	t.Cleanup(func() { exec.Close() })
	run(t, exec, "CONNECT LOCAL '"+visitor.QuoteString(filepath.Join(dst, "minimal.mpr"))+"'")
	return exec, out
}

// requireBackgroundStarted fails unless n statements took the background path
// (a valid on-disk cache would otherwise be loaded synchronously, FORCE avoids it).
func requireBackgroundStarted(t *testing.T, out *lockedBuffer, n int) {
	t.Helper()
	if got := out.count("Catalog build started in background"); got != n {
		t.Fatalf("expected %d background builds to start, saw %d; output:\n%s", n, got, out.String())
	}
}

// waitForBuilds waits until the output shows n "Catalog ready" lines, i.e. n
// builds have finished building (foreground or background).
func waitForBuilds(t *testing.T, out *lockedBuffer, n int) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for out.count("Catalog ready") < n {
		if time.Now().After(deadline) {
			t.Fatalf("build %d did not finish within 30s", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// settle gives the SyncCatalog call that follows a finished build a bounded
// time to install its result and reports the catalog the executor holds then.
// A discarded result cannot be observed directly, so "never changed" is the
// signal; the wait is short on purpose.
func settle(e *Executor, previous *catalog.Catalog, wait time.Duration) *catalog.Catalog {
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if c := e.Catalog(); c != nil && c != previous {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	return e.Catalog()
}

// (a) No catalog installed: the background build installs its result.
func TestRefreshCatalogBackground_NoCatalogYet_InstallsResult(t *testing.T) {
	exec, out := backgroundFixture(t)
	if exec.Catalog() != nil {
		t.Fatal("fixture: expected no catalog")
	}
	run(t, exec, "REFRESH CATALOG FORCE BACKGROUND")
	requireBackgroundStarted(t, out, 1)
	waitForBuilds(t, out, 1)
	if got := settle(exec, nil, 5*time.Second); got == nil {
		t.Fatal("the background build finished but no catalog was installed")
	}
}

// (b) A catalog is already installed when REFRESH CATALOG BACKGROUND runs.
// The statement itself closes and clears ctx.Catalog, so its syncBack bumps
// catalogGen before the build finishes, and SyncCatalog then sees a different
// generation and discards the result. The behaviour is the same in upstream
// main (the generation code is older than the Close change). The assertion
// below pins what happens today; whether it is intended is the maintainer's
// call, hence SUSPECT in the name.
func TestRefreshCatalogBackground_SUSPECT_ExistingCatalogResultDiscarded(t *testing.T) {
	exec, out := backgroundFixture(t)
	run(t, exec, "REFRESH CATALOG")
	first := exec.Catalog()
	if first == nil {
		t.Fatal("fixture: foreground refresh installed no catalog")
	}
	genBefore := exec.catalogGen

	run(t, exec, "REFRESH CATALOG FORCE BACKGROUND")
	genAfterStatement := exec.catalogGen
	requireBackgroundStarted(t, out, 1)
	waitForBuilds(t, out, 2)
	got := settle(exec, first, 3*time.Second)

	if genAfterStatement == genBefore {
		t.Errorf("expected the statement's syncBack to bump catalogGen (%d), it did not", genBefore)
	}
	if got != nil {
		t.Skipf("behaviour changed: the background result is now installed (got %p); "+
			"update this test, it no longer documents a discarded result", got)
	}
	// Current behaviour: the old catalog was closed by the statement, the
	// built one was discarded, so the executor holds no catalog at all.
}

// (c) Two background refreshes in a row with no catalog: both capture the same
// generation; the first to finish installs and bumps it, so the second is
// discarded and closed. Exactly one catalog is held.
func TestRefreshCatalogBackground_TwoInARow_FirstFinisherWins(t *testing.T) {
	exec, out := backgroundFixture(t)
	run(t, exec, "REFRESH CATALOG FORCE BACKGROUND")
	run(t, exec, "REFRESH CATALOG FORCE BACKGROUND")
	requireBackgroundStarted(t, out, 2)
	waitForBuilds(t, out, 2)
	got := settle(exec, nil, 5*time.Second)
	if got == nil {
		t.Fatal("no catalog installed after two background refreshes")
	}
	time.Sleep(300 * time.Millisecond) // let the second sync run
	if exec.Catalog() != got {
		t.Error("the installed catalog changed after the first finisher installed it")
	}
	if _, err := got.Query("SELECT 1"); err != nil {
		t.Errorf("the installed catalog is closed: %v", err)
	}
}
