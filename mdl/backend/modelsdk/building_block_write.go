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

// Building blocks (ako/mxcli#2579). A Forms$BuildingBlock is a snippet's widget
// tree under a toolbox header: Studio Pro stores Name, Documentation, Excluded,
// ExportLevel, CanvasWidth/Height, DisplayName, DocumentationUrl,
// TemplateCategory, TemplateCategoryWeight, ImageData, Widgets and Platform —
// measured on all 40 blocks of Atlas_Web_Content 4.1.0 and on a block a user
// made with "Create building block…" (PedApp, 11.13.0). That is the set
// written here.
//
// Two properties need a raw fix-up after the generated encoder:
//   - ImageData is the toolbox thumbnail, stored as BINARY. The generated type
//     declares it a string, which would write a string where Studio Pro reads
//     bytes. A new block gets an empty binary; a rewrite carries the stored one,
//     since a thumbnail has no MDL spelling.
//   - Widget (singular) was deleted in 7.15.0 and occurs on no stored block.

// encodeBuildingBlock builds the Forms$BuildingBlock document. stored, when
// non-nil, is the unit being rewritten: its header properties MDL does not
// state are carried.
func encodeBuildingBlock(bb *pages.BuildingBlock, stored bson.D) ([]byte, error) {
	g := genPg.NewBuildingBlock()
	g.SetID(element.ID(bb.ID))
	g.SetName(bb.Name)
	g.SetDocumentation(bb.Documentation)
	g.SetExcluded(bb.Excluded)
	g.SetDisplayName(bb.DisplayName)
	g.SetTemplateCategory(bb.TemplateCategory)
	g.SetTemplateCategoryWeight(int32(bb.TemplateCategoryWeight))
	platform := bb.Platform
	if platform == "" {
		platform = "Web"
	}
	g.SetPlatform(platform)
	// The header of a new block as Studio Pro writes it (every Atlas block:
	// Hidden, 800 × 600, no documentation URL); a rewrite carries the stored
	// values below.
	g.SetExportLevel("Hidden")
	g.SetCanvasWidth(800)
	g.SetCanvasHeight(600)
	g.SetDocumentationUrl("")
	for _, w := range bb.Widgets {
		wg, err := widgetToGen(w)
		if err != nil {
			return nil, err
		}
		g.AddWidgets(wg)
	}
	if stored != nil {
		// The same widget carries a snippet rewrite applies (UpdateSnippet):
		// what a stored widget holds that MDL has no spelling for.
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
	contents, err := docEncoder("Forms$BuildingBlock", nil).Encode(g)
	if err != nil {
		return nil, err
	}
	if err := canon.BareAttributeRefError(fmt.Sprintf("building block %q", bb.Name), contents); err != nil {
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
		case "Widget":
			continue
		case "ImageData":
			e.Value = image
			hasImage = true
		}
		out = append(out, e)
	}
	if !hasImage {
		out = append(out, bson.E{Key: "ImageData", Value: image})
	}
	return bson.Marshal(out)
}

// CreateBuildingBlock inserts a new Forms$BuildingBlock document.
func (b *Backend) CreateBuildingBlock(bb *pages.BuildingBlock) error {
	if err := takeChildSerializeErr(); err != nil {
		return fmt.Errorf("CreateBuildingBlock: %w", err)
	}
	if bb == nil {
		return fmt.Errorf("CreateBuildingBlock: nil building block")
	}
	if b.writer == nil {
		return fmt.Errorf("CreateBuildingBlock: not connected for writing")
	}
	if bb.ID == "" {
		bb.ID = model.ID(mmpr.GenerateID())
	}
	contents, err := encodeBuildingBlock(bb, nil)
	if err != nil {
		return fmt.Errorf("CreateBuildingBlock: encode: %w", err)
	}
	if err := b.writer.InsertUnit(string(bb.ID), string(bb.ContainerID), "Documents", "Forms$BuildingBlock", contents); err != nil {
		return fmt.Errorf("CreateBuildingBlock: insert: %w", err)
	}
	return nil
}

// UpdateBuildingBlock rewrites a stored building block in place, keeping its
// unit ID, so canon.Reconcile carries element identity and elides an unchanged
// rewrite, as UpdateSnippet does.
func (b *Backend) UpdateBuildingBlock(bb *pages.BuildingBlock) error {
	if err := takeChildSerializeErr(); err != nil {
		return fmt.Errorf("UpdateBuildingBlock: %w", err)
	}
	if bb == nil || bb.ID == "" {
		return fmt.Errorf("UpdateBuildingBlock: no building block to update")
	}
	if b.writer == nil {
		return fmt.Errorf("UpdateBuildingBlock: not connected for writing")
	}
	var stored bson.D
	var storedRaw []byte
	if b.reader != nil {
		if raw, err := b.reader.GetRawUnitBytes(string(bb.ID)); err == nil {
			storedRaw = raw
			_ = bson.Unmarshal(raw, &stored)
		}
	}
	contents, err := encodeBuildingBlock(bb, stored)
	if err != nil {
		return fmt.Errorf("UpdateBuildingBlock: encode: %w", err)
	}
	if storedRaw != nil {
		contents = carryStoredWidgetLabels(contents, storedRaw)
	}
	if err := b.writer.UpdateRawUnitAuthoredDefaultTabs(string(bb.ID), contents, bb.AuthoredDefaultTabs); err != nil {
		return fmt.Errorf("UpdateBuildingBlock: update: %w", err)
	}
	return nil
}

// DeleteBuildingBlock removes the building block unit.
func (b *Backend) DeleteBuildingBlock(id model.ID) error {
	if b.writer == nil {
		return fmt.Errorf("DeleteBuildingBlock: not connected for writing")
	}
	return b.writer.DeleteUnit(string(id))
}
