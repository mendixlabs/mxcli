// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3214 (upstream mendixlabs/mxcli#2229): a show page action on a
// Data grid 2 control-bar button passing the grid's selection,
// `show page P(Order = $dataGrid1)`, lost its argument when ALTER PAGE wrote the
// button — REPLACE and INSERT stored an empty ParameterMappings, SET reported
// "Unchanged page" — check passed and mx check reported CE1571. CREATE PAGE
// knows it is in the grid's control bar as it walks the tree; an ALTER now asks
// the stored document.
package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const page3214 = `mdl 1;
create persistent entity MyFirstModule.Order3214 (Name: String(100));
create page MyFirstModule.Order3214_Edit (
  Title: 'Edit order',
  Layout: Atlas_Core.PopupLayout,
  Params: ( $Order: MyFirstModule.Order3214 )
) {
  dataview dv1 (DataSource: $Order) {
    dynamictext text1 (Content: '{1}', ContentParams: ({1} = Name))
  }
};
create page MyFirstModule.Page3214 (Title: 'Page', Layout: Atlas_Core.Atlas_Default) {
  datagrid dataGrid1 (DataSource: database from MyFirstModule.Order3214, Selection: Single) {
    controlbar {
      actionbutton btnEdit (Caption: 'Edit', Action: show page MyFirstModule.Order3214_Edit(Order = $dataGrid1))
    }
    column (Attribute: Name, Caption: 'Name')
  }
};`

// storedShowPageWidgetArg returns how many Forms$PageParameterMapping the
// button's action stores, and the Widget its first one's Variable names.
func storedShowPageWidgetArg(t *testing.T, exec *Executor, button string) (n int, widget string) {
	t.Helper()
	_, raw := pageUnitByName(t, exec, "Page3214")
	var d bson.D
	if err := bson.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	found := false
	walkStoredDocs(d, func(x bson.D) {
		if found || afGet(x, "Name") != button {
			return
		}
		found = true
		walkStoredDocs(x, func(p bson.D) {
			if afGet(p, "$Type") != "Forms$PageParameterMapping" {
				return
			}
			n++
			if v, ok := afGet(p, "Variable").(bson.D); ok && widget == "" {
				widget, _ = afGet(v, "Widget").(string)
			}
		})
	})
	if !found {
		t.Fatalf("no widget %s on the page", button)
	}
	return n, widget
}

func TestAlterShowPageKeepsGridSelectionArgument_3214(t *testing.T) {
	const action = "show page MyFirstModule.Order3214_Edit(Order = $dataGrid1)"
	for _, tc := range []struct{ name, stmt, button string }{
		{"replace", "replace btnEdit with { actionbutton btnEdit (Caption: 'Edit order', Action: " + action + ") };", "btnEdit"},
		{"insert", "insert after btnEdit { actionbutton btnEdit2 (Caption: 'Edit 2', Action: " + action + ") };", "btnEdit2"},
		{"insert into", "insert into dataGrid1.controlbar { actionbutton btnEdit2 (Caption: 'Edit 2', Action: " + action + ") };", "btnEdit2"},
		{"set", "set (Caption: 'Edit order', Action: " + action + ") on btnEdit;", "btnEdit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, out := openPedAppWithWidgets(t)
			if err := agreeExec(t, exec, page3214); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			// Control: CREATE PAGE stores the mapping naming the grid.
			if n, w := storedShowPageWidgetArg(t, exec, "btnEdit"); n != 1 || w != "dataGrid1" {
				t.Fatalf("create page stored %d mappings, Widget %q; want 1 naming dataGrid1", n, w)
			}
			out.Reset()
			if err := agreeExec(t, exec, "mdl 1;\nalter page MyFirstModule.Page3214 {\n  "+tc.stmt+"\n};"); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			if n, w := storedShowPageWidgetArg(t, exec, tc.button); n != 1 || w != "dataGrid1" {
				t.Errorf("%s stored %d mappings, Widget %q; want 1 naming dataGrid1", tc.button, n, w)
			}
			if d := describeOut(t, exec, "describe page MyFirstModule.Page3214;"); !strings.Contains(d, "(Order = $dataGrid1)") ||
				strings.Contains(d, "(Order = $currentObject)") {
				t.Errorf("describe does not print the grid selection argument:\n%s", d)
			}
		})
	}
}

// Control: outside the grid's control bar `$dataGrid1` is not the selection
// the action can pass, and ALTER still does not store it as one.
func TestAlterShowPageGridSelectionOnlyInControlBar_3214(t *testing.T) {
	exec, _ := openPedAppWithWidgets(t)
	if err := agreeExec(t, exec, page3214+`
alter page MyFirstModule.Page3214 {
  insert after dataGrid1 { actionbutton btnOutside (Caption: 'Out', Action: show page MyFirstModule.Order3214_Edit(Order = $dataGrid1)) };
};`); err != nil {
		// A refusal is also correct; storing the selection is not.
		return
	}
	if _, w := storedShowPageWidgetArg(t, exec, "btnOutside"); w == "dataGrid1" {
		t.Errorf("btnOutside, outside the control bar, stored the grid selection of dataGrid1")
	}
}
