// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"strings"
	"testing"
)

// ako/mxcli#2709 (mendixlabs/mxcli#1995): a combo box bound to an association
// was accepted under two spellings, `Association:` and `Attribute:`, and the
// readers of the script disagreed on the second: exec wrote the association,
// describe printed `Attribute:`, and the required-property check saw
// attributeAssociation unset and warned CE0642 (MDL-WIDGET56) on every
// describe → check round trip. `Association:` is now the one spelling:
// describe prints it, and check and exec refuse `Attribute:` naming the
// association with a message that names the fix.

func TestAttributeNamingTheBoundAssociationIsRefused_2709(t *testing.T) {
	def := comboBoxDefinition()
	if def == nil {
		t.Fatal("no built-in combo box definition")
	}
	cases := []struct {
		name, props string
		refused     bool
	}{
		{"association mode, Attribute: spelling (the report)", `Attribute: AreaPicker_District, DataSource: database Bm.District, CaptionAttribute: Name`, true},
		{"association mode, Association: (control)", `Association: AreaPicker_District, DataSource: database Bm.District, CaptionAttribute: Name`, false},
		{"enumeration mode, Attribute: names an attribute (control)", `Attribute: Kind`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := parseOneComboBox(t, c.props)
			vs := validateAttributeForAssociation(def, w, "page Bm.P")
			if got := len(vs) > 0; got != c.refused {
				t.Fatalf("refused = %v, want %v: %v", got, c.refused, vs)
			}
			if !c.refused {
				return
			}
			v := vs[0]
			if v.RuleID != attributeForAssociationRule || v.Severity.String() != "error" {
				t.Errorf("rule %s severity %v, want %s error", v.RuleID, v.Severity, attributeForAssociationRule)
			}
			for _, want := range []string{"`cb`", "`Attribute: AreaPicker_District`", "`Association: AreaPicker_District`"} {
				if !strings.Contains(v.Message+" "+v.Suggestion, want) {
					t.Errorf("refusal does not name %s:\n%s\n%s", want, v.Message, v.Suggestion)
				}
			}
		})
	}
}

// describe prints the spelling check and exec accept: `Association:` for a
// binding read from an association.
func TestDescribePrintsAssociationForAnAssociationBinding_2709(t *testing.T) {
	for _, tc := range []struct {
		assoc bool
		want  string
	}{{true, "Association: Order_Customer"}, {false, "Attribute: Order_Customer"}} {
		w := rawWidget{Type: "CustomWidgets$CustomWidget", Name: "cb", RenderMode: "combobox", Content: "Order_Customer", ContentIsAssociation: tc.assoc}
		var buf bytes.Buffer
		outputWidgetMDLV3(&ExecContext{Output: &buf}, w, 0)
		if got := buf.String(); !strings.Contains(got, tc.want) {
			t.Errorf("association=%v: describe printed\n%s\nwant %q", tc.assoc, got, tc.want)
		}
	}
}
