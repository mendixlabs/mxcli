// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// #3011: `Visible: '"Status" in (Running)'` — DESCRIBE's attribute-condition
// line pasted as a quoted string — passed check and exec, and was stored as the
// expression `"Status" in (Running)`: mxbuild CE0117 "Error(s) in expression."
// A Mendix expression has no `in` operator; the attribute form is written bare.
func mdlWidget58(t *testing.T, src string) []string {
	t.Helper()
	prog, errs := visitor.Build("mdl 1;\n" + src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	var out []string
	for _, v := range ValidateWidgetProperties(prog, "") {
		if v.RuleID == "MDL-WIDGET58" {
			out = append(out, v.Message)
		}
	}
	return out
}

func TestVisibleInListAsExpression_Reported_3011(t *testing.T) {
	for _, src := range []string{
		`alter page M.P { set (Visible: '"Status" in (Running)') on txtRunning; };`,
		`alter page M.P { set (Editable: 'Status in (Draft, empty)') on tb1; };`,
		`create page M.P (title: 'P', layout: Atlas_Core.Atlas_Default) {
  dataview dv1 (DataSource: database M.E) { dynamictext t1 (Content: 'x', Visible: 'Status in (Running)') }
};`,
	} {
		if got := mdlWidget58(t, src); len(got) != 1 {
			t.Errorf("want one MDL-WIDGET58, got %q\n%s", got, src)
		}
	}
}

// CONTROL: the attribute form written bare, and a real expression, are fine.
func TestVisibleInListAsExpression_ControlsAccepted_3011(t *testing.T) {
	for _, src := range []string{
		`alter page M.P { set (Visible: "Status" in (Running)) on txtRunning; };`,
		`alter page M.P { set (Visible: $currentObject/Status = M.Status.Running) on txtRunning; };`,
		`alter page M.P { set (Visible: '$currentObject/Name != ''in (x)''') on t1; };`,
	} {
		if got := mdlWidget58(t, src); len(got) != 0 {
			t.Errorf("control reported: %s\n%s", strings.Join(got, "\n"), src)
		}
	}
}
