// SPDX-License-Identifier: Apache-2.0

package mock

import (
	"fmt"

	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

func (m *MockBackend) ListImportMappings() ([]*model.ImportMapping, error) {
	if m.ListImportMappingsFunc != nil {
		return m.ListImportMappingsFunc()
	}
	return nil, nil
}

func (m *MockBackend) GetImportMappingByQualifiedName(moduleName, name string) (*model.ImportMapping, error) {
	if m.GetImportMappingByQualifiedNameFunc != nil {
		return m.GetImportMappingByQualifiedNameFunc(moduleName, name)
	}
	return nil, nil
}

func (m *MockBackend) CreateImportMapping(im *model.ImportMapping) error {
	if m.CreateImportMappingFunc != nil {
		return m.CreateImportMappingFunc(im)
	}
	return nil
}

func (m *MockBackend) UpdateImportMapping(im *model.ImportMapping) error {
	if m.UpdateImportMappingFunc != nil {
		return m.UpdateImportMappingFunc(im)
	}
	return nil
}

func (m *MockBackend) DeleteImportMapping(id model.ID) error {
	if m.DeleteImportMappingFunc != nil {
		return m.DeleteImportMappingFunc(id)
	}
	return nil
}

func (m *MockBackend) MoveImportMapping(im *model.ImportMapping) error {
	if m.MoveImportMappingFunc != nil {
		return m.MoveImportMappingFunc(im)
	}
	return nil
}

func (m *MockBackend) ListExportMappings() ([]*model.ExportMapping, error) {
	if m.ListExportMappingsFunc != nil {
		return m.ListExportMappingsFunc()
	}
	return nil, nil
}

func (m *MockBackend) GetExportMappingByQualifiedName(moduleName, name string) (*model.ExportMapping, error) {
	if m.GetExportMappingByQualifiedNameFunc != nil {
		return m.GetExportMappingByQualifiedNameFunc(moduleName, name)
	}
	return nil, nil
}

func (m *MockBackend) CreateExportMapping(em *model.ExportMapping) error {
	if m.CreateExportMappingFunc != nil {
		return m.CreateExportMappingFunc(em)
	}
	return nil
}

func (m *MockBackend) UpdateExportMapping(em *model.ExportMapping) error {
	if m.UpdateExportMappingFunc != nil {
		return m.UpdateExportMappingFunc(em)
	}
	return nil
}

func (m *MockBackend) DeleteExportMapping(id model.ID) error {
	if m.DeleteExportMappingFunc != nil {
		return m.DeleteExportMappingFunc(id)
	}
	return nil
}

func (m *MockBackend) MoveExportMapping(em *model.ExportMapping) error {
	if m.MoveExportMappingFunc != nil {
		return m.MoveExportMappingFunc(em)
	}
	return nil
}

// ListXmlSchemas errors when unconfigured, per the backend-mock convention.
// That is also the SAFE default here: resolveXmlSchemaSource treats a backend
// that cannot list as "take the name at face value", so a test that does not
// care about XML schemas keeps working rather than having its mapping refused.
func (m *MockBackend) ListXmlSchemas() ([]*types.XmlSchema, error) {
	if m.ListXmlSchemasFunc != nil {
		return m.ListXmlSchemasFunc()
	}
	return nil, fmt.Errorf("MockBackend.ListXmlSchemas not configured")
}

func (m *MockBackend) CreateXmlSchema(xs *types.XmlSchema) error {
	if m.CreateXmlSchemaFunc != nil {
		return m.CreateXmlSchemaFunc(xs)
	}
	return fmt.Errorf("MockBackend.CreateXmlSchema not configured")
}

func (m *MockBackend) UpdateXmlSchema(xs *types.XmlSchema) error {
	if m.UpdateXmlSchemaFunc != nil {
		return m.UpdateXmlSchemaFunc(xs)
	}
	return fmt.Errorf("MockBackend.UpdateXmlSchema not configured")
}

func (m *MockBackend) DeleteXmlSchema(id string) error {
	if m.DeleteXmlSchemaFunc != nil {
		return m.DeleteXmlSchemaFunc(id)
	}
	return fmt.Errorf("MockBackend.DeleteXmlSchema not configured")
}

func (m *MockBackend) ListJsonStructures() ([]*types.JsonStructure, error) {
	if m.ListJsonStructuresFunc != nil {
		return m.ListJsonStructuresFunc()
	}
	return nil, nil
}

func (m *MockBackend) GetJsonStructureByQualifiedName(moduleName, name string) (*types.JsonStructure, error) {
	if m.GetJsonStructureByQualifiedNameFunc != nil {
		return m.GetJsonStructureByQualifiedNameFunc(moduleName, name)
	}
	return nil, nil
}

func (m *MockBackend) CreateJsonStructure(js *types.JsonStructure) error {
	if m.CreateJsonStructureFunc != nil {
		return m.CreateJsonStructureFunc(js)
	}
	return nil
}

func (m *MockBackend) UpdateJsonStructure(js *types.JsonStructure) error {
	if m.UpdateJsonStructureFunc != nil {
		return m.UpdateJsonStructureFunc(js)
	}
	return fmt.Errorf("MockBackend.UpdateJsonStructure not configured")
}

func (m *MockBackend) DeleteJsonStructure(id string) error {
	if m.DeleteJsonStructureFunc != nil {
		return m.DeleteJsonStructureFunc(id)
	}
	return nil
}

// ListMessageDefinitionCollections returns the configured collections.
func (m *MockBackend) CreateMessageDefinitionCollection(c *model.MessageDefinitionCollection) error {
	if m.CreateMessageDefinitionCollectionFunc != nil {
		return m.CreateMessageDefinitionCollectionFunc(c)
	}
	return fmt.Errorf("MockBackend.CreateMessageDefinitionCollection not configured")
}

func (m *MockBackend) UpdateMessageDefinitionCollection(c *model.MessageDefinitionCollection) error {
	if m.UpdateMessageDefinitionCollectionFunc != nil {
		return m.UpdateMessageDefinitionCollectionFunc(c)
	}
	return fmt.Errorf("MockBackend.UpdateMessageDefinitionCollection not configured")
}

func (m *MockBackend) DeleteMessageDefinitionCollection(id string) error {
	if m.DeleteMessageDefinitionCollectionFunc != nil {
		return m.DeleteMessageDefinitionCollectionFunc(id)
	}
	return fmt.Errorf("MockBackend.DeleteMessageDefinitionCollection not configured")
}

func (m *MockBackend) ListMessageDefinitionCollections() ([]*model.MessageDefinitionCollection, error) {
	if m.ListMessageDefinitionCollectionsFunc != nil {
		return m.ListMessageDefinitionCollectionsFunc()
	}
	return nil, fmt.Errorf("MockBackend.ListMessageDefinitionCollections not configured")
}

// ListMessageDefinitionDocuments returns the configured MessageDefinition2
// documents; none when unconfigured.
func (m *MockBackend) ListMessageDefinitionDocuments() ([]*model.MessageDefinitionDocument, error) {
	if m.ListMessageDefinitionDocumentsFunc != nil {
		return m.ListMessageDefinitionDocumentsFunc()
	}
	return nil, nil
}

func (m *MockBackend) CreateMessageDefinitionDocument(d *model.MessageDefinitionDocument) error {
	if m.CreateMessageDefinitionDocumentFunc != nil {
		return m.CreateMessageDefinitionDocumentFunc(d)
	}
	return fmt.Errorf("MockBackend.CreateMessageDefinitionDocument not configured")
}

func (m *MockBackend) UpdateMessageDefinitionDocument(d *model.MessageDefinitionDocument) error {
	if m.UpdateMessageDefinitionDocumentFunc != nil {
		return m.UpdateMessageDefinitionDocumentFunc(d)
	}
	return fmt.Errorf("MockBackend.UpdateMessageDefinitionDocument not configured")
}

func (m *MockBackend) DeleteMessageDefinitionDocument(id string) error {
	if m.DeleteMessageDefinitionDocumentFunc != nil {
		return m.DeleteMessageDefinitionDocumentFunc(id)
	}
	return fmt.Errorf("MockBackend.DeleteMessageDefinitionDocument not configured")
}
