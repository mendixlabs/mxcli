// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#2579 (upstream mendixlabs/mxcli#1941): `list page templates`,
// `describe page template` that re-executes, `create page template` and
// `drop page template`.
func TestPageTemplate_CreateDescribeDrop_2579(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)

	const create = `mdl 1;
/** An edit form. */
create page template MyFirstModule.PT_Edit (
  Layout: Atlas_Core.PopupLayout, TemplateType: Edit, DisplayName: 'My edit form',
  Category: 'Forms', CategoryWeight: 10
) {
  layoutgrid lg1 {
    row {
      column (DesktopWidth: AutoFill) {
        dataview dv1 (FormOrientation: Vertical) {
          textbox tb1 (Label: 'Name')
          footer {
            actionbutton save1 (Caption: 'Save', Action: save changes close page, ButtonStyle: Primary)
          }
        }
      }
    }
  }
};`
	if err := agreeExec(t, exec, create); err != nil {
		t.Fatalf("create: %v\n%s", err, out.String())
	}
	d := describeOut(t, exec, "describe page template MyFirstModule.PT_Edit;")
	for _, want := range []string{
		"create or modify page template MyFirstModule.PT_Edit",
		"Layout: Atlas_Core.PopupLayout",
		"TemplateType: Edit",
		"DisplayName: 'My edit form'",
		"CategoryWeight: 10",
		"An edit form.",
		"textbox tb1",
	} {
		if !strings.Contains(d, want) {
			t.Errorf("describe lacks %q:\n%s", want, d)
		}
	}
	l := describeOut(t, exec, "list page templates in MyFirstModule;")
	if !strings.Contains(l, "MyFirstModule.PT_Edit") || !strings.Contains(l, "Atlas_Core.PopupLayout") {
		t.Errorf("list lacks the template or its layout:\n%s", l)
	}

	// A second create without `or modify` is refused; the describe output
	// re-executes to an unchanged template.
	if err := agreeExec(t, exec, create); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("a second create was not refused: %v", err)
	}
	out.Reset()
	if err := agreeExec(t, exec, "mdl 1;\n"+d); err != nil {
		t.Fatalf("describe → exec: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Unchanged page template MyFirstModule.PT_Edit") {
		t.Errorf("describe → exec changed the template:\n%s", out.String())
	}

	// Studio Pro-authored templates: describe → exec leaves them as stored —
	// thumbnail, canvas, a pluggable widget's stored Type and Object, and a
	// call with no argument at all (Tablet_Blank).
	for _, name := range []string{"Form_Vertical_Edit", "Tablet_Blank", "List_Columns", "Dashboard_Action_Center"} {
		qn := "Atlas_Web_Content." + name
		atlas := describeOut(t, exec, "describe page template "+qn+";")
		out.Reset()
		if err := agreeExec(t, exec, "mdl 1;\n"+atlas); err != nil {
			t.Fatalf("%s describe → exec: %v\n%s", qn, err, out.String())
		}
		if !strings.Contains(out.String(), "Unchanged page template "+qn) {
			t.Errorf("describe → exec of %s rewrote it:\n%s", qn, out.String())
		}
	}

	if err := agreeExec(t, exec, "mdl 1;\ndrop page template MyFirstModule.PT_Edit;"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if err := agreeExec(t, exec, "mdl 1;\ndrop page template MyFirstModule.PT_Edit;"); err == nil {
		t.Error("a second drop was not refused")
	}
}
