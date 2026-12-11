// SPDX-License-Identifier: Apache-2.0

package docker

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/sdk/security"
)

// `playwright check --anonymous` checks pages as a visitor who never signs in,
// while -p still resolves the app's port. Before it, -p always meant a demo
// user, so a page meant for anonymous visitors could only be tested with a
// hand-written Playwright script (RoosterV2 FINDINGS S3).

// securedProject stands in for reading a project with demo users, so a test can
// see what -p alone would sign in as.
func securedProject(t *testing.T) {
	t.Helper()
	old := readProjectSecurityFn
	t.Cleanup(func() { readProjectSecurityFn = old })
	readProjectSecurityFn = func(string) (*security.ProjectSecurity, error) {
		return &security.ProjectSecurity{
			SecurityLevel: "CheckEverything", EnableDemoUsers: true,
			DemoUsers: []*security.DemoUser{{UserName: "demo_administrator", Password: "x", UserRoles: []string{"Administrator"}}},
		}, nil
	}
}

func TestResolveCheckCredentials_AnonymousKeepsProjectButSignsInAsNobody(t *testing.T) {
	securedProject(t)
	// Control: -p alone signs in as a demo user.
	c, err := resolveCheckCredentials(PageCheckOptions{ProjectPath: "app.mpr"})
	if err != nil || c.user != "demo_administrator" {
		t.Fatalf("control: -p alone resolved %+v, %v; want the demo user", c, err)
	}
	c, err = resolveCheckCredentials(PageCheckOptions{ProjectPath: "app.mpr", Anonymous: true})
	if err != nil {
		t.Fatal(err)
	}
	if c.user != "" || !c.anonymous {
		t.Errorf("--anonymous -p resolved %+v, want no user and anonymous", c)
	}
}

func TestResolveCheckCredentials_AnonymousConflicts(t *testing.T) {
	securedProject(t)
	for name, o := range map[string]PageCheckOptions{
		"--user":     {Anonymous: true, User: "u"},
		"--password": {Anonymous: true, Password: "p"},
		"--role":     {Anonymous: true, Role: "User", ProjectPath: "app.mpr"},
	} {
		_, err := resolveCheckCredentials(o)
		if err == nil || !strings.Contains(err.Error(), "--anonymous") || !strings.Contains(err.Error(), name) {
			t.Errorf("%s with --anonymous: err=%v, want a conflict naming both flags", name, err)
		}
	}
}

// A page that needs a sign-in fails when checked anonymously, saying so — not
// with the "pass --user/--password or --role" hint, which is the opposite of
// what the caller asked for.
func TestEvaluatePage_AnonymousSignInFormSaysSignedOut(t *testing.T) {
	for name, s := range map[string]PageSignals{
		"sign-in form": {Title: "Login", LoginForm: true, FinalURL: "http://localhost:8080/login.html#/members",
			HTTPErrors: []string{"401 POST /xas/"}},
		"bare 401": {HTTPErrors: []string{"401 POST /xas/"}},
		"403":      {Title: "Login", LoginForm: true, FinalURL: "http://localhost:8080/login.html?messageCode=403#/members"},
	} {
		s.Anonymous = true
		f := EvaluatePage(s, CheckSpec{})
		if len(f) != 1 || !strings.HasPrefix(f[0], "signed out: the page requires sign-in") {
			t.Errorf("%s: got %v, want the one signed-out failure", name, f)
		}
	}
}

// An anonymous check signs nobody in, and ends the guest session its browser
// was given, on a page that rendered: kept, it holds one of the trial
// runtime's six session slots until it expires.
func TestRunPageCheck_AnonymousSignsInAsNobodyAndEndsGuestSession(t *testing.T) {
	securedProject(t)
	oldProbe, oldLogin, oldSignOut := probePagesFn, loginFn, signOutFn
	t.Cleanup(func() { probePagesFn, loginFn, signOutFn = oldProbe, oldLogin, oldSignOut })
	var saved string
	var outs []SignOutOptions
	probePagesFn = func(o ProbeOptions) ([]PageSignals, error) {
		if o.Storage != "" {
			t.Errorf("anonymous probe loaded a saved session %q", o.Storage)
		}
		saved = o.SaveStorage
		if saved != "" {
			_ = os.WriteFile(saved, []byte(`{"cookies":[]}`), 0o600)
		}
		out := make([]PageSignals, len(o.Pages))
		for i, p := range o.Pages {
			if strings.HasSuffix(p.URL, "/p/members") {
				out[i] = PageSignals{Title: "Login", LoginForm: true, FinalURL: "http://localhost:8080/login.html#/members",
					HTTPErrors: []string{"401 POST /xas/"}}
			} else {
				out[i] = healthy()
				out[i].FinalURL = p.URL
			}
		}
		return out, nil
	}
	loginFn = func(LoginOptions) error {
		t.Error("an anonymous check signed in")
		return nil
	}
	signOutFn = func(o SignOutOptions) error {
		outs = append(outs, o)
		return nil
	}

	var out bytes.Buffer
	res, err := RunPageCheck(PageCheckOptions{
		BaseURL: "http://localhost:8080", ProjectPath: "app.mpr", Anonymous: true,
		Targets: []string{"/p/members", "/p/public"}, StorageDir: t.TempDir(), Stdout: &out, Stderr: &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages != 2 || res.Failed != 1 {
		t.Errorf("got %+v, want 2 pages / 1 failed (the members page)\n%s", res, out.String())
	}
	if !strings.Contains(out.String(), "signed out: the page requires sign-in") {
		t.Errorf("verdict does not say the page needs a sign-in:\n%s", out.String())
	}
	if saved == "" {
		t.Fatal("the probe was not asked to keep the guest session for signing it out")
	}
	if len(outs) != 1 || outs[0].StoragePath != saved || outs[0].AppURL != "http://localhost:8080/p/public" {
		t.Errorf("sign-out calls %+v, want one, of the saved guest session, on the page that rendered", outs)
	}
	if _, err := os.Stat(saved); !os.IsNotExist(err) {
		t.Errorf("the guest session file %s was kept", saved)
	}
}
