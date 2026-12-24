// SPDX-License-Identifier: Apache-2.0

// Package executor — authentication documents (CREATE/DROP/LIST/DESCRIBE
// AUTHENTICATION, Mendix 11.18 beta).
//
// An authentication document holds one set of outbound credentials, every
// value a constant. Activities name the document instead of repeating the
// credentials (Get Authentication Data; Send Email can, too).
package executor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/model"
)

// findAuthentication returns the authentication document with the given
// module-qualified name.
func findAuthentication(ctx *ExecContext, moduleName, name string) *model.Authentication {
	all, err := ctx.Backend.ListAuthentications()
	if err != nil {
		return nil
	}
	h, err := getHierarchy(ctx)
	if err != nil {
		return nil
	}
	for _, a := range all {
		if !strings.EqualFold(a.Name, name) {
			continue
		}
		if strings.EqualFold(h.GetModuleName(h.FindModuleID(a.ContainerID)), moduleName) {
			return a
		}
	}
	return nil
}

// authenticationKindLabel is how list names a detail type.
func authenticationKindLabel(a *model.Authentication) string {
	switch a.Kind {
	case model.AuthenticationBasic:
		return "Basic"
	case model.AuthenticationOAuthClientCredentials:
		return "OAuth client credentials"
	default:
		return strings.TrimPrefix(a.DetailsType, "Authentication$") + " (not supported)"
	}
}

// listAuthentications handles LIST AUTHENTICATIONS [IN Module].
func listAuthentications(ctx *ExecContext, moduleName string) error {
	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	all, err := ctx.Backend.ListAuthentications()
	if err != nil {
		return mdlerrors.NewBackend("list authentications", err)
	}
	h, err := getHierarchy(ctx)
	if err != nil {
		return mdlerrors.NewBackend("build hierarchy", err)
	}
	type row struct{ qualified, kind, doc string }
	var rows []row
	for _, a := range all {
		mod := h.GetModuleName(h.FindModuleID(a.ContainerID))
		if moduleName != "" && !strings.EqualFold(mod, moduleName) {
			continue
		}
		rows = append(rows, row{mod + "." + a.Name, authenticationKindLabel(a), a.Documentation})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].qualified < rows[j].qualified })
	result := &TableResult{
		Columns: []string{"Authentication", "Type", "Documentation"},
		Summary: fmt.Sprintf("(%d authentication(s))", len(rows)),
	}
	for _, r := range rows {
		result.Rows = append(result.Rows, []any{r.qualified, r.kind, r.doc})
	}
	return writeResult(ctx, result)
}

// describeAuthentication handles DESCRIBE AUTHENTICATION, emitting the
// statement that recreates the document (R6), with no defaults (R12).
func describeAuthentication(ctx *ExecContext, name ast.QualifiedName) error {
	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	a := findAuthentication(ctx, name.Module, name.Name)
	if a == nil {
		return mdlerrors.NewNotFound("authentication", name.String())
	}
	w := ctx.Output
	if a.Kind == model.AuthenticationUnsupported {
		fmt.Fprintf(w, "-- authentication %s: its detail type %s is not supported by MDL; not executable\n", name.String(), a.DetailsType)
		return nil
	}
	if a.Documentation != "" {
		outputJavadocIndented(w, a.Documentation, "")
	}
	var props []string
	constant := func(key, value string) {
		if value != "" {
			props = append(props, fmt.Sprintf("%s: @%s", key, value))
		}
	}
	text := func(key, value string) {
		if value != "" {
			props = append(props, fmt.Sprintf("%s: '%s'", key, strings.ReplaceAll(value, "'", "''")))
		}
	}
	kind := "basic"
	switch a.Kind {
	case model.AuthenticationBasic:
		constant("Username", a.Username)
		constant("Password", a.Password)
	case model.AuthenticationOAuthClientCredentials:
		kind = "oauth client credentials"
		constant("ClientId", a.ClientID)
		constant("ClientSecret", a.ClientSecret)
		constant("TenantId", a.TenantID)
		constant("TokenEndPoint", a.TokenEndPoint)
		if len(a.Scopes) > 0 {
			quoted := make([]string, len(a.Scopes))
			for i, s := range a.Scopes {
				quoted[i] = "'" + strings.ReplaceAll(s, "'", "''") + "'"
			}
			props = append(props, "Scopes: ("+strings.Join(quoted, ", ")+")")
		}
		text("Audience", a.Audience)
		text("ProviderName", a.ProviderName)
		text("WellKnownEndPoint", a.WellKnownEndPoint)
	}
	if lvl := a.ExportLevel; lvl != "" && lvl != "Hidden" && !moduleStoresOnlyAPI(ctx, a.ContainerID) {
		props = append(props, "ExportLevel: "+lvl)
	}
	fmt.Fprintf(w, "create or modify authentication %s%s %s (\n", name.String(), describeFolderClause(ctx, a.ContainerID), kind)
	fmt.Fprintf(w, "  %s\n);\n", strings.Join(props, ",\n  "))
	return nil
}

// execCreateAuthentication handles CREATE [OR MODIFY] AUTHENTICATION.
func execCreateAuthentication(ctx *ExecContext, s *ast.CreateAuthenticationStmt) error {
	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}
	if err := checkVersionGates(ctx, s); err != nil {
		return err
	}
	a, err := authenticationFromStmt(ctx, s)
	if err != nil {
		return err
	}

	module, err := findOrCreateModule(ctx, s.Name.Module)
	if err != nil {
		return err
	}
	existing := findAuthentication(ctx, s.Name.Module, s.Name.Name)
	if existing != nil && !s.CreateOrModify {
		return mdlerrors.NewAlreadyExists("authentication", s.Name.String())
	}
	var existingContainer model.ID
	if existing != nil {
		existingContainer = existing.ContainerID
	}
	containerID, err := containerForDocument(ctx, module.ID, s.Folder, existingContainer)
	if err != nil {
		return err
	}
	a.ContainerID = containerID

	if existing != nil {
		a.ID = existing.ID
		a.Excluded = existing.Excluded
		a.Documentation = carriedDocumentation(s.DocumentationSet, s.Documentation, existing.Documentation)
		// The details part keeps its $ID while it stays the same type; a new
		// type is a new part.
		if existing.Kind == a.Kind {
			a.DetailsID = existing.DetailsID
		}
		if err := ctx.Backend.UpdateAuthentication(a); err != nil {
			return mdlerrors.NewBackend("update authentication", err)
		}
		if _, err := applyDocumentFolder(ctx, a.ID, existingContainer, containerID); err != nil {
			return err
		}
		ctx.ReportMutation("Modified", "authentication: %s", s.Name.String())
		return nil
	}
	if err := ctx.Backend.CreateAuthentication(a); err != nil {
		return mdlerrors.NewBackend("create authentication", err)
	}
	fmt.Fprintf(ctx.Output, "Created authentication: %s\n", s.Name.String())
	return nil
}

// authenticationFromStmt builds the document a statement describes, checking
// that every value names an existing String constant and that the values
// Mendix needs are there.
func authenticationFromStmt(ctx *ExecContext, s *ast.CreateAuthenticationStmt) (*model.Authentication, error) {
	if err := validateEnumProperty("ExportLevel", s.ExportLevel, []string{"Hidden", "API"}); err != nil {
		return nil, err
	}
	a := &model.Authentication{
		Name:              s.Name.Name,
		Documentation:     s.Documentation,
		ExportLevel:       s.ExportLevel,
		Kind:              model.AuthenticationKind(s.Kind),
		Scopes:            s.Scopes,
		Audience:          s.Audience,
		ProviderName:      s.ProviderName,
		WellKnownEndPoint: s.WellKnownEndPoint,
	}
	consts, err := ctx.Backend.ListConstants()
	if err != nil {
		return nil, mdlerrors.NewBackend("list constants", err)
	}
	h, err := getHierarchy(ctx)
	if err != nil {
		return nil, mdlerrors.NewBackend("build hierarchy", err)
	}
	resolve := func(key string, qn *ast.QualifiedName) (string, error) {
		if qn == nil {
			return "", nil
		}
		for _, c := range consts {
			if !strings.EqualFold(c.Name, qn.Name) || !strings.EqualFold(h.GetModuleName(h.FindModuleID(c.ContainerID)), qn.Module) {
				continue
			}
			if c.Type.Kind != "String" {
				return "", mdlerrors.NewValidation(fmt.Sprintf(
					"authentication %s: %s: %s is %s %s constant; an authentication document reads only String constants",
					s.Name, key, qn, article(c.Type.Kind), c.Type.Kind))
			}
			return qn.String(), nil
		}
		return "", mdlerrors.NewValidation(fmt.Sprintf("authentication %s: %s: constant %s does not exist", s.Name, key, qn))
	}
	type field struct {
		key string
		qn  *ast.QualifiedName
		dst *string
	}
	var fields []field
	var required []string
	switch a.Kind {
	case model.AuthenticationBasic:
		fields = []field{{"Username", s.Username, &a.Username}, {"Password", s.Password, &a.Password}}
		required = []string{"Username", "Password"}
	case model.AuthenticationOAuthClientCredentials:
		fields = []field{
			{"ClientId", s.ClientID, &a.ClientID}, {"ClientSecret", s.ClientSecret, &a.ClientSecret},
			{"TenantId", s.TenantID, &a.TenantID}, {"TokenEndPoint", s.TokenEndPoint, &a.TokenEndPoint},
		}
		// mx check 11.18 requires TenantId too (CE0166).
		required = []string{"ClientId", "ClientSecret", "TenantId", "TokenEndPoint"}
	default:
		return nil, mdlerrors.NewValidation("authentication " + s.Name.String() + ": unknown detail type " + s.Kind)
	}
	for _, f := range fields {
		v, err := resolve(f.key, f.qn)
		if err != nil {
			return nil, err
		}
		*f.dst = v
	}
	var missing []string
	for _, key := range required {
		for _, f := range fields {
			if f.key == key && *f.dst == "" {
				missing = append(missing, key)
			}
		}
	}
	if len(missing) > 0 {
		label := "basic"
		if a.Kind == model.AuthenticationOAuthClientCredentials {
			label = "oauth client credentials"
		}
		return nil, mdlerrors.NewValidation(fmt.Sprintf("authentication %s: %s authentication needs %s", s.Name, label, strings.Join(missing, ", ")))
	}
	return a, nil
}

func article(word string) string {
	if word != "" && strings.ContainsRune("AEIOUaeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}

// execDropAuthentication handles DROP AUTHENTICATION Module.Name.
func execDropAuthentication(ctx *ExecContext, s *ast.DropAuthenticationStmt) error {
	if !ctx.Connected() {
		return mdlerrors.NewNotConnected()
	}
	if !ctx.ConnectedForWrite() {
		return mdlerrors.NewNotConnectedWrite()
	}
	existing := findAuthentication(ctx, s.Name.Module, s.Name.Name)
	if existing == nil {
		return mdlerrors.NewNotFound("authentication", s.Name.String())
	}
	if err := ctx.Backend.DeleteAuthentication(string(existing.ID)); err != nil {
		return mdlerrors.NewBackend("drop authentication", err)
	}
	fmt.Fprintf(ctx.Output, "Dropped authentication: %s\n", s.Name.String())
	return nil
}
