// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

func encodeInput2710(t *testing.T, w pages.Widget) bson.Raw {
	t.Helper()
	g, err := widgetToGen(w)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := (&codec.Encoder{}).Encode(g)
	if err != nil {
		t.Fatal(err)
	}
	return bson.Raw(raw)
}

// ako/mxcli#2710: the writer hard-coded AriaRequired false on every input and
// Autocomplete true / AutocompletePurpose On on every text box.
func TestInputsWriteAriaRequired_2710(t *testing.T) {
	no := false
	for name, w := range map[string]pages.Widget{
		"textbox":      &pages.TextBox{AriaRequired: true, Autocomplete: &no, AutocompletePurpose: "PostalCode"},
		"textarea":     &pages.TextArea{AriaRequired: true},
		"datepicker":   &pages.DatePicker{AriaRequired: true},
		"radiobuttons": &pages.RadioButtons{AriaRequired: true},
	} {
		raw := encodeInput2710(t, w)
		if got, ok := raw.Lookup("AriaRequired").BooleanOK(); !ok || !got {
			t.Errorf("%s: AriaRequired stored as %v (present %v)", name, got, ok)
		}
	}
	raw := encodeInput2710(t, &pages.TextBox{AriaRequired: true, Autocomplete: &no, AutocompletePurpose: "PostalCode"})
	if got, _ := raw.Lookup("Autocomplete").BooleanOK(); got {
		t.Error("Autocomplete false stored as true")
	}
	if got, _ := raw.Lookup("AutocompletePurpose").StringValueOK(); got != "PostalCode" {
		t.Errorf("AutocompletePurpose stored as %q", got)
	}
	// Control: an unset text box still gets Studio Pro's defaults.
	raw = encodeInput2710(t, &pages.TextBox{})
	if got, ok := raw.Lookup("AriaRequired").BooleanOK(); !ok || got {
		t.Errorf("default AriaRequired = %v (present %v)", got, ok)
	}
	if got, ok := raw.Lookup("Autocomplete").BooleanOK(); !ok || !got {
		t.Errorf("default Autocomplete = %v (present %v)", got, ok)
	}
	if got, _ := raw.Lookup("AutocompletePurpose").StringValueOK(); got != "On" {
		t.Errorf("default AutocompletePurpose = %q", got)
	}
}
