// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mendixlabs/mxcli/mdl/catalog"
)

// These tests drive the SyncCatalog callback that a background catalog build
// (REFRESH CATALOG ... BACKGROUND) calls when it finishes. They order the
// build's completion against Executor.Close with plain sequencing and channels,
// so they are deterministic and do not need the race detector.

func newFileCatalog(t *testing.T) (*catalog.Catalog, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "catalog.db")
	cat, err := catalog.NewFromFile(path)
	if err != nil {
		t.Fatalf("NewFromFile: %v", err)
	}
	return cat, path
}

func assertCatalogClosed(t *testing.T, cat *catalog.Catalog, path string) {
	t.Helper()
	if _, err := cat.Query("SELECT 1"); err == nil {
		t.Error("the catalog still answers queries: it was not closed")
	}
	if err := os.Remove(path); err != nil {
		t.Errorf("catalog file cannot be removed: %v", err)
	}
}

func finishWithin(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s did not return: deadlock", what)
	}
}

// (a) A catalog already installed, a background build started, Close runs, the
// build then finishes: the result must be discarded and closed.
func TestExecutorClose_BackgroundBuildFinishesAfterClose(t *testing.T) {
	installed, installedPath := newFileCatalog(t)
	e := New(io.Discard)
	e.catalog = installed

	sync := e.newExecContext(context.Background()).SyncCatalog // the build starts here

	built, builtPath := newFileCatalog(t)
	started := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		close(started)
		<-release // the build is still running
		sync(built)
	}()
	<-started

	if err := e.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	close(release)
	finishWithin(t, "background sync", func() { <-finished })

	if e.Catalog() != nil {
		t.Error("a catalog was installed after Close")
	}
	assertCatalogClosed(t, installed, installedPath)
	assertCatalogClosed(t, built, builtPath)
}

// Same ordering, but the executor had no catalog when the build started, which
// is the normal first background build.
func TestExecutorClose_FirstBackgroundBuildFinishesAfterClose(t *testing.T) {
	e := New(io.Discard)
	sync := e.newExecContext(context.Background()).SyncCatalog

	if err := e.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	built, builtPath := newFileCatalog(t)
	finishWithin(t, "background sync", func() { sync(built) })

	if e.Catalog() != nil {
		t.Error("a catalog was installed after Close: nothing will ever close it")
	}
	assertCatalogClosed(t, built, builtPath)
}

// (b) Close with no catalog and no build.
func TestExecutorClose_NoCatalogNoBuild(t *testing.T) {
	e := New(io.Discard)
	if err := e.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if e.Catalog() != nil {
		t.Error("Catalog() is not nil")
	}
}

// (c) Close twice, with a catalog.
func TestExecutorClose_TwiceWithCatalog(t *testing.T) {
	cat, path := newFileCatalog(t)
	e := New(io.Discard)
	e.catalog = cat
	if err := e.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := e.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	assertCatalogClosed(t, cat, path)
}

// (d) The build finishes before Close: the catalog is installed, then Close
// closes it.
func TestExecutorClose_BackgroundBuildFinishesBeforeClose(t *testing.T) {
	e := New(io.Discard)
	sync := e.newExecContext(context.Background()).SyncCatalog

	built, builtPath := newFileCatalog(t)
	finishWithin(t, "background sync", func() { sync(built) })

	if e.Catalog() != built {
		t.Fatal("the finished build was not installed")
	}
	if err := e.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if e.Catalog() != nil {
		t.Error("Catalog() is not nil after Close")
	}
	assertCatalogClosed(t, built, builtPath)
}
