// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"sort"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/modelsdk/element"
	genPg "github.com/mendixlabs/mxcli/modelsdk/gen/pages"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#2579: a new Forms$PageTemplate carries exactly the sixteen keys
// Studio Pro stores on every template of Atlas_Web_Content (PedApp, 11.13.0):
// the call under "LayoutCall" (a page's key, "FormCall", is what the generated
// type bound), ImageData as a binary (gen declares a string), and none of the
// deleted Class / Style / Type.
func TestEncodePageTemplate_StudioProPropertySet_2579(t *testing.T) {
	contents, err := encodePageTemplate(&pages.PageTemplate{
		Name: "PT_Edit", DisplayName: "Edit", TemplateCategory: "Forms", TemplateCategoryWeight: 50,
		TemplateType: pages.PageTemplateTypeEdit,
		LayoutCall: &pages.LayoutCall{LayoutName: "Atlas_Core.PopupLayout", Arguments: []*pages.LayoutCallArgument{
			{ParameterID: "Atlas_Core.PopupLayout.Main"},
		}},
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
	want := []string{"$ID", "$Type", "Appearance", "CanvasHeight", "CanvasWidth", "DisplayName", "Documentation",
		"DocumentationUrl", "Excluded", "ExportLevel", "ImageData", "LayoutCall", "Name", "TemplateCategory",
		"TemplateCategoryWeight", "TemplateType"}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Errorf("keys:\n got %v\nwant %v", keys, want)
	}
	if _, ok := got["ImageData"].(bson.Binary); !ok {
		t.Errorf("ImageData is %T, want bson.Binary", got["ImageData"])
	}
	tt, _ := got["TemplateType"].(bson.D)
	if typeOf(tt) != "Forms$EditPageTemplateType" {
		t.Errorf("TemplateType %v", tt)
	}
	call, _ := got["LayoutCall"].(bson.D)
	form := ""
	for _, e := range call {
		if e.Key == "Form" {
			form, _ = e.Value.(string)
		}
	}
	if form != "Atlas_Core.PopupLayout" {
		t.Errorf("LayoutCall.Form %q in %v", form, call)
	}

	// The stored key decodes: the gen reader sees the call.
	g, ok := decodeForTest(t, contents).(*genPg.PageTemplate)
	if !ok {
		t.Fatal("did not decode as a page template")
	}
	if lc, ok := g.LayoutCall().(*genPg.LayoutCall); !ok || lc.LayoutQualifiedName() != "Atlas_Core.PopupLayout" {
		t.Errorf("decoded LayoutCall %#v", g.LayoutCall())
	}
}

// A template whose call has no argument stores the empty list, as
// Atlas_Web_Content.Tablet_Blank does — not no key.
func TestEncodePageTemplate_EmptyArgumentList_2579(t *testing.T) {
	contents, err := encodePageTemplate(&pages.PageTemplate{
		Name: "Blank", LayoutCall: &pages.LayoutCall{LayoutName: "Atlas_Core.Tablet_Default"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.M
	if err := bson.Unmarshal(contents, &doc); err != nil {
		t.Fatal(err)
	}
	call, _ := doc["LayoutCall"].(bson.D)
	if bsonnav.DGet(call, "Arguments") == nil {
		t.Errorf("LayoutCall has no Arguments key: %v", call)
	}
}

// A rewrite carries the stored thumbnail and the header MDL has no spelling for.
func TestEncodePageTemplate_CarriesStoredHeader_2579(t *testing.T) {
	thumb := bson.Binary{Subtype: 0, Data: []byte("\x89PNG")}
	stored := bson.D{
		{Key: "ImageData", Value: thumb},
		{Key: "CanvasWidth", Value: int32(798)},
		{Key: "ExportLevel", Value: "API"},
	}
	contents, err := encodePageTemplate(&pages.PageTemplate{Name: "Blank"}, stored)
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
	if doc["ExportLevel"] != "API" || bsonInt(doc["CanvasWidth"]) != 798 {
		t.Errorf("header not carried: %v %v", doc["ExportLevel"], doc["CanvasWidth"])
	}
}

func typeOf(d bson.D) string {
	for _, e := range d {
		if e.Key == "$Type" {
			s, _ := e.Value.(string)
			return s
		}
	}
	return ""
}

func decodeForTest(t *testing.T, contents []byte) element.Element {
	t.Helper()
	el, err := codec.NewDecoder(codec.DefaultRegistry).Decode(bson.Raw(contents))
	if err != nil {
		t.Fatal(err)
	}
	return el
}

// Every template kind round-trips between its MDL name and its storage type —
// the workflow kinds drop "Page" (Forms$UserTaskTemplateType), which the
// reader first named "UserTaskTemplateType" and the writer refused (TestApp's
// WorkflowCommons.UserTask_Basic).
func TestPageTemplateType_EveryKindRoundTrips_2579(t *testing.T) {
	for kind, storage := range map[pages.PageTemplateType]string{
		pages.PageTemplateTypeRegular:          "Forms$RegularPageTemplateType",
		pages.PageTemplateTypeEdit:             "Forms$EditPageTemplateType",
		pages.PageTemplateTypeSelect:           "Forms$SelectPageTemplateType",
		pages.PageTemplateTypeOverview:         "Forms$OverviewPageTemplateType",
		pages.PageTemplateTypeUserTask:         "Forms$UserTaskTemplateType",
		pages.PageTemplateTypeWorkflowOverview: "Forms$WorkflowOverviewTemplateType",
	} {
		el, err := newPageTemplateType(kind)
		if err != nil {
			t.Errorf("%s: %v", kind, err)
			continue
		}
		if el.TypeName() != storage {
			t.Errorf("%s writes %s, want %s", kind, el.TypeName(), storage)
		}
		if got := pageTemplateTypeFromStorage(el); got != kind {
			t.Errorf("%s reads back as %s", storage, got)
		}
	}
}
