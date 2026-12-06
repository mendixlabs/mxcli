// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"
	"time"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

// holdBackgroundCatalog makes the next REFRESH CATALOG BACKGROUND build wait
// for release, and reports its outcome on the returned channel.
func holdBackgroundCatalog(t *testing.T) (release func(), outcome <-chan bool) {
	t.Helper()
	gate := make(chan struct{})
	done := make(chan bool, 1)
	backgroundCatalogHook = &struct {
		start func()
		done  func(installed bool)
	}{
		start: func() { <-gate },
		done:  func(installed bool) { done <- installed },
	}
	t.Cleanup(func() { backgroundCatalogHook = nil })
	var released bool
	release = func() {
		if !released {
			released = true
			close(gate)
		}
	}
	t.Cleanup(release)
	return release, done
}

func waitOutcome(t *testing.T, outcome <-chan bool) bool {
	t.Helper()
	select {
	case installed := <-outcome:
		return installed
	case <-time.After(2 * time.Minute):
		t.Fatal("the background catalog build did not finish")
		return false
	}
}

// ako/mxcli#2770 (upstream mendixlabs/mxcli#2030): REFRESH CATALOG BACKGROUND
// over a catalog the session already held closed that catalog itself, and its
// own syncBack counted the swap as "a newer catalog was installed". The build
// it had started was then discarded when it finished, leaving the session
// with no catalog at all after printing "Catalog ready".
func TestRefreshCatalogBackground_OverAnInstalledCatalogInstallsTheBuild(t *testing.T) {
	exec := typeCheckFixture(t)
	run(t, exec, "REFRESH CATALOG")
	held := exec.Catalog()
	if held == nil {
		t.Fatal("fixture: REFRESH CATALOG installed no catalog")
	}

	release, outcome := holdBackgroundCatalog(t)
	run(t, exec, "REFRESH CATALOG FORCE BACKGROUND")
	release()
	if !waitOutcome(t, outcome) {
		t.Error("the background build was discarded although nothing replaced the catalog after the statement")
	}
	got := exec.Catalog()
	if got == nil {
		t.Fatal("the session has no catalog after a background refresh that succeeded")
	}
	if got == held {
		t.Error("the session still holds the catalog the refresh replaced")
	}
	if !got.IsBuilt() {
		t.Error("the installed catalog is not built")
	}
}

// THE CONTROL: the generation check still does its job. A foreground refresh
// that lands while the background build runs is newer, and the background
// result must not overwrite it.
func TestRefreshCatalogBackground_ANewerForegroundRefreshWins(t *testing.T) {
	exec := typeCheckFixture(t)
	run(t, exec, "REFRESH CATALOG")

	release, outcome := holdBackgroundCatalog(t)
	run(t, exec, "REFRESH CATALOG FORCE BACKGROUND")
	backgroundCatalogHook = nil // the foreground build below is not held
	run(t, exec, "REFRESH CATALOG FORCE")
	fresher := exec.Catalog()
	if fresher == nil {
		t.Fatal("the foreground refresh installed no catalog")
	}
	release()
	if waitOutcome(t, outcome) {
		t.Error("a background build that started before a foreground refresh overwrote it")
	}
	if got := exec.Catalog(); got != fresher {
		t.Errorf("the session's catalog is %p, want the foreground refresh's %p", got, fresher)
	}
}

// With no catalog held beforehand the statement swaps nothing, and the build
// is installed: the case that already worked.
func TestRefreshCatalogBackground_WithNoCatalogInstallsTheBuild(t *testing.T) {
	exec := typeCheckFixture(t)
	if exec.Catalog() != nil {
		t.Fatal("fixture: the session already holds a catalog")
	}
	release, outcome := holdBackgroundCatalog(t)
	run(t, exec, "REFRESH CATALOG FORCE BACKGROUND")
	release()
	if !waitOutcome(t, outcome) {
		t.Error("the background build was discarded")
	}
	var cat *catalog.Catalog = exec.Catalog()
	if cat == nil || !cat.IsBuilt() {
		t.Error("the session has no built catalog after a background refresh")
	}
}
