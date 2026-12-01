// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#2710 (mendixlabs/mxcli#1996): an input's "Aria required" and a
// text box's "Autocomplete purpose" were hard-coded by the writer (false, On),
// refused by check (MDL-WIDGET52) and never described, so every rewrite of a
// page or snippet from MDL reset what Studio Pro had set — the same shape as
// AutoFocus (#2519).

func TestBuildTextBox_AriaAndAutocomplete_2710(t *testing.T) {
	pb := &pageBuilder{widgetScope: map[string]model.ID{}}
	tb, err := pb.buildTextBoxV3(&ast.WidgetV3{Name: "tb", Type: "textbox", Properties: map[string]any{
		"AriaRequired": true, "Autocomplete": false, "AutocompletePurpose": "postalcode",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !tb.AriaRequired || tb.Autocomplete == nil || *tb.Autocomplete || tb.AutocompletePurpose != "PostalCode" {
		t.Errorf("built AriaRequired=%v Autocomplete=%v Purpose=%q", tb.AriaRequired, tb.Autocomplete, tb.AutocompletePurpose)
	}
	// Control: unset stays at the defaults the writer fills in.
	tb, err = pb.buildTextBoxV3(&ast.WidgetV3{Name: "tb2", Type: "textbox", Properties: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if tb.AriaRequired || tb.Autocomplete != nil || tb.AutocompletePurpose != "" {
		t.Errorf("unset built AriaRequired=%v Autocomplete=%v Purpose=%q", tb.AriaRequired, tb.Autocomplete, tb.AutocompletePurpose)
	}
	w := &ast.WidgetV3{Name: "tb3", Type: "textbox", Properties: map[string]any{"AutocompletePurpose": "Zipcode"}}
	if _, err := pb.buildTextBoxV3(w); err == nil || !strings.Contains(err.Error(), "PostalCode") {
		t.Errorf("AutocompletePurpose: Zipcode = %v, want a refusal naming the members", err)
	}
	found := false
	for _, v := range validateInputSubmitAndGridWidth(w, "page M.P") {
		found = found || strings.Contains(v.Message, "AutocompletePurpose")
	}
	if !found {
		t.Error("check does not refuse AutocompletePurpose: Zipcode, which exec refuses")
	}
}

func TestBuildInputs_AriaRequired_2710(t *testing.T) {
	props := func() map[string]any { return map[string]any{"AriaRequired": true} }
	pb := &pageBuilder{widgetScope: map[string]model.ID{}}
	ta, err := pb.buildTextAreaV3(&ast.WidgetV3{Name: "ta", Type: "textarea", Properties: props()})
	if err != nil || !ta.AriaRequired {
		t.Errorf("textarea: %v %v", err, ta)
	}
	dp, err := pb.buildDatePickerV3(&ast.WidgetV3{Name: "dp", Type: "datepicker", Properties: props()})
	if err != nil || !dp.AriaRequired {
		t.Errorf("datepicker: %v %v", err, dp)
	}
	rb, err := pb.buildRadioButtonsV3(&ast.WidgetV3{Name: "rb", Type: "radiobuttons", Properties: props()})
	if err != nil || !rb.AriaRequired {
		t.Errorf("radiobuttons: %v %v", err, rb)
	}
	if _, err := pb.buildTextAreaV3(&ast.WidgetV3{Name: "tb", Type: "textarea",
		Properties: map[string]any{"AriaRequired": "maybe"}}); err == nil {
		t.Error("AriaRequired: maybe was accepted")
	}
}

func TestDescribeInputs_AriaAndAutocomplete_2710(t *testing.T) {
	stored := []map[string]any{
		{"$Type": "Forms$TextBox", "Name": "txtPostalCode", "AriaRequired": true, "Autocomplete": false, "AutocompletePurpose": "PostalCode"},
		{"$Type": "Forms$TextArea", "Name": "ta", "AriaRequired": true},
		{"$Type": "Forms$DatePicker", "Name": "dp", "AriaRequired": true},
		{"$Type": "Forms$RadioButtonGroup", "Name": "rb", "AriaRequired": true},
	}
	ctx, buf := newMockCtx(t)
	for _, m := range stored {
		for _, rw := range parseRawWidget(ctx, m) {
			outputWidgetMDLV3(ctx, rw, 0)
		}
	}
	out := buf.String()
	if n := strings.Count(out, "AriaRequired: true"); n != 4 {
		t.Errorf("AriaRequired printed %d times, want 4:\n%s", n, out)
	}
	for _, want := range []string{"Autocomplete: false", "AutocompletePurpose: PostalCode"} {
		if !strings.Contains(out, want) {
			t.Errorf("describe dropped %q, so a rewrite resets it:\n%s", want, out)
		}
	}
	prog, errs := visitor.Build("create page M.P (Title: 'x', Layout: A.L) {\n" + out + "}\n")
	if len(errs) > 0 {
		t.Fatalf("describe output does not parse: %v\n%s", errs, out)
	}
	for _, w := range prog.Statements[0].(*ast.CreatePageStmtV3).Widgets {
		for _, v := range validateNativeWidgetProps(strings.ToLower(w.Type), w, "page M.P") {
			t.Errorf("check refuses describe's own output: %s", v.Message)
		}
	}

	// Control: Studio Pro's defaults are every ordinary input and are not printed.
	ctx, buf = newMockCtx(t)
	for _, rw := range parseRawWidget(ctx, map[string]any{
		"$Type": "Forms$TextBox", "Name": "tb", "AriaRequired": false, "Autocomplete": true, "AutocompletePurpose": "On",
	}) {
		outputWidgetMDLV3(ctx, rw, 0)
	}
	if s := buf.String(); strings.Contains(s, "Aria") || strings.Contains(s, "Autocomplete") {
		t.Errorf("describe printed a default: %s", s)
	}
}
