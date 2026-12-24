// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

func TestCreateAuthenticationBasic(t *testing.T) {
	prog, errs := Build(`/** Orders API */
create or modify authentication AuthDoc.Api folder 'Auth' basic (
  Username: @AuthDoc.User,
  Password: @AuthDoc.Pass,
);`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	s := prog.Statements[0].(*ast.CreateAuthenticationStmt)
	if s.Name.String() != "AuthDoc.Api" || s.Kind != "Basic" || !s.CreateOrModify || s.Folder != "Auth" {
		t.Fatalf("got %+v", s)
	}
	if s.Username == nil || s.Username.String() != "AuthDoc.User" || s.Password == nil || s.Password.String() != "AuthDoc.Pass" {
		t.Errorf("credentials: %v / %v", s.Username, s.Password)
	}
	if s.Documentation != "Orders API" || !s.DocumentationSet {
		t.Errorf("documentation %q set=%v", s.Documentation, s.DocumentationSet)
	}
}

func TestCreateAuthenticationOAuthClientCredentials(t *testing.T) {
	prog, errs := Build(`create authentication AuthDoc.Idp oauth client credentials (
  ClientId: @AuthDoc.Id, ClientSecret: @AuthDoc.Secret, TenantId: @AuthDoc.Tenant,
  TokenEndPoint: @AuthDoc.TokenUrl, Scopes: ('scope1', 'scope2'), Audience: 'api://x',
);`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	s := prog.Statements[0].(*ast.CreateAuthenticationStmt)
	if s.Kind != "OAuthClientCredentials" || s.CreateOrModify {
		t.Fatalf("got %+v", s)
	}
	if s.TokenEndPoint == nil || s.TokenEndPoint.String() != "AuthDoc.TokenUrl" || s.TenantID == nil {
		t.Errorf("token end point %v tenant %v", s.TokenEndPoint, s.TenantID)
	}
	if !slices.Equal(s.Scopes, []string{"scope1", "scope2"}) || s.Audience != "api://x" {
		t.Errorf("scopes %q audience %q", s.Scopes, s.Audience)
	}
}

// R11: a key the detail type does not take, a repeated key, or a value of the
// wrong shape is an error.
func TestCreateAuthenticationKeyErrors(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{`create authentication M.A basic (User: @M.U, Password: @M.P);`, "did you mean 'Username'"},
		{`create authentication M.A basic (Username: @M.U, Scopes: ('a'));`, "has no property 'Scopes'"},
		{`create authentication M.A basic (Username: @M.U, username: @M.V, Password: @M.P);`, "sets Username twice"},
		{`create authentication M.A basic (Username: 'alice', Password: @M.P);`, "Username is a constant: write @Module.Constant"},
		{`create authentication M.A oauth client credentials (ClientId: @M.I, Scopes: 'a');`, "Scopes is a list: write ('a', 'b')"},
		{`create authentication M.A oauth client credentials (ClientId: @M.I, Audience: @M.X);`, "Audience is text"},
	} {
		_, errs := Build(tc.src)
		if len(errs) == 0 || !strings.Contains(fmt.Sprint(errs), tc.want) {
			t.Errorf("%s\n  want %q, got %v", tc.src, tc.want, errs)
		}
	}
}

func TestListDescribeDropAuthentication(t *testing.T) {
	prog, errs := Build(`list authentications in AuthDoc;
describe authentication AuthDoc.Api;
drop authentication if exists AuthDoc.Api;`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if s, ok := prog.Statements[0].(*ast.ShowStmt); !ok || s.ObjectType != ast.ShowAuthentications || s.InModule != "AuthDoc" {
		t.Errorf("list: %#v", prog.Statements[0])
	}
	if s, ok := prog.Statements[1].(*ast.DescribeStmt); !ok || s.ObjectType != ast.DescribeAuthentication || s.Name.String() != "AuthDoc.Api" {
		t.Errorf("describe: %#v", prog.Statements[1])
	}
	if s, ok := prog.Statements[2].(*ast.DropAuthenticationStmt); !ok || !s.IfExists || s.Name.String() != "AuthDoc.Api" {
		t.Errorf("drop: %#v", prog.Statements[2])
	}
}

// Get Authentication Data is an activity (ADR-0013): the verb, `$x =`, the
// document as the operand, and `on error`.
func TestGetAuthenticationDataStatement(t *testing.T) {
	prog, errs := Build(`create microflow M.F () begin
  $AuthenticationData = get authentication data AuthDoc.AuthExample2;
  @caption 'Fetch token'
  $Data2 = get authentication data AuthDoc.AuthExample1 on error continue;
end;`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	body := prog.Statements[0].(*ast.CreateMicroflowStmt).Body
	if len(body) != 2 {
		t.Fatalf("body has %d statements, want 2", len(body))
	}
	s, ok := body[0].(*ast.GetAuthenticationDataStmt)
	if !ok {
		t.Fatalf("statement 1 is %T", body[0])
	}
	if s.OutputVariable != "AuthenticationData" || s.Authentication.String() != "AuthDoc.AuthExample2" || s.ErrorHandling != nil {
		t.Errorf("statement 1: %+v", s)
	}
	s2 := body[1].(*ast.GetAuthenticationDataStmt)
	if s2.ErrorHandling == nil || s2.ErrorHandling.Type != ast.ErrorHandlingContinue {
		t.Errorf("statement 2 error handling: %+v", s2.ErrorHandling)
	}
	if s2.Annotations == nil || s2.Annotations.Caption != "Fetch token" {
		t.Errorf("statement 2 annotations: %+v", s2.Annotations)
	}

	// The output variable is required: Studio Pro stores one.
	if _, errs := Build(`create microflow M.F () begin get authentication data AuthDoc.A; end;`); len(errs) == 0 {
		t.Error("get authentication data without an output variable parsed")
	}
}
