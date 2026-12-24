// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/authentications"
	"github.com/mendixlabs/mxcli/model"
)

// authenticationConstantRef is one authentication → constant edge, held until
// buildReferences.
type authenticationConstantRef struct{ owner, qualifiedName, moduleName, constant string }

// buildAuthentications catalogs Authentication$Authentication units (Mendix
// 11.18). It decodes with the codec the writers use: modelsdk/gen types the
// scopes as a string, and reading the stored list through it gives "".
func (b *Builder) buildAuthentications() error {
	units, err := b.lister().ListRawUnitsByType(authentications.TypeName)
	if err != nil {
		return err
	}
	stmt, err := b.tx.Prepare(
		`INSERT INTO authentications_data
		 (Id, Name, QualifiedName, ModuleName, Folder, Description, AuthenticationType,
		  Scopes, ExportLevel, Excluded, ProjectId, SnapshotId)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()

	projectID, snapshotID := b.snapshotMeta()
	count := 0
	for _, u := range units {
		if !b.own(string(u.ID)) {
			continue
		}
		a, err := authentications.Parse(u.Contents, model.ID(u.ID), model.ID(u.ContainerID))
		if err != nil || a.Name == "" {
			continue
		}
		moduleName := b.hierarchy.getModuleName(b.hierarchy.findModuleID(u.ContainerID))
		qualifiedName := moduleName + "." + a.Name
		kind := string(a.Kind)
		if a.Kind == model.AuthenticationUnsupported {
			kind = strings.TrimPrefix(a.DetailsType, "Authentication$")
		}
		if _, err := stmt.Exec(
			string(u.ID), a.Name, qualifiedName, moduleName,
			b.hierarchy.buildFolderPath(u.ContainerID), a.Documentation, kind,
			strings.Join(a.Scopes, " "), a.ExportLevel, boolToInt(a.Excluded), projectID, snapshotID,
		); err != nil {
			return err
		}
		for _, c := range []string{a.Username, a.Password, a.ClientID, a.ClientSecret, a.TenantID, a.TokenEndPoint} {
			if c != "" {
				b.authenticationRefs = append(b.authenticationRefs, authenticationConstantRef{string(u.ID), qualifiedName, moduleName, c})
			}
		}
		count++
	}
	b.disown()
	b.report("Authentications", count)
	return nil
}

// extractAuthenticationRefs emits one `read` edge per constant an
// authentication document reads. Without it a constant used only for
// credentials has no reader, and dropping it breaks the document silently.
func (b *Builder) extractAuthenticationRefs(stmt *Stmt, projectID, snapshotID string) int {
	defer b.disown()
	count := 0
	for _, r := range b.authenticationRefs {
		b.as(r.owner)
		if _, err := stmt.Exec(
			RefObjectAuthentication, "", r.qualifiedName,
			RefObjectConstant, "", r.constant,
			RefKindRead, r.moduleName, projectID, snapshotID,
		); err == nil {
			count++
		}
	}
	return count
}
