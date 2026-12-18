// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3169: no statement addressed one access rule of a role with
// several. `revoke all … from Role` removed every rule of the role, and
// `revoke read (Member) … from Role` narrowed all of them, so widening one
// rule's XPath meant revoking everything and granting every rule again.
// `revoke … where [XPath]` picks the rule with that constraint.
func TestRevokeWhere_PicksOneRule(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	setup := `mdl 1;
create module role MyFirstModule.Agent3169;
create persistent entity MyFirstModule.Line3169 (Name: String(200), Amount: Integer);
grant read (Name, Amount) on entity MyFirstModule.Line3169 to MyFirstModule.Agent3169 where [Amount > 0];
grant read (Name, Amount) on entity MyFirstModule.Line3169 to MyFirstModule.Agent3169 where [Name = 'keep'];
grant read (Name, Amount) on entity MyFirstModule.Line3169 to MyFirstModule.Agent3169 where [Amount < 0];`
	if err := afRun(t, exec, setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	show := func() string {
		t.Helper()
		out.Reset()
		if err := afRun(t, exec, "show access on MyFirstModule.Line3169;"); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	out.Reset()
	if err := afRun(t, exec, "mdl 1;\nrevoke all on entity MyFirstModule.Line3169 from MyFirstModule.Agent3169 where [Amount > 0];"); err != nil {
		t.Fatalf("revoke … where refused: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "no access") {
		t.Errorf("a where-revoke must not report the role as left without access:\n%s", out.String())
	}
	s := show()
	if strings.Contains(s, "[Amount > 0]") {
		t.Errorf("the rule picked is still there:\n%s", s)
	}
	if !strings.Contains(s, "[Name = ''keep'']") || !strings.Contains(s, "[Amount < 0]") {
		t.Errorf("the role's other rules must be kept:\n%s", s)
	}

	// A rights list with where narrows that rule only.
	if err := afRun(t, exec, "mdl 1;\nrevoke read (Amount) on entity MyFirstModule.Line3169 from MyFirstModule.Agent3169 where [Amount < 0];"); err != nil {
		t.Fatalf("partial revoke … where refused: %v", err)
	}
	ctx := exec.newExecContext(t.Context())
	mod, err := findModule(ctx, "MyFirstModule")
	if err != nil {
		t.Fatal(err)
	}
	dm, err := ctx.Backend.GetDomainModel(mod.ID)
	if err != nil {
		t.Fatal(err)
	}
	ent := dm.FindEntityByName("Line3169")
	if ent == nil || len(ent.AccessRules) != 2 {
		t.Fatalf("want two rules left, got %+v", ent)
	}
	amount := ""
	for _, a := range ent.Attributes {
		if a.Name == "Amount" {
			amount = string(a.ID)
		}
	}
	seen := 0
	for _, r := range ent.AccessRules {
		for _, ma := range r.MemberAccesses {
			if string(ma.AttributeID) != amount && !strings.HasSuffix(ma.AttributeName, ".Amount") {
				continue
			}
			seen++
			if strings.Contains(r.XPathConstraint, "Amount < 0") && ma.AccessRights != "None" {
				t.Errorf("Amount still readable in the rule picked: %s", ma.AccessRights)
			}
			if strings.Contains(r.XPathConstraint, "keep") && ma.AccessRights != "ReadOnly" {
				t.Errorf("the other rule was narrowed too: Amount is %s there", ma.AccessRights)
			}
		}
	}

	if seen != 2 {
		t.Fatalf("want Amount's access in both rules, found %d", seen)
	}

	// Re-run: the rule is gone, so there is nothing to revoke.
	out.Reset()
	if err := afRun(t, exec, "mdl 1;\nrevoke all on entity MyFirstModule.Line3169 from MyFirstModule.Agent3169 where [Amount > 0];"); err != nil {
		t.Fatalf("re-run refused: %v", err)
	}
	if !strings.Contains(out.String(), "nothing to revoke") {
		t.Errorf("want the re-run reported as nothing to revoke:\n%s", out.String())
	}
}
