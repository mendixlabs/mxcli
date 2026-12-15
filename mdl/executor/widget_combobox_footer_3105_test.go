// SPDX-License-Identifier: Apache-2.0

// A combo box's menu footer (ako/mxcli#3105, upstream mendixlabs/mxcli#2161).
//
// `showFooter: true` shows menuFooterContent at the bottom of the open menu —
// the "pick one or add a new one" button. The embedded definition declared no
// slot for it, so describe named the content in a NOT SHOWN note, a rebuild
// of the combo box was refused, and a script could write it only where the
// installed package supplied the slot. The footer is shown once, in the combo
// box's own context: its widgets bind to the object the combo box edits, not
// to the option entity custom content binds to.
package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

const associationComboWithFooter = `combobox cbParent (DataSource: microflow Mod.GET_Parents, CaptionAttribute: Name,
  showFooter: true) {
  menufootercontent {
    dynamictext ftName (Content: '{1}', ContentParams: ({1} = Name))
  }
}`

const enumerationComboWithFooter = `combobox cbCode (Attribute: Code, showFooter: true) {
  menufootercontent {
    dynamictext ftName (Content: '{1}', ContentParams: ({1} = Name))
  }
}`

func assertFooterContent(t *testing.T, src string) {
	t.Helper()
	cw := buildComboBox(t, src)
	got := slotWidgets(customWidgetValue(t, cw, "menuFooterContent"))
	if len(got) != 1 {
		t.Fatalf("menuFooterContent holds %d widgets, want the one written", len(got))
	}
	// The footer is shown once, for the object the combo box edits.
	if refs := modelRefs(got[0]); !refs["Attribute=Mod.Child.Name"] {
		t.Errorf("the footer's parameter is not bound to the combo box's context Mod.Child: %v", refs)
	}
}

func TestComboBoxFooter3105_AssociationModeIsWritten(t *testing.T) {
	assertFooterContent(t, associationComboWithFooter)
}

func TestComboBoxFooter3105_EnumerationModeIsWritten(t *testing.T) {
	assertFooterContent(t, enumerationComboWithFooter)
}

// describe prints the footer as the block that writes it, bound to the combo
// box's context, and the description builds the same footer again.
func TestDescribeComboBox3105_FooterRoundTrips(t *testing.T) {
	w := storedAssociationComboWithContent(t)
	gridValue(t, w, "showFooter")["PrimitiveValue"] = "true"
	gridValue(t, w, "menuFooterContent")["Widgets"] = []any{int32(2), map[string]any{
		"$Type": "Forms$DynamicText", "Name": "ftName", "RenderMode": "Text",
		"Content": map[string]any{
			"$Type": "Forms$ClientTemplate",
			"Template": map[string]any{"$Type": "Texts$Text", "Items": []any{int32(3),
				map[string]any{"$Type": "Texts$Translation", "LanguageCode": "en_US", "Text": "{1}"}}},
			"Parameters": []any{int32(2), map[string]any{
				"$Type":        "Forms$ClientTemplateParameter",
				"AttributeRef": map[string]any{"$Type": "DomainModels$AttributeRef", "Attribute": "Mod.Child.Name"},
			}},
		},
	}}
	got := describeParsed(t, w)
	for _, want := range []string{"menufootercontent {", "dynamictext ftName", "showFooter: true", "optionssourceassociationcustomcontent {"} {
		if !strings.Contains(got, want) {
			t.Errorf("describe lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "NOT SHOWN") {
		t.Errorf("describe still names the footer as not shown:\n%s", got)
	}
	if _, errs := visitor.Build("create snippet M.S {\n" + got + "\n};"); len(errs) > 0 {
		t.Fatalf("description does not parse: %v\n%s", errs, got)
	}
	assertFooterContent(t, got[strings.Index(got, "combobox"):])
}
