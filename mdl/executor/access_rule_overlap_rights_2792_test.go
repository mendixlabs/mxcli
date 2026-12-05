// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// ako/mxcli#2792 (upstream mendixlabs/mxcli#2041): MDL-GRANT03 warned that a
// constrained grant "narrows nothing" whenever the role also held an
// unconstrained rule — also when the constrained rule grants rights the
// unconstrained one lacks:
//
//	grant read * on entity M.E to M.R;
//	grant read *, write (A) on entity M.E to M.R where [IsSystem = false()];
//
// Write on A where IsSystem = false is exactly what the constraint limits, and
// the advice — revoke the unconstrained rule — would take away read on the
// system rows. A constraint narrows nothing only for the rights the
// unconstrained rule already grants.

func TestGrantOverlap_ConstrainedAddsRights_Issue2792(t *testing.T) {
	for name, src := range map[string]string{
		"write a member": `grant read * on entity Shop.Customer to Shop.Clerk;
grant read *, write (Name) on entity Shop.Customer to Shop.Clerk where [Name != ''];`,
		"delete": `grant read * on entity Shop.Customer to Shop.Clerk;
grant read *, delete on entity Shop.Customer to Shop.Clerk where [Name != ''];`,
		"open after constrained": `grant read *, write * on entity Shop.Customer to Shop.Clerk where [Name != ''];
grant read * on entity Shop.Customer to Shop.Clerk;`,
	} {
		if v := ValidateAccessRuleOverlap(parseMDL(t, "mdl 1;\n"+src)); len(v) != 0 {
			t.Errorf("%s: the constraint limits rights the open rule lacks, got %v", name, v)
		}
	}
}

// CONTROLS: where the unconstrained rule already grants everything the
// constrained one does, the constraint narrows nothing, and is still reported.
func TestGrantOverlap_ConstrainedCovered_Issue2792(t *testing.T) {
	for name, src := range map[string]string{
		"same rights": `grant read * on entity Shop.Customer to Shop.Clerk;
grant read * on entity Shop.Customer to Shop.Clerk where [Name != ''];`,
		"fewer rights": `grant read *, write * on entity Shop.Customer to Shop.Clerk;
grant read (Name), write (Name) on entity Shop.Customer to Shop.Clerk where [Name != ''];`,
		"open after constrained": `grant read (Name) on entity Shop.Customer to Shop.Clerk where [Name != ''];
grant read * on entity Shop.Customer to Shop.Clerk;`,
	} {
		if v := ValidateAccessRuleOverlap(parseMDL(t, "mdl 1;\n"+src)); len(v) != 1 {
			t.Errorf("%s: want one MDL-GRANT03, got %v", name, v)
		}
	}
}

// exec judges the grant against the stored rules the same way.
func TestGrantOverlap_ExecComparesRights_Issue2792(t *testing.T) {
	readOnly := []*domainmodel.AccessRule{{ModuleRoleNames: []string{"Shop.Clerk"}, DefaultMemberAccessRights: "ReadOnly"}}
	g := constrainedGrant("Clerk")
	g.Rights = []ast.EntityAccessRight{{Type: ast.EntityAccessReadAll}, {Type: ast.EntityAccessWriteMembers, Members: []string{"Name"}}}
	ctx, out := overlapFixture(t, readOnly)
	if err := execGrantEntityAccess(ctx, g); err != nil {
		t.Fatal(err)
	}
	if got := out(); strings.Contains(got, "MDL-GRANT03") {
		t.Errorf("a constrained write beside an open read-only rule was reported:\n%s", got)
	}
	// CONTROL: a constrained read beside the same open rule narrows nothing.
	ctx, out = overlapFixture(t, readOnly)
	if err := execGrantEntityAccess(ctx, constrainedGrant("Clerk")); err != nil {
		t.Fatal(err)
	}
	if got := out(); !strings.Contains(got, "MDL-GRANT03") {
		t.Errorf("a constrained read beside an open read rule must still warn:\n%s", got)
	}
}
