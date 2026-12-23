// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"slices"
	"testing"

	"github.com/mendixlabs/mxcli/model"
)

// An authentication document written through the backend reads back with the
// same values, including the Scopes list that modelsdk/gen would drop; an
// update keeps the document and its details $ID; a delete removes it.
func TestAuthenticationRoundTrip(t *testing.T) {
	proj := copyFixture(t)
	b := New()
	if err := b.Connect(proj); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = b.Disconnect() })

	mod, err := b.GetModuleByName("MyFirstModule")
	if err != nil || mod == nil {
		t.Fatalf("GetModuleByName: %v", err)
	}
	basic := &model.Authentication{
		ContainerID: mod.ID, Name: "ZzBasic", Kind: model.AuthenticationBasic,
		Username: "MyFirstModule.User", Password: "MyFirstModule.Pass",
	}
	oauth := &model.Authentication{
		ContainerID: mod.ID, Name: "ZzOAuth", Kind: model.AuthenticationOAuthClientCredentials,
		ClientID: "MyFirstModule.Id", ClientSecret: "MyFirstModule.Secret",
		TenantID: "MyFirstModule.Tenant", TokenEndPoint: "MyFirstModule.Token",
		Scopes: []string{"read", "write"},
	}
	for _, a := range []*model.Authentication{basic, oauth} {
		if err := b.CreateAuthentication(a); err != nil {
			t.Fatalf("CreateAuthentication(%s): %v", a.Name, err)
		}
	}

	byName := func() map[string]*model.Authentication {
		all, err := b.ListAuthentications()
		if err != nil {
			t.Fatalf("ListAuthentications: %v", err)
		}
		m := map[string]*model.Authentication{}
		for _, a := range all {
			m[a.Name] = a
		}
		return m
	}
	got := byName()
	if g := got["ZzBasic"]; g == nil || g.Kind != model.AuthenticationBasic || g.Username != basic.Username || g.Password != basic.Password {
		t.Fatalf("basic read back as %+v", g)
	}
	g := got["ZzOAuth"]
	if g == nil || !slices.Equal(g.Scopes, oauth.Scopes) || g.TokenEndPoint != oauth.TokenEndPoint || g.GrantType != "ClientCredentials" {
		t.Fatalf("oauth read back as %+v", g)
	}

	detailsID := g.DetailsID
	g.Scopes = []string{"read"}
	if err := b.UpdateAuthentication(g); err != nil {
		t.Fatalf("UpdateAuthentication: %v", err)
	}
	if u := byName()["ZzOAuth"]; u == nil || !slices.Equal(u.Scopes, []string{"read"}) || u.DetailsID != detailsID {
		t.Fatalf("after update: %+v (details $ID was %s)", u, detailsID)
	}

	if err := b.DeleteAuthentication(string(got["ZzBasic"].ID)); err != nil {
		t.Fatalf("DeleteAuthentication: %v", err)
	}
	if _, still := byName()["ZzBasic"]; still {
		t.Error("ZzBasic still listed after delete")
	}
}
