// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// #3006: `retrieve … sort by Mod.Sub.Attr`, where Sub INHERITS Attr, was stored
// as written, and mxbuild reports CE1613 "The selected attribute 'Mod.Sub.Attr'
// no longer exists" — check and exec both passed. Mendix wants the attribute
// qualified with the entity that declares it, as the bare name already gets.
func TestSortBy_QualifiedWithOwnEntityButInheritedUsesTheDeclaringEntity_3006(t *testing.T) {
	paths, errs := sortAttrOf(t, "SyntheticApp.AppUser.Name")
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(paths) != 1 || paths[0] != "SyntheticBase.User.Name" {
		t.Errorf("stored %v, want [SyntheticBase.User.Name] — AppUser inherits Name, "+
			"and mxbuild rejects SyntheticApp.AppUser.Name with CE1613", paths)
	}
}

// CONTROL: an attribute the entity declares itself, written qualified, is kept.
func TestSortBy_QualifiedOwnAttributeIsUnchanged_3006(t *testing.T) {
	paths, errs := sortAttrOf(t, "SyntheticApp.AppUser.FullName")
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(paths) != 1 || paths[0] != "SyntheticApp.AppUser.FullName" {
		t.Errorf("stored %v, want [SyntheticApp.AppUser.FullName]", paths)
	}
}

// The list-operation sort has the same spelling.
func TestListSort_QualifiedWithOwnEntityButInherited_3006(t *testing.T) {
	paths := listSortAttrOf(t, "SyntheticApp.AppUser.Name")
	if len(paths) != 1 || paths[0] != "SyntheticBase.User.Name" {
		t.Errorf("stored %v, want [SyntheticBase.User.Name]", paths)
	}
}
