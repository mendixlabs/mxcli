// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

func clientTemplateText(text string) map[string]any {
	return map[string]any{
		"$Type": "Forms$ClientTemplate",
		"Template": map[string]any{
			"$Type": "Texts$Text",
			"Items": []any{int32(3), map[string]any{
				"$Type":        "Texts$Translation",
				"LanguageCode": "en_US",
				"Text":         text,
			}},
		},
	}
}

func microflowAction(qn string) map[string]any {
	return map[string]any{
		"$Type": "Forms$MicroflowAction",
		"MicroflowSettings": map[string]any{
			"$Type":     "Forms$MicroflowSettings",
			"Microflow": qn,
		},
	}
}

// A Forms$DropDown as Studio Pro stores one: the binding is an AttributeRef,
// the appearance carries a class, a style and a design property.
func storedDropDown() map[string]any {
	return map[string]any{
		"$Type":         "Forms$DropDown",
		"Name":          "ddStatus",
		"LabelTemplate": clientTemplateText("Status"),
		"AttributeRef": map[string]any{
			"$Type":     "DomainModels$AttributeRef",
			"Attribute": "MyFirstModule.Order.Status",
		},
		"Editable":       "Never",
		"OnChangeAction": microflowAction("MyFirstModule.ACT_Changed"),
		"OnEnterAction":  microflowAction("MyFirstModule.ACT_Entered"),
		"OnLeaveAction":  microflowAction("MyFirstModule.ACT_Left"),
		"ConditionalVisibilitySettings": map[string]any{
			"$Type":      "Forms$ConditionalVisibilitySettings",
			"Expression": "$currentObject/Active",
		},
		"Appearance": map[string]any{
			"$Type": "Forms$Appearance",
			"Class": "status-field",
			"Style": "color: red;",
			"DesignProperties": []any{int32(3), map[string]any{
				"$Type": "Forms$DesignPropertyValue",
				"Key":   "Spacing bottom",
				"Value": map[string]any{
					"$Type":  "Forms$OptionDesignPropertyValue",
					"Option": "Larger",
				},
			}},
		},
	}
}

// DESCRIBE had no Forms$DropDown case, so a drop-down printed as a "NOT
// re-executable" comment and its binding was invisible. It has a writer, so its
// output must be MDL that executes: it parses, and every key it prints is one
// `dropdown` takes.
func TestDescribeDropDown_PrintsBindingAndReExecutes(t *testing.T) {
	ctx, out := newMockCtx(t)

	parsed := parseRawWidget(ctx, storedDropDown())
	if len(parsed) != 1 {
		t.Fatalf("expected 1 widget, got %d", len(parsed))
	}
	w := parsed[0]
	if w.Caption != "Status" || w.Content == "" || w.Class != "status-field" || w.Style != "color: red;" ||
		len(w.DesignProperties) != 1 || w.VisibleIf == "" || w.Editable != "Never" ||
		w.OnChange == "" || w.OnEnter == "" || w.OnLeave == "" {
		t.Fatalf("a stored field was not parsed: %+v", w)
	}

	outputWidgetMDLV3(ctx, w, 1)
	got := out.String()

	if strings.Contains(got, "NOT re-executable") {
		t.Errorf("dropdown has a writer, but was marked NOT re-executable:\n%s", got)
	}
	for _, want := range []string{
		"dropdown ddStatus", "Label: 'Status'", "Attribute: ", "Status",
		"OnChange: ", "ACT_Changed", "OnEnter: ", "ACT_Entered", "OnLeave: ", "ACT_Left",
		"Editable: Never", "Class: 'status-field'", "Style: 'color: red;'", "'Spacing bottom': 'Larger'", "Visible: ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}

	// Every printed key is one the dropdown writer reads.
	for _, key := range []string{"Label", "Attribute", "OnChange", "OnEnter", "OnLeave", "Editable", "Class", "Style", "Visible"} {
		if !nativeWidgetAccepts("dropdown", "dropdown", key) && !nativeWidgetKeyOwnedElsewhere("dropdown", "dropdown", key) {
			t.Errorf("dropdown does not accept the printed key %s", key)
		}
	}

	// And it parses as a page body.
	src := "create page MyFirstModule.P1 ( Title: 'P', Layout: Atlas_Core.Atlas_Default ) {\n" + got + "}\n"
	if _, errs := visitor.Build(src); len(errs) > 0 {
		t.Errorf("describe output does not re-parse: %v\n%s", errs, src)
	}
}

func TestDescribeDropDown_MinimalStaysQuiet(t *testing.T) {
	ctx, out := newMockCtx(t)
	raw := map[string]any{
		"$Type":         "Forms$DropDown",
		"Name":          "dd1",
		"LabelTemplate": clientTemplateText("Kind"),
		"Editable":      "Always",
	}
	outputWidgetMDLV3(ctx, parseRawWidget(ctx, raw)[0], 0)
	got := strings.TrimSpace(out.String())
	if got != "dropdown dd1 (Label: 'Kind')" {
		t.Errorf("minimal dropdown described as %q", got)
	}
}

// A Forms$ReferenceSelector as Studio Pro stores one (field names read from a
// stored model): the AttributeRef names the DISPLAY attribute and its
// IndirectEntityRef carries the association; SelectorSource is a
// Forms$SelectorXPathSource or a Forms$SelectorMicroflowSource.
func storedReferenceSelector(source map[string]any, label string) map[string]any {
	if label == "" {
		label = "Owner"
	}
	return map[string]any{
		"$Type":         "Forms$ReferenceSelector",
		"Name":          "refOwner",
		"LabelTemplate": clientTemplateText(label),
		"AttributeRef": map[string]any{
			"$Type":     "DomainModels$AttributeRef",
			"Attribute": "MyFirstModule.Person.FullName",
			"EntityRef": map[string]any{
				"$Type": "DomainModels$IndirectEntityRef",
				"Steps": []any{int32(2), map[string]any{
					"$Type":             "DomainModels$EntityRefStep",
					"Association":       "MyFirstModule.Order_Owner",
					"DestinationEntity": "MyFirstModule.Person",
				}},
			},
		},
		"OnChangeAction": microflowAction("MyFirstModule.ACT_OwnerChanged"),
		"SelectorSource": source,
	}
}

func TestDescribeReferenceSelector_PrintsBindingAsComment(t *testing.T) {
	cases := []struct {
		name   string
		source map[string]any
		want   []string
		label  string
	}{
		{"xpath", map[string]any{
			"$Type":           "Forms$SelectorXPathSource",
			"XPathConstraint": "[Active = true()]",
		}, []string{"Selectable objects (XPath): [Active = true()]"}, ""},
		// Studio Pro keeps an XPath constraint's line breaks; each line must
		// stay inside the comment, or the output stops parsing.
		{"multi-line xpath", map[string]any{
			"$Type":           "Forms$SelectorXPathSource",
			"XPathConstraint": "[Active = true()\n  and Name != empty]\r\n[Archived = false()]",
		}, []string{"Selectable objects (XPath): [Active = true()", "and Name != empty]", "[Archived = false()]"}, ""},
		{"microflow", map[string]any{
			"$Type": "Forms$SelectorMicroflowSource",
			"DataSourceMicroflowSettings": map[string]any{
				"$Type":     "Forms$MicroflowSettings",
				"Microflow": "MyFirstModule.DS_Owners",
			},
		}, []string{"Selectable objects (microflow): MyFirstModule.DS_Owners"}, ""},
		// A label with a line break, written as it is under mdl 1, is a
		// multi-line value too.
		{"multi-line label", map[string]any{
			"$Type":           "Forms$SelectorXPathSource",
			"XPathConstraint": "[Active = true()]",
		}, []string{"Label: 'Owner", "of the order'"}, "Owner\nof the order"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, out := newMockCtx(t)
			parsed := parseRawWidget(ctx, storedReferenceSelector(tc.source, tc.label))
			if len(parsed) != 1 {
				t.Fatalf("expected 1 widget, got %d", len(parsed))
			}
			w := parsed[0]
			if w.SelectorAssociation != "MyFirstModule.Order_Owner" {
				t.Errorf("association = %q", w.SelectorAssociation)
			}
			if w.SelectorDisplayAttr != "MyFirstModule.Person.FullName" {
				t.Errorf("display attribute = %q", w.SelectorDisplayAttr)
			}

			outputWidgetMDLV3(ctx, w, 1)
			got := out.String()

			want := append([]string{
				"-- Forms$ReferenceSelector (refOwner)", "NOT re-executable",
				"Label: 'Owner", "Association: MyFirstModule.Order_Owner",
				"Attribute: MyFirstModule.Person.FullName", "OnChange: ", "ACT_OwnerChanged",
			}, tc.want...)
			for _, s := range want {
				if !strings.Contains(got, s) {
					t.Errorf("output lacks %q:\n%s", s, got)
				}
			}
			// Every line is a comment: executing the output must not build anything.
			for _, line := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "--") {
					t.Errorf("non-comment line %q in a widget MDL cannot author", line)
				}
			}
			// The rewrite guard learns of widgets MDL cannot author from describe.
			src := "create page MyFirstModule.P1 ( Title: 'P', Layout: Atlas_Core.Atlas_Default ) {\n" + got + "}\n"
			if _, errs := visitor.Build(src); len(errs) > 0 {
				t.Errorf("comment block does not parse: %v", errs)
			}
		})
	}
}

func TestDescribeReferenceSelector_ReportedToRewriteGuard(t *testing.T) {
	ctx, _ := newMockCtx(t)
	ctx.describeBody = &describeBodyState{dropped: map[string]bool{}}
	w := parseRawWidget(ctx, storedReferenceSelector(nil, "Owner"))[0]
	outputWidgetMDLV3(ctx, w, 0)
	if len(ctx.describeBody.unauthorable) != 1 || ctx.describeBody.unauthorable[0] != (unauthorableWidget{Type: "Forms$ReferenceSelector", Name: "refOwner"}) {
		t.Errorf("rewrite guard was told %v", ctx.describeBody.unauthorable)
	}
}
