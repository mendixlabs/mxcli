// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/grammar/parser"
)

// The keys of each authentication detail type, in Studio Pro's property names
// (the document's own keys come first). Each key takes one value shape.
var (
	authenticationBasicKeys       = []string{"Username", "Password", "ExportLevel"}
	authenticationClientCredsKeys = []string{
		"ClientId", "ClientSecret", "TenantId", "TokenEndPoint", "Scopes",
		"Audience", "ProviderName", "WellKnownEndPoint", "ExportLevel",
	}
)

// authenticationKeyShape is the value each key takes.
var authenticationKeyShape = map[string]string{
	"Username": "constant", "Password": "constant",
	"ClientId": "constant", "ClientSecret": "constant", "TenantId": "constant", "TokenEndPoint": "constant",
	"Scopes":   "list",
	"Audience": "text", "ProviderName": "text", "WellKnownEndPoint": "text",
	"ExportLevel": "word",
}

// ExitCreateAuthenticationStatement builds CREATE [OR MODIFY] AUTHENTICATION.
func (b *Builder) ExitCreateAuthenticationStatement(ctx *parser.CreateAuthenticationStatementContext) {
	stmt := &ast.CreateAuthenticationStmt{Name: buildQualifiedName(ctx.QualifiedName())}
	stmt.Documentation, stmt.DocumentationSet = findDocComment(ctx)
	if lit := ctx.STRING_LITERAL(); lit != nil {
		stmt.Folder = unquoteStringLit(lit)
	}
	if createStmt := findParentCreateStatement(ctx); createStmt != nil {
		if createStmt.OR() != nil && (createStmt.MODIFY() != nil || createStmt.REPLACE() != nil) {
			stmt.CreateOrModify = true
		}
	}

	details, ok := ctx.AuthenticationDetails().(*parser.AuthenticationDetailsContext)
	if !ok || details == nil {
		return
	}
	keys := authenticationBasicKeys
	stmt.Kind = "Basic"
	if details.OAUTH() != nil {
		keys = authenticationClientCredsKeys
		stmt.Kind = "OAuthClientCredentials"
	}
	what := "authentication " + stmt.Name.String()

	props, ok := details.AuthenticationProperties().(*parser.AuthenticationPropertiesContext)
	if !ok || props == nil {
		b.statements = append(b.statements, stmt)
		return
	}
	seen := map[string]bool{}
	for _, p := range props.AllAuthenticationProperty() {
		pc, ok := p.(*parser.AuthenticationPropertyContext)
		if !ok || pc == nil || pc.IdentifierOrKeyword(0) == nil {
			continue
		}
		line := pc.GetStart().GetLine()
		key := identifierOrKeywordText(pc.IdentifierOrKeyword(0))
		canonical := canonicalKey(key, keys)
		if canonical == "" {
			b.addError(unknownKeyError(line, what, key, keys))
			continue
		}
		if seen[canonical] {
			b.addError(fmt.Errorf("line %d: %s sets %s twice", line, what, canonical))
			continue
		}
		seen[canonical] = true

		shape := authenticationPropertyShape(pc)
		if want := authenticationKeyShape[canonical]; shape != want {
			b.addError(fmt.Errorf("line %d: %s: %s", line, what, authenticationShapeHint(canonical, want)))
			continue
		}
		switch shape {
		case "constant":
			qn := buildQualifiedName(pc.QualifiedName())
			setAuthenticationConstant(stmt, canonical, &qn)
		case "list":
			stmt.Scopes = []string{}
			for _, s := range pc.AllSTRING_LITERAL() {
				stmt.Scopes = append(stmt.Scopes, unquoteStringLit(s))
			}
		case "text":
			v := unquoteStringLit(pc.STRING_LITERAL(0))
			switch canonical {
			case "Audience":
				stmt.Audience = v
			case "ProviderName":
				stmt.ProviderName = v
			case "WellKnownEndPoint":
				stmt.WellKnownEndPoint = v
			}
		case "word":
			stmt.ExportLevel = identifierOrKeywordText(pc.IdentifierOrKeyword(1))
		}
	}
	b.statements = append(b.statements, stmt)
}

// authenticationPropertyShape reports which value form a property was written in.
func authenticationPropertyShape(pc *parser.AuthenticationPropertyContext) string {
	switch {
	case pc.AT() != nil:
		return "constant"
	case pc.LPAREN() != nil:
		return "list"
	case pc.STRING_LITERAL(0) != nil:
		return "text"
	default:
		return "word"
	}
}

func authenticationShapeHint(key, shape string) string {
	switch shape {
	case "constant":
		return key + " is a constant: write @Module.Constant (Studio Pro stores only a constant here)"
	case "list":
		return key + " is a list: write ('a', 'b')"
	case "text":
		return key + " is text: write '…'"
	default:
		return key + " takes Hidden or API"
	}
}

func setAuthenticationConstant(stmt *ast.CreateAuthenticationStmt, key string, qn *ast.QualifiedName) {
	switch strings.ToLower(key) {
	case "username":
		stmt.Username = qn
	case "password":
		stmt.Password = qn
	case "clientid":
		stmt.ClientID = qn
	case "clientsecret":
		stmt.ClientSecret = qn
	case "tenantid":
		stmt.TenantID = qn
	case "tokenendpoint":
		stmt.TokenEndPoint = qn
	}
}
