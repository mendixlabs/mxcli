// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/mdl/xmlschemas"
	"github.com/mendixlabs/mxcli/model"
	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
)

// XML schemas. Read and written as raw BSON through mdl/xmlschemas rather than
// through modelsdk/gen, whose generated type stores the .xsd under the wrong
// key and type name — see that package's doc comment.

// ListXmlSchemas reads every XmlSchemas$XmlSchema unit, the .xsd text included.
func (b *Backend) ListXmlSchemas() ([]*types.XmlSchema, error) {
	units, err := b.reader.ListRawUnitsByType(xmlschemas.TypeName)
	if err != nil {
		return nil, err
	}
	out := make([]*types.XmlSchema, 0, len(units))
	for _, u := range units {
		xs, err := xmlschemas.Parse(u.Contents, model.ID(u.ID), model.ID(u.ContainerID))
		if err != nil {
			return nil, err
		}
		xs.Module = b.moduleNameFor(xs.ID)
		out = append(out, xs)
	}
	return out, nil
}

// CreateXmlSchema inserts a new XML schema document.
func (b *Backend) CreateXmlSchema(xs *types.XmlSchema) error {
	if xs == nil {
		return fmt.Errorf("CreateXmlSchema: nil xml schema")
	}
	if b.writer == nil {
		return fmt.Errorf("CreateXmlSchema: not connected for writing")
	}
	if xs.ID == "" {
		xs.ID = model.ID(mmpr.GenerateID())
	}
	contents, err := xmlschemas.Serialize(xs)
	if err != nil {
		return err
	}
	return b.writer.InsertUnit(string(xs.ID), string(xs.ContainerID), "Documents", xmlschemas.TypeName, contents)
}

// UpdateXmlSchema rewrites an existing XML schema in place (CREATE OR MODIFY).
func (b *Backend) UpdateXmlSchema(xs *types.XmlSchema) error {
	if xs == nil {
		return fmt.Errorf("UpdateXmlSchema: nil xml schema")
	}
	if b.writer == nil {
		return fmt.Errorf("UpdateXmlSchema: not connected for writing")
	}
	contents, err := xmlschemas.Serialize(xs)
	if err != nil {
		return err
	}
	// MDL has no export-level spelling for an XML schema (#816).
	contents, err = b.keepStoredExportLevel(string(xs.ID), contents)
	if err != nil {
		return fmt.Errorf("UpdateXmlSchema: %w", err)
	}
	return b.writer.UpdateRawUnit(string(xs.ID), contents)
}

// DeleteXmlSchema removes an XML schema unit by ID.
func (b *Backend) DeleteXmlSchema(id string) error {
	if b.writer == nil {
		return fmt.Errorf("DeleteXmlSchema: not connected for writing")
	}
	return b.writer.DeleteUnit(id)
}
