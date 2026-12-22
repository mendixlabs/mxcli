// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"sort"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#2579: a new Forms$BuildingBlock carries exactly the property set
// Studio Pro stores on every block of Atlas_Web_Content 4.1.0 and on a block a
// user made with "Create building block…" (PedApp, 11.13.0), with ImageData as
// a binary — the generated type declares it a string — and no Widget (deleted
// in 7.15.0).
func TestEncodeBuildingBlock_StudioProPropertySet_2579(t *testing.T) {
	contents, err := encodeBuildingBlock(&pages.BuildingBlock{
		Name: "BB_Card", DisplayName: "Card", TemplateCategory: "Cards", TemplateCategoryWeight: 30,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.D
	if err := bson.Unmarshal(contents, &doc); err != nil {
		t.Fatal(err)
	}
	var keys []string
	got := map[string]any{}
	for _, e := range doc {
		keys = append(keys, e.Key)
		got[e.Key] = e.Value
	}
	sort.Strings(keys)
	want := []string{"$ID", "$Type", "CanvasHeight", "CanvasWidth", "DisplayName", "Documentation", "DocumentationUrl",
		"Excluded", "ExportLevel", "ImageData", "Name", "Platform", "TemplateCategory", "TemplateCategoryWeight", "Widgets"}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Errorf("keys:\n got %v\nwant %v", keys, want)
	}
	if got["$Type"] != "Forms$BuildingBlock" {
		t.Errorf("$Type %v", got["$Type"])
	}
	if _, ok := got["ImageData"].(bson.Binary); !ok {
		t.Errorf("ImageData is %T, want bson.Binary", got["ImageData"])
	}
	if got["Platform"] != "Web" || got["ExportLevel"] != "Hidden" {
		t.Errorf("Platform %v ExportLevel %v, want the new-block defaults Web / Hidden", got["Platform"], got["ExportLevel"])
	}
}

// A rewrite carries the stored thumbnail and the header MDL has no spelling for.
func TestEncodeBuildingBlock_CarriesStoredHeader_2579(t *testing.T) {
	thumb := bson.Binary{Subtype: 0, Data: []byte("\x89PNG")}
	stored := bson.D{
		{Key: "ImageData", Value: thumb},
		{Key: "DocumentationUrl", Value: "{{atlasUrl}}/p/card"},
		{Key: "CanvasWidth", Value: int32(500)},
		{Key: "ExportLevel", Value: "API"},
	}
	contents, err := encodeBuildingBlock(&pages.BuildingBlock{Name: "Card", Platform: "Web"}, stored)
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.M
	if err := bson.Unmarshal(contents, &doc); err != nil {
		t.Fatal(err)
	}
	if b, ok := doc["ImageData"].(bson.Binary); !ok || string(b.Data) != "\x89PNG" {
		t.Errorf("ImageData not carried: %#v", doc["ImageData"])
	}
	if doc["DocumentationUrl"] != "{{atlasUrl}}/p/card" || doc["ExportLevel"] != "API" {
		t.Errorf("header not carried: %v %v", doc["DocumentationUrl"], doc["ExportLevel"])
	}
	if w := bsonInt(doc["CanvasWidth"]); w != 500 {
		t.Errorf("CanvasWidth %v", doc["CanvasWidth"])
	}
}
