// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3154. `{1} = $galTasks/Name` inside gallery galTasks's own
// template passed check and exec and mx check reported CE0117 "Error(s) in
// expression." at Text 'txtTask'. Inside a list widget its own name is not the
// row: it is the selection, if any. Measured on a blank 11.12.8 project for a
// gallery (with and without `itemSelection: Single`), a list view and a data
// grid column's custom content — all CE0117. The control, `$galS/Name` on a
// widget OUTSIDE a single-selection gallery, is 0 errors, so only the enclosing
// case is refused.
func TestTemplateParam3154_ListWidgetNameInsideItsOwnTemplateIsRefused(t *testing.T) {
	text := func(name, value string) *ast.WidgetV3 {
		return &ast.WidgetV3{Type: "dynamictext", Name: name, Properties: map[string]any{
			"Content":       "{1}",
			"ContentParams": []ast.ParamAssignmentV3{{Index: 1, Value: value}},
		}}
	}
	list := func(typ, name string, children ...*ast.WidgetV3) *ast.WidgetV3 {
		return &ast.WidgetV3{Type: typ, Name: name, Children: children}
	}
	widgets := []*ast.WidgetV3{
		list("gallery", "galTasks", list("template", "template1", text("txtTask", "$galTasks/Name"))),
		list("listview", "lvO", text("txtL", "$lvO/Name")),
		list("datagrid", "dgO", list("column", "colN", text("txtD", "$dgO/Name"))),
		// Controls: the row's own spelling, and the selection read from outside.
		list("gallery", "galS",
			text("cur", "$currentObject/Name"),
			text("bare", "Name")),
		text("txtOut", "$galS/Name"),
	}
	got := validateNamedObjectBindings(widgets, nil, "page M.P")
	var names []string
	for _, v := range got {
		if v.RuleID != "MDL-WIDGET34" {
			t.Errorf("rule = %s, want MDL-WIDGET34", v.RuleID)
		}
		if !strings.Contains(v.Suggestion, "$currentObject/Name") {
			t.Errorf("suggestion does not name $currentObject/Name: %q", v.Suggestion)
		}
		for _, n := range []string{"txtTask", "txtL", "txtD", "cur", "bare", "txtOut"} {
			if strings.Contains(v.Message, "`"+n+"`") {
				names = append(names, n)
			}
		}
	}
	if strings.Join(names, ",") != "txtTask,txtL,txtD" {
		t.Errorf("reported %v, want [txtTask txtL txtD]: %+v", names, got)
	}
}
