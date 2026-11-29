// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// mendixlabs/mxcli#1983: a pluggable widget's
//
//	cards: database Process.Card sort by Process.Card_Task/Process.Task.LastActivityAt desc
//
// passed check and exec and stored the sort attribute as
// `Process.Task.Process.Task.LastActivityAt`; mxbuild then aborted loading the
// project (ArgumentNullException). The association-path resolver treated the
// final segment as a bare attribute name and prefixed it with the hop's
// destination entity even when it was already `Module.Entity.Attr`.
//
// A fully qualified final segment names the entity that declares the attribute,
// so it is honoured the same way an `Assoc/Module.Entity/Attr` step is: the
// hop's own end or an ancestor of it keeps the step as is, a specialization of
// it is a downcast (stored as the step's DestinationEntity), and any other
// entity is not reachable over the path and stays unresolved.
func TestResolveAssociationAttributePath_QualifiedFinalSegment_1983(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		wantFinal string
		wantDest  string
	}{
		{"qualified with the hop's end (the report)", "System.Session_User/System.User.Name", "System.User.Name", "System.User"},
		{"qualified with a specialization (downcast)", "System.Session_User/MyFirstModule.Account.FullName", "MyFirstModule.Account.FullName", "MyFirstModule.Account"},
		{"inherited attribute qualified with the specialization", "System.Session_User/MyFirstModule.Account.Name", "System.User.Name", "MyFirstModule.Account"},
		{"bare attribute (control)", "System.Session_User/Name", "System.User.Name", "System.User"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			finalQN, steps, ok := specializationStepPB("System.Session").resolveAssociationAttributePath(tc.path)
			if !ok {
				t.Fatalf("path %q was dropped (ok=false)", tc.path)
			}
			if finalQN != tc.wantFinal {
				t.Errorf("finalQN = %q, want %q", finalQN, tc.wantFinal)
			}
			if len(steps) != 1 || steps[0].Association != "System.Session_User" || steps[0].DestinationEntity != tc.wantDest {
				t.Errorf("steps = %+v, want one {Association: System.Session_User, DestinationEntity: %s}", steps, tc.wantDest)
			}
		})
	}

	t.Run("entity off the association", func(t *testing.T) {
		if finalQN, steps, ok := specializationStepPB("System.Session").resolveAssociationAttributePath("System.Session_User/MyFirstModule.Other.FullName"); ok {
			t.Errorf("resolved %q over %+v for an entity the hop cannot arrive at", finalQN, steps)
		}
	})
}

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
