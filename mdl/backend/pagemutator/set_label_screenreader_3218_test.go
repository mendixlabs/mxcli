// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/mdl/backend/widgetobj"
)

// ako/mxcli#3218 (upstream mendixlabs/mxcli#2233): an input with a Studio
// Pro-authored screen-reader caption (ScreenReaderLabel) and no visible label.
// `set (Label: …)` added the label and kept the caption; Mendix allows only one
// of the two, so the build failed CE6901 "Label caption and Screen reader caption
// cannot be defined together". Studio Pro's rule: a visible label replaces the
// screen-reader caption, so SET Label clears it.

func screenReaderInput(name string, labelTemplate any) bson.D {
	return bson.D{
		{Key: "$Type", Value: "Forms$TextArea"},
		{Key: "Name", Value: name},
		{Key: "LabelTemplate", Value: labelTemplate},
		{Key: "ScreenReaderLabel", Value: widgetobj.BuildClientTemplateWithTextAndParams("Notes", nil)},
	}
}

func TestSetLabel_ClearsScreenReaderCaption_NullLabel(t *testing.T) {
	withAuthoringLanguage(t, "en_US")
	raw := makeRawPage(screenReaderInput("txtNotes", nil))
	m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
	if err := m.SetWidgetProperty("txtNotes", "Label", "Notes"); err != nil {
		t.Fatalf("set Label: %v", err)
	}
	w := findBsonWidget(raw, "txtNotes").widget
	if bsonnav.DGetDoc(w, "LabelTemplate") == nil {
		t.Fatal("LabelTemplate not written")
	}
	if v := bsonnav.DGet(w, "ScreenReaderLabel"); v != nil {
		t.Fatalf("ScreenReaderLabel = %v after set Label, want null (CE6901: both captions defined)", v)
	}
}

// A label template that exists but is empty (the label slot is there, its text
// blank) plus a screen-reader caption: filling the label in must clear the caption too.
func TestSetLabel_ClearsScreenReaderCaption_ExistingLabelTemplate(t *testing.T) {
	withAuthoringLanguage(t, "en_US")
	raw := makeRawPage(screenReaderInput("txtNotes", widgetobj.BuildClientTemplateWithTextAndParams("", nil)))
	m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
	if err := m.SetWidgetProperty("txtNotes", "Label", "Notes"); err != nil {
		t.Fatalf("set Label: %v", err)
	}
	if v := bsonnav.DGet(findBsonWidget(raw, "txtNotes").widget, "ScreenReaderLabel"); v != nil {
		t.Fatalf("ScreenReaderLabel = %v after set Label, want null", v)
	}
}

// `set (Label: '')` shows no label, so the screen-reader caption is the only
// caption left and must stay.
func TestSetLabel_EmptyLabelKeepsScreenReaderCaption(t *testing.T) {
	withAuthoringLanguage(t, "en_US")
	raw := makeRawPage(screenReaderInput("txtNotes", nil))
	m := &Mutator{rawData: raw, widgetFinder: findBsonWidget}
	if err := m.SetWidgetProperty("txtNotes", "Label", ""); err != nil {
		t.Fatalf("set Label '': %v", err)
	}
	if bsonnav.DGetDoc(findBsonWidget(raw, "txtNotes").widget, "ScreenReaderLabel") == nil {
		t.Fatal("ScreenReaderLabel cleared by set Label '': the input lost its only caption")
	}
}
