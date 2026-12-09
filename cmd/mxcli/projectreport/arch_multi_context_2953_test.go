// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/linter/rules"
)

// Lint rule ARCH004 and the architecture report's "Modules that may hold more
// than one context" must name the same modules on the same catalog
// (ako/mxcli#2953). Both read the decision from mdl/modulecontext; these tests
// hold them to it on the real catalog schema.

func (f *fixture) cluster(module, community string, n int) {
	for i := 0; i < n; i++ {
		f.exec(`INSERT INTO communities_data (AssetName, ModuleName, CommunityId) VALUES (?, ?, ?)`,
			fmt.Sprintf("%s.Doc_%s_%d", module, community, i), module, community)
	}
}

// reportSplits is the module list the architecture report prints.
func reportSplits(t *testing.T, f *fixture) []string {
	t.Helper()
	scope, err := LoadScope(f.cat, ScopeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := ArchitectureData{}
	for _, m := range scope.App {
		d.Modules = append(d.Modules, ModuleHealth{Name: m})
	}
	if err := collectCommunities(f.cat, &d, setOf(scope.App), nil); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range contextsSection(d, &Annotations{}).Blocks {
		if bl, ok := b.(Bullets); ok {
			for _, item := range bl.Items {
				out = append(out, strings.Trim(strings.Fields(item)[0], "`"))
			}
		}
	}
	sort.Strings(out)
	return out
}

func lintARCH004(f *fixture) []linter.Violation {
	ctx := linter.NewLintContextFromDB(f.cat.CatalogDB())
	return rules.NewMultiContextModuleRule().Check(ctx)
}

func lintSplits(vs []linter.Violation) []string {
	var out []string
	for _, v := range vs {
		if v.Location.Module != "" {
			out = append(out, v.Location.Module)
		}
	}
	sort.Strings(out)
	return out
}

func TestARCH004_AgreesWithArchitectureReport(t *testing.T) {
	f := newFixture(t)
	f.module("Sales", "")
	f.module("Stock", "")
	f.module("Atlas_Core", "Marketplace v4.1.3")
	f.cluster("Sales", "1", 6) // ordering
	f.cluster("Sales", "2", 4) // invoicing: Sales spans two contexts
	f.cluster("Stock", "3", 8) // one context
	f.cluster("Stock", "1", 1)
	// A Marketplace module spread over two clusters is not the app's.
	f.cluster("Atlas_Core", "4", 5)
	f.cluster("Atlas_Core", "5", 5)

	want := []string{"Sales"}
	if got := reportSplits(t, f); !reflect.DeepEqual(got, want) {
		t.Fatalf("report splits = %v, want %v", got, want)
	}
	vs := lintARCH004(f)
	if got := lintSplits(vs); !reflect.DeepEqual(got, want) {
		t.Fatalf("ARCH004 modules = %v, want %v (violations %+v)", got, want, vs)
	}
	if !strings.Contains(vs[0].Message, "2 clusters") {
		t.Errorf("message = %q, want the cluster count", vs[0].Message)
	}
}

func TestARCH004_SingleContextModulesAreSilent(t *testing.T) {
	f := newFixture(t)
	f.module("Sales", "")
	f.module("Stock", "")
	f.cluster("Sales", "1", 6)
	f.cluster("Stock", "2", 6)
	if got := reportSplits(t, f); len(got) != 0 {
		t.Fatalf("report splits = %v, want none", got)
	}
	if vs := lintARCH004(f); len(vs) != 0 {
		t.Fatalf("ARCH004 = %+v, want nothing", vs)
	}
}

func TestARCH004_NoClusterDataIsNotAPass(t *testing.T) {
	f := newFixture(t)
	f.module("Sales", "")
	vs := lintARCH004(f)
	if len(vs) != 1 || !strings.Contains(vs[0].Message, "did not run") {
		t.Fatalf("ARCH004 = %+v, want one 'did not run' finding", vs)
	}
}

func TestARCH004_OnlySmallClustersIsNotAPass(t *testing.T) {
	// An early app: two clusters of two documents. Nothing to assess, and the
	// finding says so instead of reading as clean.
	f := newFixture(t)
	f.module("Sales", "")
	f.cluster("Sales", "1", 2)
	f.cluster("Sales", "2", 2)
	vs := lintARCH004(f)
	if len(vs) != 1 || !strings.Contains(vs[0].Message, "did not run") || !strings.Contains(vs[0].Message, "2 cluster(s)") {
		t.Fatalf("ARCH004 = %+v, want one 'did not run' finding naming 2 small clusters", vs)
	}
}
