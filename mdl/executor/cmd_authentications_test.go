// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
)

type authCapture struct {
	stored           []*model.Authentication
	created, updated *model.Authentication
	deleted          string
}

func authCtx(t *testing.T, stored ...*model.Authentication) (*ExecContext, *authCapture, *model.Module) {
	ctx, got, mod, _ := authCtxOut(t, stored...)
	return ctx, got, mod
}

func authCtxOut(t *testing.T, stored ...*model.Authentication) (*ExecContext, *authCapture, *model.Module, *bytes.Buffer) {
	t.Helper()
	mod := mkModule("AuthDoc")
	h := mkHierarchy(mod)
	for _, a := range stored {
		if a.ContainerID == "" {
			a.ContainerID = mod.ID
		}
	}
	str := model.ConstantDataType{Kind: "String"}
	consts := []*model.Constant{
		{ContainerID: mod.ID, Name: "User", Type: str}, {ContainerID: mod.ID, Name: "Pass", Type: str},
		{ContainerID: mod.ID, Name: "Id", Type: str}, {ContainerID: mod.ID, Name: "Secret", Type: str},
		{ContainerID: mod.ID, Name: "Tenant", Type: str}, {ContainerID: mod.ID, Name: "TokenUrl", Type: str},
		{ContainerID: mod.ID, Name: "Retries", Type: model.ConstantDataType{Kind: "Integer"}},
	}
	got := &authCapture{stored: stored}
	mb := &mock.MockBackend{
		IsConnectedFunc:          func() bool { return true },
		ListModulesFunc:          func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListConstantsFunc:        func() ([]*model.Constant, error) { return consts, nil },
		ListAuthenticationsFunc:  func() ([]*model.Authentication, error) { return got.stored, nil },
		CreateAuthenticationFunc: func(a *model.Authentication) error { got.created = a; return nil },
		UpdateAuthenticationFunc: func(a *model.Authentication) error { got.updated = a; return nil },
		DeleteAuthenticationFunc: func(id string) error { got.deleted = id; return nil },
	}
	ctx, buf := newMockCtx(t, withBackend(mb), withHierarchy(h))
	return ctx, got, mod, buf
}

func storedBasic() *model.Authentication {
	a := &model.Authentication{
		Name: "AuthExample1", Kind: model.AuthenticationBasic, DetailsType: "Authentication$BasicAuthenticationDetails",
		DetailsID: "d1", Username: "AuthDoc.User", Password: "AuthDoc.Pass", ExportLevel: "Hidden",
	}
	a.ID = "a1"
	return a
}

func storedOAuth() *model.Authentication {
	a := &model.Authentication{
		Name: "AuthExample2", Kind: model.AuthenticationOAuthClientCredentials,
		DetailsType: "Authentication$OAuth20ClientCredentialsDetails", DetailsID: "d2",
		ClientID: "AuthDoc.Id", ClientSecret: "AuthDoc.Secret", TenantID: "AuthDoc.Tenant",
		TokenEndPoint: "AuthDoc.TokenUrl", Scopes: []string{"scope1", "scope2"}, GrantType: "ClientCredentials",
		Documentation: "Identity provider",
	}
	a.ID = "a2"
	return a
}

func runAuth(t *testing.T, ctx *ExecContext, src string) error {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs, src)
	}
	switch s := prog.Statements[0].(type) {
	case *ast.CreateAuthenticationStmt:
		return execCreateAuthentication(ctx, s)
	case *ast.DropAuthenticationStmt:
		return execDropAuthentication(ctx, s)
	}
	t.Fatalf("unexpected statement %T", prog.Statements[0])
	return nil
}

func TestDescribeAuthenticationPrintsRunnableMDL(t *testing.T) {
	for _, tc := range []struct {
		stored *model.Authentication
		want   string
	}{
		{storedBasic(), `create or modify authentication AuthDoc.AuthExample1 basic (
  Username: @AuthDoc.User,
  Password: @AuthDoc.Pass
);
`},
		{storedOAuth(), `/**
 * Identity provider
 */
create or modify authentication AuthDoc.AuthExample2 oauth client credentials (
  ClientId: @AuthDoc.Id,
  ClientSecret: @AuthDoc.Secret,
  TenantId: @AuthDoc.Tenant,
  TokenEndPoint: @AuthDoc.TokenUrl,
  Scopes: ('scope1', 'scope2')
);
`},
	} {
		ctx, _, _, buf := authCtxOut(t, tc.stored)
		if err := describeAuthentication(ctx, ast.QualifiedName{Module: "AuthDoc", Name: tc.stored.Name}); err != nil {
			t.Fatal(err)
		}
		if buf.String() != tc.want {
			t.Errorf("describe %s:\n%s\nwant:\n%s", tc.stored.Name, buf.String(), tc.want)
		}
		if _, errs := visitor.Build(buf.String()); len(errs) > 0 {
			t.Errorf("describe output does not parse: %v", errs)
		}
	}
}

// A detail type mxcli does not model is described as such, not as MDL that
// would replace it.
func TestDescribeAuthenticationUnsupportedDetailType(t *testing.T) {
	a := &model.Authentication{Name: "AuthCode", Kind: model.AuthenticationUnsupported, DetailsType: "Authentication$OAuth20AuthCodeDetails"}
	ctx, _, _, buf := authCtxOut(t, a)
	if err := describeAuthentication(ctx, ast.QualifiedName{Module: "AuthDoc", Name: "AuthCode"}); err != nil {
		t.Fatal(err)
	}
	if out := buf.String(); strings.Contains(out, "create") || !strings.Contains(out, "Authentication$OAuth20AuthCodeDetails") {
		t.Errorf("got:\n%s", out)
	}
}

func TestListAuthentications(t *testing.T) {
	ctx, _, _, buf := authCtxOut(t, storedBasic(), storedOAuth())
	if err := listAuthentications(ctx, ""); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"AuthDoc.AuthExample1", "Basic", "AuthDoc.AuthExample2", "OAuth client credentials", "(2 authentication(s))"} {
		if !strings.Contains(out, want) {
			t.Errorf("list output lacks %q:\n%s", want, out)
		}
	}
}

func TestCreateAuthenticationWritesConstants(t *testing.T) {
	ctx, got, mod := authCtx(t)
	err := runAuth(t, ctx, `create authentication AuthDoc.Idp oauth client credentials (
  ClientId: @AuthDoc.Id, ClientSecret: @AuthDoc.Secret, TenantId: @AuthDoc.Tenant,
  TokenEndPoint: @AuthDoc.TokenUrl, Scopes: ('read'),
);`)
	if err != nil {
		t.Fatal(err)
	}
	c := got.created
	if c == nil || c.Kind != model.AuthenticationOAuthClientCredentials || c.ContainerID != mod.ID {
		t.Fatalf("created %+v", c)
	}
	if c.ClientID != "AuthDoc.Id" || c.TokenEndPoint != "AuthDoc.TokenUrl" || !slices.Equal(c.Scopes, []string{"read"}) {
		t.Errorf("created %+v", c)
	}
}

// Every value must name an existing String constant.
func TestCreateAuthenticationChecksConstants(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{`create authentication AuthDoc.A basic (Username: @AuthDoc.Nobody, Password: @AuthDoc.Pass);`, "constant AuthDoc.Nobody does not exist"},
		{`create authentication AuthDoc.A basic (Username: @AuthDoc.Retries, Password: @AuthDoc.Pass);`, "AuthDoc.Retries is an Integer constant"},
		{`create authentication AuthDoc.A basic (Password: @AuthDoc.Pass);`, "basic authentication needs Username"},
		// mx check 11.18: CE0166 "The 'Tenant Id' property is required."
		{`create authentication AuthDoc.A oauth client credentials (ClientId: @AuthDoc.Id, ClientSecret: @AuthDoc.Secret, TokenEndPoint: @AuthDoc.TokenUrl);`, "oauth client credentials authentication needs TenantId"},
	} {
		ctx, got, _ := authCtx(t)
		err := runAuth(t, ctx, tc.src)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s\n  want %q, got %v", tc.src, tc.want, err)
		}
		if got.created != nil {
			t.Errorf("%s: written despite the error", tc.src)
		}
	}
}

// create or modify keeps the document's identity and what the statement does
// not state; a statement equal to the stored document changes nothing in it.
func TestCreateOrModifyAuthenticationKeepsIdentity(t *testing.T) {
	stored := storedBasic()
	stored.Excluded = true
	stored.Documentation = "kept"
	ctx, got, _ := authCtx(t, stored)
	if err := runAuth(t, ctx, `create or modify authentication AuthDoc.AuthExample1 basic (Username: @AuthDoc.Id, Password: @AuthDoc.Pass);`); err != nil {
		t.Fatal(err)
	}
	u := got.updated
	if u == nil || u.ID != "a1" || u.DetailsID != "d1" || !u.Excluded || u.Documentation != "kept" {
		t.Fatalf("updated %+v", u)
	}
	if u.Username != "AuthDoc.Id" || u.ExportLevel != "" {
		t.Errorf("username %q, export level %q (an unstated export level is left to the backend to keep)", u.Username, u.ExportLevel)
	}

	// Changing the detail type gives the details a new $ID.
	ctx, got, _ = authCtx(t, storedBasic())
	if err := runAuth(t, ctx, `create or modify authentication AuthDoc.AuthExample1 oauth client credentials (ClientId: @AuthDoc.Id, ClientSecret: @AuthDoc.Secret, TenantId: @AuthDoc.Tenant, TokenEndPoint: @AuthDoc.TokenUrl);`); err != nil {
		t.Fatal(err)
	}
	if u := got.updated; u == nil || u.Kind != model.AuthenticationOAuthClientCredentials || u.DetailsID != "" || u.ID != "a1" {
		t.Errorf("re-typed %+v", u)
	}
}

func TestCreateAuthenticationRefusesAnExistingOne(t *testing.T) {
	ctx, got, _ := authCtx(t, storedBasic())
	err := runAuth(t, ctx, `create authentication AuthDoc.AuthExample1 basic (Username: @AuthDoc.User, Password: @AuthDoc.Pass);`)
	if err == nil || !strings.Contains(err.Error(), "already exists") || got.updated != nil {
		t.Errorf("err %v, updated %+v", err, got.updated)
	}
}

func TestDropAuthentication(t *testing.T) {
	ctx, got, _ := authCtx(t, storedBasic())
	if err := runAuth(t, ctx, `drop authentication AuthDoc.AuthExample1;`); err != nil || got.deleted != "a1" {
		t.Errorf("err %v, deleted %q", err, got.deleted)
	}
	ctx, _, _ = authCtx(t)
	if err := runAuth(t, ctx, `drop authentication AuthDoc.Missing;`); err == nil {
		t.Error("dropping a missing authentication succeeded")
	}
}

func TestCreateAuthenticationIsGatedOn1118(t *testing.T) {
	prog, errs := visitor.Build(`create authentication AuthDoc.A basic (Username: @AuthDoc.User, Password: @AuthDoc.Pass);`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	var names []string
	for _, g := range statementVersionGates(prog.Statements[0]) {
		names = append(names, g.area+"/"+g.name)
	}
	if !slices.Equal(names, []string{"integration/authentication_document"}) {
		t.Errorf("gates %v", names)
	}
}
