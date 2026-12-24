// SPDX-License-Identifier: Apache-2.0

package ast

// CreateAuthenticationStmt is CREATE [OR MODIFY] AUTHENTICATION Module.Name
// <kind> ( … ) — an Authentication$Authentication document (Mendix 11.18).
type CreateAuthenticationStmt struct {
	CreateGuard
	Name             QualifiedName
	Folder           string
	Documentation    string
	DocumentationSet bool
	// Kind is "Basic" or "OAuthClientCredentials" (model.AuthenticationKind).
	Kind string
	// Values by key, after the visitor's key check.
	Username, Password                              *QualifiedName
	ClientID, ClientSecret, TenantID, TokenEndPoint *QualifiedName
	Scopes                                          []string
	Audience, ProviderName, WellKnownEndPoint       string
	ExportLevel                                     string
	CreateOrModify                                  bool
}

func (s *CreateAuthenticationStmt) isStatement() {}

// DropAuthenticationStmt is DROP AUTHENTICATION [IF EXISTS] Module.Name.
type DropAuthenticationStmt struct {
	DropGuard
	Name QualifiedName
}

func (s *DropAuthenticationStmt) isStatement() {}
