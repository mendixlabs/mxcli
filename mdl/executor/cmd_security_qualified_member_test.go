// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// RoosterV2 FINDINGS S1: everywhere else MDL names an association qualified
// (`create association Kern.Medewerker_Standplaats`, retrieve paths, describe
// entity), but a GRANT member list only took the bare name. The parser now
// takes `Module.Association`; these pin what the executor makes of it. The
// qualification is checked, not stripped: a wrong module is a mistake in the
// script, and dropping it would grant a different association than was named
// whenever two modules hold one of the same name.

func readMembers(members ...string) ast.EntityAccessRight {
	return ast.EntityAccessRight{Type: ast.EntityAccessReadMembers, Members: members}
}

func TestGrantEntityAccess_QualifiedAssociationMember(t *testing.T) {
	f := newGrantMembersFixture(t, domainmodel.AssociationOwnerDefault, false)
	if err := execGrantEntityAccess(f.ctx, grantStmt("Issue", readMembers("IT.Issue_Tag"))); err != nil {
		t.Fatalf("grant naming IT.Issue_Tag qualified was refused: %v", err)
	}
	if rights, ok := f.associationRights("IT.Issue_Tag"); !ok || rights != "ReadOnly" {
		t.Errorf("IT.Issue_Tag rights = %q (present %v), want ReadOnly", rights, ok)
	}
}

// Control: the bare spelling writes exactly the same rule.
func TestGrantEntityAccess_QualifiedAndBareMemberWriteTheSameRule(t *testing.T) {
	bare := newGrantMembersFixture(t, domainmodel.AssociationOwnerDefault, false)
	qual := newGrantMembersFixture(t, domainmodel.AssociationOwnerDefault, false)
	assertNoError(t, execGrantEntityAccess(bare.ctx, grantStmt("Issue", readMembers("Issue_Tag"))))
	assertNoError(t, execGrantEntityAccess(qual.ctx, grantStmt("Issue", readMembers("IT.Issue_Tag"))))
	if len(bare.captured.MemberAccesses) != len(qual.captured.MemberAccesses) {
		t.Fatalf("member accesses differ: bare %+v, qualified %+v", bare.captured.MemberAccesses, qual.captured.MemberAccesses)
	}
	for i := range bare.captured.MemberAccesses {
		if bare.captured.MemberAccesses[i] != qual.captured.MemberAccesses[i] {
			t.Errorf("entry %d: bare %+v, qualified %+v", i, bare.captured.MemberAccesses[i], qual.captured.MemberAccesses[i])
		}
	}
}

func TestGrantEntityAccess_QualifiedMemberWrongModuleRefused(t *testing.T) {
	f := newGrantMembersFixture(t, domainmodel.AssociationOwnerDefault, false)
	err := execGrantEntityAccess(f.ctx, grantStmt("Issue", readMembers("Other.Issue_Tag")))
	if err == nil {
		t.Fatal("grant naming Other.Issue_Tag was accepted; the association is IT.Issue_Tag")
	}
	if !strings.Contains(err.Error(), "IT.Issue_Tag") {
		t.Errorf("error should name the association's real qualified name IT.Issue_Tag: %v", err)
	}
	if f.captured != nil {
		t.Error("a rule was written despite the refusal")
	}
}

// Module.Entity.Attribute is not a member name: an attribute is named bare.
func TestGrantEntityAccess_QualifiedAttributeRefusedWithHint(t *testing.T) {
	f := newGrantMembersFixture(t, domainmodel.AssociationOwnerDefault, false)
	err := execGrantEntityAccess(f.ctx, grantStmt("Issue", readMembers("IT.Issue.Title")))
	if err == nil {
		t.Fatal("grant naming IT.Issue.Title was accepted")
	}
	if !strings.Contains(err.Error(), "Title") || !strings.Contains(err.Error(), "bare") {
		t.Errorf("error should tell the author to write the attribute bare: %v", err)
	}
}

// Module.Attribute: the qualified form names an association, and Title is not one.
func TestGrantEntityAccess_QualifiedNonAssociationRefused(t *testing.T) {
	f := newGrantMembersFixture(t, domainmodel.AssociationOwnerDefault, false)
	err := execGrantEntityAccess(f.ctx, grantStmt("Issue", readMembers("IT.Title")))
	if err == nil {
		t.Fatal("grant naming IT.Title was accepted")
	}
	if !strings.Contains(err.Error(), "IT.Title") {
		t.Errorf("error should name the member as written: %v", err)
	}
}

// An inherited association is qualified by the module that stores it.
func TestGrantEntityAccess_QualifiedInheritedAssociation(t *testing.T) {
	ctx, captured := inheritedAssocFixture(t)
	if err := execGrantEntityAccess(ctx, &ast.GrantEntityAccessStmt{
		Entity: ast.QualifiedName{Module: "IT", Name: "Derived"},
		Roles:  []ast.QualifiedName{{Module: "IT", Name: "Admin"}},
		Rights: []ast.EntityAccessRight{readMembers("IT.Base_Other")},
	}); err != nil {
		t.Fatalf("grant naming the inherited association qualified was refused: %v", err)
	}
	for _, ma := range (*captured).MemberAccesses {
		if ma.AssociationRef == "IT.Base_Other" {
			if ma.AccessRights != "ReadOnly" {
				t.Errorf("IT.Base_Other rights = %q, want ReadOnly", ma.AccessRights)
			}
			return
		}
	}
	t.Errorf("no MemberAccess for IT.Base_Other: %+v", (*captured).MemberAccesses)
}

func TestRevokeEntityAccess_QualifiedAssociationMember(t *testing.T) {
	mb, got := revokeAssocFixture(t)
	ctx, _ := newMockCtx(t, withBackend(mb))
	assertNoError(t, execRevokeEntityAccess(ctx, revokeWriteOf("Tag", "ModA.Tag_GuestGroup")))
	if len(*got) != 1 || len((*got)[0].RevokeWriteMembers) != 1 || (*got)[0].RevokeWriteMembers[0] != "ModA.Tag_GuestGroup" {
		t.Fatalf("revoked %+v, want ModA.Tag_GuestGroup", *got)
	}
}

func TestRevokeEntityAccess_QualifiedMemberWrongModuleRefused(t *testing.T) {
	mb, got := revokeAssocFixture(t)
	ctx, _ := newMockCtx(t, withBackend(mb))
	err := execRevokeEntityAccess(ctx, revokeWriteOf("Tag", "ModB.Tag_GuestGroup"))
	if err == nil || !strings.Contains(err.Error(), "ModA.Tag_GuestGroup") {
		t.Fatalf("revoke naming ModB.Tag_GuestGroup: err = %v, want a refusal naming ModA.Tag_GuestGroup", err)
	}
	if len(*got) != 0 {
		t.Errorf("backend revoke was called despite the refusal: %+v", *got)
	}
}

// check says what exec says for the qualified form, on a real project: an
// association named Module.Association in the member list is accepted by both
// (whether the script or the project holds it), a wrong module is refused by
// both, and the rule that is written describes and replays.
func TestCheckExecAgree_QualifiedAssociationMember(t *testing.T) {
	const setup = `mdl 1;
create module ModA;
create module ModB;
create module role ModA.Admin;
create persistent entity ModA.EntA (Name: String(50));
create persistent entity ModA.EntB (Name: String(50));
create association ModA.EntA_EntB from ModA.EntA to ModA.EntB;
`
	const grant = "grant read (Name, ModA.EntA_EntB), write (Name) on entity ModA.EntA to ModA.Admin;\n"

	t.Run("script declares the association", func(t *testing.T) {
		exec, _, dir := openPedAppCopy(t)
		assertAgree(t, exec, dir, setup+grant, "")
	})
	t.Run("project holds the association", func(t *testing.T) {
		exec, out, dir := openPedAppCopy(t)
		if err := agreeExec(t, exec, setup); err != nil {
			t.Fatalf("setup: %v\n%s", err, out.String())
		}
		assertAgree(t, exec, dir, "mdl 1;\n"+grant, "")
		out.Reset()
		if err := exec.Execute(&ast.DescribeStmt{ObjectType: ast.DescribeModule, Name: ast.QualifiedName{Module: "ModA"}, WithAll: true}); err != nil {
			t.Fatalf("describe: %v", err)
		}
		described := out.String()
		if !strings.Contains(described, "EntA_EntB") || !strings.Contains(described, "on entity ModA.EntA to ModA.Admin") {
			t.Fatalf("describe lost the grant or the association:\n%s", described)
		}
		// The rule describes and replays into a project with only the module
		// and its role.
		dst, dstOut, _ := openPedAppCopy(t)
		if err := agreeExec(t, dst, "mdl 1;\ncreate module ModA;\ncreate module role ModA.Admin;"); err != nil {
			t.Fatalf("target setup: %v\n%s", err, dstOut.String())
		}
		if err := agreeExec(t, dst, languageHeader.ReplaceAllString(described, "")); err != nil {
			t.Fatalf("describe output does not replay: %v\n%s", err, described)
		}
	})
	t.Run("wrong module is refused by both", func(t *testing.T) {
		exec, out, dir := openPedAppCopy(t)
		if err := agreeExec(t, exec, setup); err != nil {
			t.Fatalf("setup: %v\n%s", err, out.String())
		}
		assertAgree(t, exec, dir,
			"mdl 1;\ngrant read (Name, ModB.EntA_EntB) on entity ModA.EntA to ModA.Admin;\n", "ModA.EntA_EntB")
	})
}
