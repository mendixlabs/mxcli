// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/canon"
	"github.com/mendixlabs/mxcli/modelsdk/element"
	genPg "github.com/mendixlabs/mxcli/modelsdk/gen/pages"
	mmpr "github.com/mendixlabs/mxcli/modelsdk/mpr"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// Page templates (ako/mxcli#2579). A Forms$PageTemplate is a page's layout
// call under a toolbox header. Studio Pro stores exactly sixteen keys — $ID,
// $Type, Appearance, CanvasHeight, CanvasWidth, DisplayName, Documentation,
// DocumentationUrl, Excluded, ExportLevel, ImageData, LayoutCall, Name,
// TemplateCategory, TemplateCategoryWeight, TemplateType — measured on all 46
// templates of Atlas_Web_Content (PedApp, 11.13.0). That is the set written
// here. Unlike a page, the call is stored under "LayoutCall", not "FormCall".
//
// The generated type disagrees with the stored documents in two ways, fixed up
// on the encoded document:
//   - Class, Style and Type are properties deleted from the metamodel (the
//     first two moved into Appearance) and occur on no stored template.
//   - ImageData is the toolbox thumbnail, stored as BINARY; gen declares it a
//     string. A new template gets an empty binary; a rewrite carries the
//     stored one, since a thumbnail has no MDL spelling.

// newPageTemplateType builds the TemplateType element for t.
func newPageTemplateType(t pages.PageTemplateType) (element.Element, error) {
	var el element.Element
	switch t {
	case "", pages.PageTemplateTypeRegular:
		el = genPg.NewRegularPageTemplateType()
	case pages.PageTemplateTypeEdit:
		el = genPg.NewEditPageTemplateType()
	case pages.PageTemplateTypeSelect:
		el = genPg.NewSelectPageTemplateType()
	case pages.PageTemplateTypeOverview:
		el = genPg.NewOverviewPageTemplateType()
	case pages.PageTemplateTypeUserTask:
		el = genPg.NewUserTaskTemplateType()
	case pages.PageTemplateTypeWorkflowOverview:
		el = genPg.NewWorkflowOverviewTemplateType()
	default:
		return nil, fmt.Errorf("unknown page template type %q", t)
	}
	assignID(el)
	return el, nil
}

// encodePageTemplate builds the Forms$PageTemplate document. stored, when
// non-nil, is the unit being rewritten: its header properties MDL does not
// state are carried.
func encodePageTemplate(pt *pages.PageTemplate, stored bson.D) ([]byte, error) {
	g := genPg.NewPageTemplate()
	g.SetID(element.ID(pt.ID))
	g.SetName(pt.Name)
	g.SetDocumentation(pt.Documentation)
	g.SetExcluded(pt.Excluded)
	g.SetDisplayName(pt.DisplayName)
	g.SetTemplateCategory(pt.TemplateCategory)
	g.SetTemplateCategoryWeight(int32(pt.TemplateCategoryWeight))
	tt, err := newPageTemplateType(pt.TemplateType)
	if err != nil {
		return nil, err
	}
	g.SetTemplateType(tt)
	g.SetAppearance(newAppearance(pt.Class, pt.Style, "", pt.DesignProperties))
	// The header of a new template as Studio Pro writes it (Hidden, 600 high,
	// no documentation URL; 1200 is the most common width — 24 of the 46 Atlas
	// templates). A rewrite carries the stored values below.
	g.SetExportLevel("Hidden")
	g.SetCanvasWidth(1200)
	g.SetCanvasHeight(600)
	g.SetDocumentationUrl("")
	if pt.LayoutCall != nil {
		lc, err := layoutCallToGen(pt.LayoutCall)
		if err != nil {
			return nil, err
		}
		g.SetLayoutCall(lc)
	}
	if stored != nil {
		// The widget carries a page rewrite applies (UpdatePage).
		carryNoActionExecutionFrom(stored, g)
		carryLayoutGridPreviewWidthFrom(stored, g)
		if v := bsonnav.DGetString(stored, "ExportLevel"); v != "" {
			g.SetExportLevel(v)
		}
		if v := bsonInt(bsonnav.DGet(stored, "CanvasWidth")); v > 0 {
			g.SetCanvasWidth(int32(v))
		}
		if v := bsonInt(bsonnav.DGet(stored, "CanvasHeight")); v > 0 {
			g.SetCanvasHeight(int32(v))
		}
		g.SetDocumentationUrl(bsonnav.DGetString(stored, "DocumentationUrl"))
	}
	contents, err := docEncoder("Forms$PageTemplate", nil).Encode(g)
	if err != nil {
		return nil, err
	}
	if err := canon.BareAttributeRefError(fmt.Sprintf("page template %q", pt.Name), contents); err != nil {
		return nil, err
	}

	var doc bson.D
	if err := bson.Unmarshal(contents, &doc); err != nil {
		return nil, err
	}
	image := bson.Binary{Subtype: 0, Data: []byte{}}
	if stored != nil {
		if b, ok := bsonnav.DGet(stored, "ImageData").(bson.Binary); ok {
			image = b
		}
	}
	out := make(bson.D, 0, len(doc)+1)
	hasImage := false
	for _, e := range doc {
		switch e.Key {
		case "Class", "Style", "Type":
			continue
		case "ImageData":
			e.Value = image
			hasImage = true
		case "LayoutCall":
			e.Value = withArgumentsList(e.Value)
		}
		out = append(out, e)
	}
	if !hasImage {
		out = append(out, bson.E{Key: "ImageData", Value: image})
	}
	return bson.Marshal(out)
}

// withArgumentsList gives a layout call with no arguments the empty list
// Studio Pro stores ([2], the list marker alone) instead of no key: the
// encoder leaves an empty part list out (Atlas_Web_Content.Tablet_Blank stores
// a call with no arguments).
func withArgumentsList(v any) any {
	call, ok := v.(bson.D)
	if !ok {
		return v
	}
	for _, e := range call {
		if e.Key == "Arguments" {
			return v
		}
	}
	return append(call, bson.E{Key: "Arguments", Value: bson.A{int32(2)}})
}

// CreatePageTemplate inserts a new Forms$PageTemplate document.
func (b *Backend) CreatePageTemplate(pt *pages.PageTemplate) error {
	if err := takeChildSerializeErr(); err != nil {
		return fmt.Errorf("CreatePageTemplate: %w", err)
	}
	if pt == nil {
		return fmt.Errorf("CreatePageTemplate: nil page template")
	}
	if b.writer == nil {
		return fmt.Errorf("CreatePageTemplate: not connected for writing")
	}
	if pt.ID == "" {
		pt.ID = model.ID(mmpr.GenerateID())
	}
	contents, err := encodePageTemplate(pt, nil)
	if err != nil {
		return fmt.Errorf("CreatePageTemplate: encode: %w", err)
	}
	if err := b.writer.InsertUnit(string(pt.ID), string(pt.ContainerID), "Documents", "Forms$PageTemplate", contents); err != nil {
		return fmt.Errorf("CreatePageTemplate: insert: %w", err)
	}
	return nil
}

// UpdatePageTemplate rewrites a stored page template in place, keeping its
// unit ID, so canon.Reconcile carries element identity and elides an unchanged
// rewrite, as UpdatePage does. The widget carries are UpdatePage's: what a
// stored widget holds that MDL has no spelling for.
func (b *Backend) UpdatePageTemplate(pt *pages.PageTemplate) error {
	if err := takeChildSerializeErr(); err != nil {
		return fmt.Errorf("UpdatePageTemplate: %w", err)
	}
	if pt == nil || pt.ID == "" {
		return fmt.Errorf("UpdatePageTemplate: no page template to update")
	}
	if b.writer == nil {
		return fmt.Errorf("UpdatePageTemplate: not connected for writing")
	}
	var stored bson.D
	var storedRaw []byte
	if b.reader != nil {
		if raw, err := b.reader.GetRawUnitBytes(string(pt.ID)); err == nil {
			storedRaw = raw
			_ = bson.Unmarshal(raw, &stored)
		}
	}
	contents, err := encodePageTemplate(pt, stored)
	if err != nil {
		return fmt.Errorf("UpdatePageTemplate: encode: %w", err)
	}
	if storedRaw != nil {
		contents = carryStoredWidgetLabels(contents, storedRaw)
	}
	if err := b.writer.UpdateRawUnitAuthoredDefaultTabs(string(pt.ID), contents, pt.AuthoredDefaultTabs); err != nil {
		return fmt.Errorf("UpdatePageTemplate: update: %w", err)
	}
	return nil
}

// DeletePageTemplate removes the page template unit.
func (b *Backend) DeletePageTemplate(id model.ID) error {
	if b.writer == nil {
		return fmt.Errorf("DeletePageTemplate: not connected for writing")
	}
	return b.writer.DeleteUnit(string(id))
}
