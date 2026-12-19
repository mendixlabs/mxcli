// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3186: `drop module` unpicked the user-role → module-role mappings
// but left every demo user whose Entity was the dropped module's account entity
// naming it — mx check then reported CE1613 "The selected entity
// 'Administration.Account' no longer exists." once per demo user (measured on a
// blank 11.18.0 app). Repointed at System.User the same app checks clean, so the
// drop repoints each such demo user at the nearest generalization that survives
// it, keeping its password and roles.

func demoUserByName(t *testing.T, exec *Executor, name string) (entity, password string, roles []string, ok bool) {
	t.Helper()
	ps, err := exec.newExecContext(t.Context()).Backend.GetProjectSecurity()
	if err != nil {
		t.Fatal(err)
	}
	for _, du := range ps.DemoUsers {
		if du.UserName == name {
			return du.Entity, du.Password, du.UserRoles, true
		}
	}
	return "", "", nil, false
}

func TestDropModule_RepointsDemoUserEntity_3186(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	ent, pw, roles, ok := demoUserByName(t, exec, "demo_user")
	if !ok || ent != "Administration.Account" {
		t.Fatalf("fixture: demo_user entity = %q (found %v), want Administration.Account", ent, ok)
	}
	if err := afRun(t, exec, "mdl 1;\ndrop module Administration;"); err != nil {
		t.Fatalf("drop: %v\n%s", err, out.String())
	}
	for _, name := range []string{"demo_user", "demo_administrator"} {
		got, _, _, ok := demoUserByName(t, exec, name)
		if !ok {
			t.Errorf("demo user %s was removed", name)
			continue
		}
		if got != "System.User" {
			t.Errorf("demo user %s entity = %q, want System.User", name, got)
		}
		if !strings.Contains(out.String(), "demo user '"+name+"'") {
			t.Errorf("drop did not report repointing %s:\n%s", name, out.String())
		}
	}
	_, pw2, roles2, _ := demoUserByName(t, exec, "demo_user")
	if pw2 != pw || strings.Join(roles2, ",") != strings.Join(roles, ",") {
		t.Errorf("demo_user lost its password or roles: %q %v -> %q %v", pw, roles, pw2, roles2)
	}
}

// The nearest surviving generalization, not always System.User: an account
// entity that extends another module's specialization falls back to that one.
func TestDropModule_RepointsDemoUserToSurvivingGeneralization_3186(t *testing.T) {
	exec, out, _ := openPedAppCopy(t)
	const setup = `mdl 1;
create module D3186Base;
create persistent entity D3186Base.Person extends System.User (Nick: String(50));
create module D3186Acc;
create persistent entity D3186Acc.Member extends D3186Base.Person (Since: Integer);
create persistent entity D3186Acc.Gold extends D3186Acc.Member (Level: Integer);
create demo user 'demo_gold' ( Password: 'G0ld-Passw0rd-1', Entity: D3186Acc.Gold, UserRoles: (User) );
create demo user 'demo_admin_untouched' ( Password: 'Unt0uched-Passw0rd', Entity: Administration.Account, UserRoles: (User) );
`
	if err := afRun(t, exec, setup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := afRun(t, exec, "mdl 1;\ndrop module D3186Acc;"); err != nil {
		t.Fatalf("drop: %v\n%s", err, out.String())
	}
	if got, _, _, _ := demoUserByName(t, exec, "demo_gold"); got != "D3186Base.Person" {
		t.Errorf("demo_gold entity = %q, want D3186Base.Person", got)
	}
	if got, _, _, _ := demoUserByName(t, exec, "demo_admin_untouched"); got != "Administration.Account" {
		t.Errorf("a demo user outside the dropped module changed: %q", got)
	}
}
