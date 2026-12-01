// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// An input's "Aria required" and a text box's autocomplete (ako/mxcli#2710).
//
// AriaRequired is stored on every attribute input (text box, text area, date
// picker, radio buttons); Autocomplete and AutocompletePurpose on a text box.
// The writer hard-coded Studio Pro's defaults — false, true, On — and describe
// printed nothing, so a rewrite of a page or snippet from MDL reset what Studio
// Pro had set. The MDL spelling is the stored property and enum member:
//
//	textbox txtPostalCode (Attribute: PostalCode, AriaRequired: true, AutocompletePurpose: PostalCode)

// applyAriaRequired reads an input's AriaRequired into dst; unset leaves it
// false.
func applyAriaRequired(w *ast.WidgetV3, dst *bool) error {
	raw, ok := lookupPropCI(w, "AriaRequired")
	if !ok {
		return nil
	}
	v, err := propBool(raw)
	if err != nil {
		return mdlerrors.NewBackend(w.Type+" AriaRequired", err)
	}
	*dst = v
	return nil
}

// autocompletePurposeProblem validates a text box's AutocompletePurpose; ""
// means valid or absent. The builder refuses with the same message, so check
// and exec agree.
func autocompletePurposeProblem(w *ast.WidgetV3) string {
	if w == nil || !strings.EqualFold(w.Type, "textbox") {
		return ""
	}
	v, ok := lookupPropCI(w, "AutocompletePurpose")
	if !ok {
		return ""
	}
	if s, isStr := v.(string); isStr {
		if _, valid := pages.CanonicalAutocompletePurpose(s); valid {
			return ""
		}
	}
	return fmt.Sprintf("AutocompletePurpose must be one of %s, got %v", strings.Join(pages.AutocompletePurposes, ", "), v)
}

// applyTextBoxAutocomplete reads a text box's Autocomplete and
// AutocompletePurpose; unset leaves nil / "", which the writer fills with
// Studio Pro's defaults.
func applyTextBoxAutocomplete(w *ast.WidgetV3, tb *pages.TextBox) error {
	if msg := autocompletePurposeProblem(w); msg != "" {
		return mdlerrors.NewValidationf("textbox %q: %s", w.Name, msg)
	}
	if v, ok := lookupPropCI(w, "AutocompletePurpose"); ok {
		s, _ := v.(string)
		tb.AutocompletePurpose, _ = pages.CanonicalAutocompletePurpose(s)
	}
	if raw, ok := lookupPropCI(w, "Autocomplete"); ok {
		v, err := propBool(raw)
		if err != nil {
			return mdlerrors.NewBackend("textbox Autocomplete", err)
		}
		tb.Autocomplete = &v
	}
	return nil
}

// describeInputAccessibility appends AriaRequired, and a text box's
// autocomplete settings, when they differ from Studio Pro's defaults — so an
// ordinary input describes as it did.
func describeInputAccessibility(props []string, w rawWidget, textBox bool) []string {
	if w.AriaRequired {
		props = append(props, "AriaRequired: true")
	}
	if !textBox {
		return props
	}
	if w.Autocomplete != nil && !*w.Autocomplete {
		props = append(props, "Autocomplete: false")
	}
	if w.AutocompletePurpose != "" && w.AutocompletePurpose != "On" {
		props = append(props, "AutocompletePurpose: "+w.AutocompletePurpose)
	}
	return props
}
