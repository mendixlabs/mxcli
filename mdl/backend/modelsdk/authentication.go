// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"fmt"

	auth "github.com/mendixlabs/mxcli/mdl/authentications"
	"github.com/mendixlabs/mxcli/model"
	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
)

// Authentication documents. Read and written as raw BSON through
// mdl/authentications rather than through modelsdk/gen, whose generated type
// reads the stored Scopes list as an empty string — see that package's doc
// comment.

func (b *Backend) ListAuthentications() ([]*model.Authentication, error) {
	units, err := b.reader.ListRawUnitsByType(auth.TypeName)
	if err != nil {
		return nil, err
	}
	out := make([]*model.Authentication, 0, len(units))
	for _, u := range units {
		a, err := auth.Parse(u.Contents, model.ID(u.ID), model.ID(u.ContainerID))
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func (b *Backend) CreateAuthentication(a *model.Authentication) error {
	if a == nil {
		return fmt.Errorf("CreateAuthentication: nil authentication")
	}
	if b.writer == nil {
		return fmt.Errorf("CreateAuthentication: not connected for writing")
	}
	if a.ID == "" {
		a.ID = model.ID(mmpr.GenerateID())
	}
	contents, err := auth.Serialize(a)
	if err != nil {
		return err
	}
	return b.writer.InsertUnit(string(a.ID), string(a.ContainerID), "Documents", auth.TypeName, contents)
}

func (b *Backend) UpdateAuthentication(a *model.Authentication) error {
	if a == nil {
		return fmt.Errorf("UpdateAuthentication: nil authentication")
	}
	if b.writer == nil {
		return fmt.Errorf("UpdateAuthentication: not connected for writing")
	}
	contents, err := auth.Serialize(a)
	if err != nil {
		return err
	}
	// An ExportLevel the statement did not author is kept (#816).
	contents, err = b.keepStoredExportLevelUnlessSet(string(a.ID), a.ExportLevel, contents)
	if err != nil {
		return fmt.Errorf("UpdateAuthentication: %w", err)
	}
	return b.writer.UpdateRawUnit(string(a.ID), contents)
}

func (b *Backend) DeleteAuthentication(id string) error {
	if b.writer == nil {
		return fmt.Errorf("DeleteAuthentication: not connected for writing")
	}
	return b.writer.DeleteUnit(id)
}
