// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mendixlabs/mxcli/mdl/catalog"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// ako/mxcli#2861 (upstream mendixlabs/mxcli#2029): several paths opened a
// catalog and never closed it. On Windows .mxcli/catalog.db then stayed
// locked; on every OS a SQLite handle leaked per call. A file that is open can
// still be removed on Linux, so these tests count the catalogs that are open
// instead of trying to delete the file: they fail on every OS.

// assertOpenCatalogs waits briefly for want, since a statement the guard gave
// up on finishes, and closes, after Execute returned.
func assertOpenCatalogs(t *testing.T, want int64, what string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for catalog.OpenCatalogs() != want && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := catalog.OpenCatalogs(); got != want {
		t.Errorf("%s: %d catalog(s) open, want %d — a handle was left open", what, got, want)
	}
}

// Executor.Close closed the backend and the SQL connections, not the catalog.
func TestCatalogHandles_ExecutorCloseClosesTheCatalog(t *testing.T) {
	base := catalog.OpenCatalogs()
	exec := typeCheckFixture(t)
	run(t, exec, "REFRESH CATALOG FULL")
	if exec.Catalog() == nil {
		t.Fatal("fixture: no catalog installed")
	}
	if catalog.OpenCatalogs() <= base {
		t.Fatal("control: an installed catalog is not counted as open")
	}
	exec.Close()
	assertOpenCatalogs(t, base, "after Executor.Close")
}

// An Executor method on a throwaway context — TypeCheckProgram runs on every
// `mxcli check -p` — loaded the cache into a context nothing synced back.
func TestCatalogHandles_ThrowawayContextsCloseWhatTheyLoad(t *testing.T) {
	exec := typeCheckFixture(t)
	run(t, exec, "REFRESH CATALOG FULL") // writes a current cache
	ctx := exec.newExecContext(context.Background())
	run(t, exec, "CONNECT LOCAL '"+visitor.QuoteString(ctx.MprPath)+"'") // the session holds none
	if exec.Catalog() != nil {
		t.Fatal("fixture: the session still holds a catalog after reconnecting")
	}
	prog, errs := visitor.Build("CREATE MICROFLOW MyFirstModule.ACT_X () BEGIN END;")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	base := catalog.OpenCatalogs()
	for range 3 {
		exec.TypeCheckProgram(prog)
		if err := exec.ModuleOverview(); err != nil {
			t.Fatalf("ModuleOverview: %v", err)
		}
	}
	assertOpenCatalogs(t, base, "after three TypeCheckProgram and ModuleOverview calls")
}

// ensureCatalog loaded the cache again on every call, dropping the handle the
// context already held. A context that asks three times holds one catalog,
// and gives it back.
func TestCatalogHandles_AHeldCurrentCatalogIsReused(t *testing.T) {
	exec := typeCheckFixture(t)
	run(t, exec, "REFRESH CATALOG FULL")
	mpr := exec.newExecContext(context.Background()).MprPath
	run(t, exec, "CONNECT LOCAL '"+visitor.QuoteString(mpr)+"'")

	base := catalog.OpenCatalogs()
	ctx := exec.newExecContext(context.Background())
	var first *catalog.Catalog
	for i := range 3 {
		if err := ensureCatalog(ctx, true); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = ctx.Catalog
		} else if ctx.Catalog != first {
			t.Errorf("call %d replaced a current catalog the context held", i+1)
		}
	}
	assertOpenCatalogs(t, base+1, "a context that asked three times")
	ctx.releaseCatalog()
	assertOpenCatalogs(t, base, "after the context released its catalog")
}

// THE CONTROL on reuse, and the defect in upstream #2029: a held catalog that
// is behind the project is not reused. Reusing it would keep answering from
// before a Studio Pro save.
func TestCatalogHandles_AStaleHeldCatalogIsNotReused(t *testing.T) {
	exec := typeCheckFixture(t)
	run(t, exec, "REFRESH CATALOG FULL")
	held := exec.Catalog()
	touchProject(t, exec)

	ctx := exec.newExecContext(context.Background())
	defer ctx.releaseCatalog()
	if err := ensureCatalog(ctx, true); err != nil {
		t.Fatal(err)
	}
	if ctx.Catalog == held {
		t.Error("a catalog older than the project was reused")
	}
	if !catalogCurrent(ctx, "full") {
		t.Error("the catalog ensureCatalog returned is not current")
	}
}

// executeInner skips syncBack for a statement the wall-clock guard gave up on,
// so the catalog its implicit rebuild made was installed nowhere and never
// closed.
func TestCatalogHandles_ATimedOutStatementClosesWhatItLoaded(t *testing.T) {
	exec, _ := sourceCachedFixture(t)
	t.Setenv("MXCLI_EXEC_TIMEOUT", "300ms")
	finished := slowImplicitRebuilds(t, 1200*time.Millisecond, 300*time.Millisecond)
	touchProject(t, exec)

	base := catalog.OpenCatalogs()
	if err := execStatement(t, exec, "SHOW REFERENCES TO MyFirstModule.Ticket"); err == nil {
		t.Fatal("fixture: the statement did not time out")
	}
	select {
	case <-finished:
	case <-time.After(time.Minute):
		t.Fatal("the abandoned rebuild did not finish")
	}
	assertOpenCatalogs(t, base, "after a timed-out statement finished")
}

// Guard: every exported Executor method that makes a throwaway context and can
// reach a catalog load must release it. The reachability is by name over this
// package's syntax, which over-approximates; releasing a context that loaded
// nothing does nothing, so over-approximating is safe.
func TestCatalogHandles_EveryThrowawayContextThatCanLoadReleasesIt(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]map[string]bool{}
	type wrapper struct{ releases bool }
	wrappers := map[string]wrapper{}
	for _, p := range pkgs {
		for _, f := range p.Files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				name := fd.Name.Name
				if fd.Recv != nil {
					name = "." + name
				}
				set := calls[name]
				if set == nil {
					set = map[string]bool{}
					calls[name] = set
				}
				newCtx, releases, syncs := false, false, false
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.CallExpr:
						if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
							set["."+sel.Sel.Name] = true // a method call, by name
						}
					case *ast.SelectorExpr:
						switch x.Sel.Name {
						case "newExecContext":
							newCtx = true
						case "releaseCatalog":
							releases = true
						case "syncBack":
							syncs = true
						}
					case *ast.Ident:
						set[x.Name] = true // a function, called or passed as a value
					}
					return true
				})
				if fd.Recv != nil && newCtx && !syncs && ast.IsExported(fd.Name.Name) {
					wrappers[name] = wrapper{releases: releases}
				}
			}
		}
	}
	loads := map[string]bool{"ensureCatalog": true, "ensureCatalogMode": true,
		"ensureSearchCatalog": true, "loadCachedCatalog": true, "buildCatalog": true}
	memo := map[string]int{}
	var reaches func(string) bool
	reaches = func(n string) bool {
		if loads[n] {
			return true
		}
		if v, ok := memo[n]; ok {
			return v == 1
		}
		memo[n] = 2 // in progress: a cycle adds nothing
		for c := range calls[n] {
			if reaches(c) {
				memo[n] = 1
				return true
			}
		}
		memo[n] = 0
		return false
	}
	var missing []string
	checked := 0
	for name, w := range wrappers {
		if !reaches(name) {
			continue
		}
		checked++
		if !w.releases {
			missing = append(missing, "Executor"+name)
		}
	}
	sort.Strings(missing)
	if checked == 0 {
		t.Fatal("found no Executor method that can load a catalog; the guard is not looking")
	}
	if len(missing) > 0 {
		t.Errorf("these Executor methods can load a catalog on a context nothing syncs back, "+
			"and never call releaseCatalog:\n  %s", strings.Join(missing, "\n  "))
	}
}
