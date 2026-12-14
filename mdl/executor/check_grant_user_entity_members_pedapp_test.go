// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// Follow-up to ako/mxcli#3087 (mendixlabs/mxcli#2149): a grant naming a
// System.User member (Name) on a user entity the script declares passed
// check -p while exec refused it ("has no member(s) Name"). exec is right:
// a specialization's access rule lists none of System.User's members — Mendix
// manages them, Studio Pro's own Administration.Account rules list only the
// entity's own attributes, and a rule that lists one is CE0066 (#758, #765,
// EntityMembers). check now judges the declared entity the same way, and both
// say why the inherited name is not grantable.
func TestCheckGrantUserEntityMembers_SystemUserMemberIsRefused(t *testing.T) {
	const head = `mdl 1;
create module ZzProbeMod;
create module role ZzProbeMod.Admin;
`
	for _, c := range []struct{ name, src, want string }{
		{"declared specialization", head + `create persistent entity ZzProbeMod.MyUser extends System.User ( Own: String(100) );
grant read (Name), write (Own) on entity ZzProbeMod.MyUser to ZzProbeMod.Admin;`,
			"entity ZzProbeMod.MyUser has no member(s) Name"},
		{"declared, through a stored user entity", head + `create persistent entity ZzProbeMod.MyAcc extends Administration.Account ( Own: String(100) );
grant read (FullName, Blocked) on entity ZzProbeMod.MyAcc to ZzProbeMod.Admin;`,
			"entity ZzProbeMod.MyAcc has no member(s) Blocked"},
		{"stored specialization", head +
			"grant read (Name) on entity Administration.Account to ZzProbeMod.Admin;",
			"entity Administration.Account has no member(s) Name"},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Both sides refuse, and both say why an inherited name is not
			// grantable. exec writes what precedes the grant, so a fresh copy each.
			for _, want := range []string{c.want, "is a System.User member"} {
				exec, _, dir := openPedAppCopy(t)
				assertAgree(t, exec, dir, c.src, want)
			}
		})
	}
}

// The controls: the specialization's own and inherited non-System attributes.
func TestCheckGrantUserEntityMembers_OwnMembersPass(t *testing.T) {
	exec, _, dir := openPedAppCopy(t)
	assertAgree(t, exec, dir, `mdl 1;
create module ZzProbeMod;
create module role ZzProbeMod.Admin;
create persistent entity ZzProbeMod.MyAcc extends Administration.Account ( Own: String(100) );
grant read (FullName, Own), write (Own) on entity ZzProbeMod.MyAcc to ZzProbeMod.Admin;`, "")
}
