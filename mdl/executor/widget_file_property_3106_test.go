// SPDX-License-Identifier: Apache-2.0

// A pluggable widget's own `file`-typed property (ako/mxcli#3106, the
// Marketplace Document Viewer's `file`).
//
// Reported: inside a data view over `Docs.Attachment extends
// System.FileDocument`, `documentviewer viewer (file: $currentObject)` drew
// MDL-WIDGET06 "recognized but not yet persisted", nothing reached the model,
// and `mx check` failed with CE0642 "Property 'Document' is required.".
// Studio Pro stores the property as the WidgetValue's EntityRef, a
// DirectEntityRef to the data view's entity — the image property's shape.
package executor

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
	"github.com/mendixlabs/mxcli/sdk/widgets/mpk"
)

func documentViewerLikeMPK() *mpk.WidgetDefinition {
	return &mpk.WidgetDefinition{
		ID: "com.mendix.widget.web.documentviewer.DocumentViewer", Name: "Document Viewer", IsPluggable: true,
		Properties: []mpk.PropertyDef{
			{Key: "file", Type: "file", Required: true},
		},
	}
}

// fileEngine builds inside a data view over contextEntity: Docs.Attachment
// specializes System.FileDocument, Docs.Note does not.
func fileEngine(t *testing.T, contextEntity string) *PluggableWidgetEngine {
	t.Helper()
	mod := &model.Module{BaseElement: model.BaseElement{ID: model.ID("mod-docs")}, Name: "Docs"}
	b := &mock.MockBackend{
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListDomainModelsFunc: func() ([]*domainmodel.DomainModel, error) {
			return []*domainmodel.DomainModel{{
				BaseElement: model.BaseElement{ID: model.ID("dm-docs")},
				ContainerID: mod.ID,
				Entities: []*domainmodel.Entity{
					{BaseElement: model.BaseElement{ID: model.ID("e-att")}, Name: "Attachment",
						GeneralizationRef: "System.FileDocument"},
					{BaseElement: model.BaseElement{ID: model.ID("e-note")}, Name: "Note"},
				},
			}}, nil
		},
	}
	pb := &pageBuilder{
		backend:          b,
		entityContext:    contextEntity,
		paramEntityNames: map[string]string{},
		widgetScope:      map[string]model.ID{},
	}
	e := NewPluggableWidgetEngine(b, pb)
	pb.pluggableEngine = e
	return e
}

func documentViewerWidget(t *testing.T, value string) *ast.WidgetV3 {
	t.Helper()
	src := "create page Docs.P (Title: 'T') {\n  pluggablewidget 'com.mendix.widget.web.documentviewer.DocumentViewer' viewer (file: " + value + ")\n}"
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	return prog.Statements[0].(*ast.CreatePageStmtV3).Widgets[0]
}

func TestGenerateDefJSON_FilePropertyIsMapped(t *testing.T) {
	def := GenerateDefJSON(documentViewerLikeMPK(), "DOCUMENTVIEWER")
	m, ok := mappingFor(def, "file")
	if !ok {
		t.Fatal("file: no mapping — an unmapped key is dropped on write (MDL-WIDGET06)")
	}
	if m.Operation != "file" {
		t.Errorf("file: operation %q, want file", m.Operation)
	}
	for _, k := range def.KnownProperties {
		if strings.EqualFold(k, "file") {
			t.Error("file is still listed as known-but-unmapped (MDL-WIDGET06 would warn it is dropped)")
		}
	}
}

// fileEntityBuilder records SetImageEntity: the file property is stored in the
// image property's shape.
type fileEntityBuilder struct {
	backend.WidgetObjectBuilder
	entities map[string]string
}

func (b *fileEntityBuilder) SetImageEntity(key, entity string) {
	if b.entities == nil {
		b.entities = map[string]string{}
	}
	b.entities[key] = entity
}

func TestFileProperty_CurrentObjectBindsTheContextEntity(t *testing.T) {
	def := GenerateDefJSON(documentViewerLikeMPK(), "DOCUMENTVIEWER")
	m, ok := mappingFor(def, "file")
	if !ok {
		t.Fatal("file: no mapping")
	}
	e := fileEngine(t, "Docs.Attachment")
	ctx, err := e.resolveMapping(m, documentViewerWidget(t, "$currentObject"))
	if err != nil {
		t.Fatalf("resolveMapping: %v", err)
	}
	b := &fileEntityBuilder{}
	if err := e.applyOperation(b, m.Operation, "file", ctx); err != nil {
		t.Fatalf("applyOperation: %v", err)
	}
	if got := b.entities["file"]; got != "Docs.Attachment" {
		t.Errorf("file bound to %q, want Docs.Attachment", got)
	}
}

func TestFileProperty_NonFileEntityIsRefused(t *testing.T) {
	def := GenerateDefJSON(documentViewerLikeMPK(), "DOCUMENTVIEWER")
	m, _ := mappingFor(def, "file")
	e := fileEngine(t, "Docs.Note")
	_, err := e.resolveMapping(m, documentViewerWidget(t, "$currentObject"))
	if err == nil || !strings.Contains(err.Error(), "System.FileDocument") {
		t.Fatalf("err = %v, want a refusal naming System.FileDocument", err)
	}
}

func TestFileProperty_QuotedValueIsRefused(t *testing.T) {
	def := GenerateDefJSON(documentViewerLikeMPK(), "DOCUMENTVIEWER")
	m, _ := mappingFor(def, "file")
	e := fileEngine(t, "Docs.Attachment")
	_, err := e.resolveMapping(m, documentViewerWidget(t, "'Docs.Attachment'"))
	if err == nil || !strings.Contains(err.Error(), "$currentObject") {
		t.Fatalf("err = %v, want a refusal pointing at $currentObject", err)
	}
}

// Describe prints the binding back as it is written, so a described page
// re-executes to the same model.
func TestDescribe_PluggableFileProperty(t *testing.T) {
	ctx, _ := newMockCtx(t)
	w := map[string]any{
		"$Type": "CustomWidgets$CustomWidget",
		"Name":  "viewer",
		"Type": map[string]any{
			"ObjectType": map[string]any{
				"PropertyTypes": []any{
					map[string]any{"$ID": "pt1", "PropertyKey": "file",
						"ValueType": map[string]any{"$ID": "vt1", "Type": "File"}},
				},
			},
		},
		"Object": map[string]any{
			"Properties": []any{
				map[string]any{"TypePointer": "pt1", "Value": map[string]any{
					"EntityRef":      map[string]any{"$Type": "DomainModels$DirectEntityRef", "Entity": "Docs.Attachment"},
					"PrimitiveValue": "",
				}},
			},
		},
	}
	got := extractExplicitProperties(ctx, w)
	var buf bytes.Buffer
	out := appendExplicitProps(&ExecContext{Output: &buf}, nil, got)
	if len(out) != 1 || out[0] != "file: $currentObject" {
		t.Errorf("describe = %v, want [file: $currentObject]", out)
	}
}
