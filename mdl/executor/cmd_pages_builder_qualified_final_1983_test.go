// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// mendixlabs/mxcli#1983 (ako/mxcli#2671): a page data source's
//
//	sort by Process.Card_Task/Process.Task.LastActivityAt desc
//
// stored the sort attribute as `Process.Task.Process.Task.LastActivityAt`, and
// mxbuild aborted loading the project. The resolver's cases are
// cmd_pages_builder_qualified_final_attr_2671_test.go's; this file keeps the
// sort-by route the report took.

// The report's own route: a data source's `sort by` goes through the same
// resolver, and an unreachable qualified attribute is refused instead of being
// stored as an attribute mxbuild cannot load.
func TestDatabaseSortBy_QualifiedFinalSegment_1983(t *testing.T) {
	sortBy := func(attr string) (*pages.DatabaseSource, error) {
		src := &pages.DatabaseSource{}
		err := specializationStepPB("").applyDatabaseClausesV3(src, &ast.DataSourceV3{
			OrderBy: []ast.OrderByItemV3{{Attribute: attr, Associations: []string{"System.Session_User"}, Direction: "DESC"}},
		}, "System.Session")
		return src, err
	}

	src, err := sortBy("System.User.Name")
	if err != nil {
		t.Fatalf("sort by System.Session_User/System.User.Name: %v", err)
	}
	if len(src.Sorting) != 1 || src.Sorting[0].AttributePath != "System.User.Name" {
		t.Fatalf("sorting = %+v, want one item on System.User.Name (not System.User.System.User.Name)", src.Sorting)
	}

	if _, err := sortBy("MyFirstModule.Other.FullName"); err == nil {
		t.Errorf("sort by an attribute of an entity the association does not reach was accepted")
	}
}
