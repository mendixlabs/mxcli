// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

const grant3087Head = `mdl 1;
create module ZzProbeMod;
create module role ZzProbeMod.Admin;
create or modify persistent entity ZzProbeMod.Thing ( Key: String(200), Note: String(200) );
`

// ako/mxcli#3087 (mendixlabs/mxcli#2149): a grant's member list on an entity
// created earlier in the same script was not resolved, so a misspelt member
// passed check -p while exec refused the grant ("entity … has no member(s)
// …") after writing the module, role and entity above it.
func TestCheckGrantDeclaredMembers_UnknownMemberIsRefused(t *testing.T) {
	for _, c := range []struct{ name, grant string }{
		{"write list", "grant read *, write (Keyx) on entity ZzProbeMod.Thing to ZzProbeMod.Admin;"},
		{"read list", "grant read (Keyx) on entity ZzProbeMod.Thing to ZzProbeMod.Admin;"},
	} {
		t.Run(c.name, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			assertAgree(t, exec, dir, grant3087Head+c.grant, "entity ZzProbeMod.Thing has no member(s) Keyx")
		})
	}
}

// The controls: declared attributes, an inherited attribute, an association
// the script creates from the entity, and an entity that also declares an audit member.
func TestCheckGrantDeclaredMembers_KnownMembersPass(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"declared attribute", grant3087Head +
			"grant read *, write (Key) on entity ZzProbeMod.Thing to ZzProbeMod.Admin;"},
		{"inherited attribute", `mdl 1;
create module ZzProbeMod;
create module role ZzProbeMod.Admin;
create persistent entity ZzProbeMod.Base ( Code: String(20) );
create persistent entity ZzProbeMod.Acc extends ZzProbeMod.Base ( Extra: String(20) );
grant read (Code, Extra) on entity ZzProbeMod.Acc to ZzProbeMod.Admin;`},
		{"script association and audit member", grant3087Head + `create persistent entity ZzProbeMod.Other ( N: String(10) );
create association ZzProbeMod.Thing_Other from ZzProbeMod.Thing to ZzProbeMod.Other;
create or modify persistent entity ZzProbeMod.Thing ( Key: String(200), Note: String(200), owner: AutoOwner );
grant read (Key, Thing_Other) on entity ZzProbeMod.Thing to ZzProbeMod.Admin;`},
	} {
		t.Run(c.name, func(t *testing.T) {
			exec, _, dir := openPedAppCopy(t)
			assertAgree(t, exec, dir, c.src, "")
		})
	}
}
