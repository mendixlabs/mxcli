// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#2923 (mendixlabs/mxcli#2064): a pluggable widget action that offers
// action variables — the Combo box's "On filter input change" offers
// filterInput — took `Filter = $cbKind` as the widget's selection: a
// Forms$PageVariable naming the widget with an empty SubKey. check and exec
// passed, describe printed it back, and mx check failed with CE0115.
//
// Measured on 11.12.6 with Combo box 2.5.1: the same mapping with
// SubKey "filterInput" is 0 errors, and with SubKey "nope" CE0115 again — mx
// checks the key. So `$cbKind` on an action of cbKind that offers exactly one
// action variable binds that variable, `$cbKind.<key>` names one, and a key the
// action does not offer is refused, naming the ones it does.

const actionVariableSetup = `mdl 1;
create enumeration MyFirstModule.ENUM_Kind (A 'A', B 'B');
create persistent entity MyFirstModule.Thing ( Kind: Enumeration(MyFirstModule.ENUM_Kind) );
create microflow MyFirstModule.OCH_Thing_Filter ($Filter: String)
begin
  log info node 'Probe' '{1}' with ({1} = $Filter);
end;
create page MyFirstModule.Thing_Edit (Title: 'Thing', Layout: Atlas_Core.PopupLayout, Params: ($Thing: MyFirstModule.Thing)) {
  dataview dvThing (DataSource: $Thing) {
    combobox cbKind (Label: 'Kind', Attribute: Kind)
  }
};`

func TestPluggableActionVariableArgument(t *testing.T) {
	alter := func(arg string) string {
		return "mdl 1;\nalter page MyFirstModule.Thing_Edit {\n  set ('onChangeFilterInputEvent': call microflow MyFirstModule.OCH_Thing_Filter(Filter = " +
			arg + ")) on cbKind;\n};"
	}
	for _, arg := range []string{"$cbKind", "$cbKind.filterInput"} {
		t.Run("alter "+arg, func(t *testing.T) {
			exec, out := actionVariableProject(t)
			out.Reset()
			if err := agreeExec(t, exec, alter(arg)); err != nil {
				t.Fatalf("exec: %v\n%s", err, out.String())
			}
			assertActionVariableBinding(t, exec, out)
		})
	}

	t.Run("create page", func(t *testing.T) {
		exec, out := actionVariableProject(t)
		src := strings.Replace(actionVariableSetup[strings.Index(actionVariableSetup, "create page"):],
			"combobox cbKind (Label: 'Kind', Attribute: Kind)",
			"combobox cbKind (Label: 'Kind', Attribute: Kind, onChangeFilterInputEvent: call microflow MyFirstModule.OCH_Thing_Filter(Filter = $cbKind))", 1)
		out.Reset()
		if err := agreeExec(t, exec, "mdl 1;\ncreate or replace "+strings.TrimPrefix(src, "create ")); err != nil {
			t.Fatalf("exec: %v\n%s", err, out.String())
		}
		assertActionVariableBinding(t, exec, out)
	})

	t.Run("a key the action does not offer is refused", func(t *testing.T) {
		exec, out := actionVariableProject(t)
		err := afRun(t, exec, alter("$cbKind.nope"))
		if err == nil || !strings.Contains(err.Error(), "filterInput") {
			t.Fatalf("want a refusal naming filterInput, got %v\n%s", err, out.String())
		}
		if _, sub := storedFilterMapping(t, exec); sub != "" {
			t.Errorf("a refused statement wrote the mapping (SubKey %q)", sub)
		}
	})
}

// assertActionVariableBinding checks the stored mapping, that describe prints
// it in a form that re-creates it, and that re-running describe's text writes
// nothing.
func assertActionVariableBinding(t *testing.T, exec *Executor, out *bytes.Buffer) {
	t.Helper()
	widget, sub := storedFilterMapping(t, exec)
	if widget != "cbKind" || sub != "filterInput" {
		t.Fatalf("stored Variable {Widget: %q, SubKey: %q}, want {cbKind, filterInput} (empty SubKey is CE0115)", widget, sub)
	}
	desc := describeOn(t, exec, out, "MyFirstModule.Thing_Edit")
	if !strings.Contains(desc, "Filter = $cbKind.filterInput") {
		t.Fatalf("describe does not print the action variable:\n%s", desc)
	}
	out.Reset()
	if err := agreeExec(t, exec, desc); err != nil {
		t.Fatalf("re-exec describe: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Unchanged") {
		t.Errorf("re-running describe's text is not Unchanged:\n%s", out.String())
	}
	if w, s := storedFilterMapping(t, exec); w != "cbKind" || s != "filterInput" {
		t.Errorf("after describe -> exec: {Widget: %q, SubKey: %q}", w, s)
	}
}

func actionVariableProject(t *testing.T) (*Executor, *bytes.Buffer) {
	t.Helper()
	exec, out, dir := openPedAppCopy(t)
	if err := copyPedAppTree(filepath.Join("..", "..", "testdata", "pedapp", "widgets"), filepath.Join(dir, "widgets")); err != nil {
		t.Fatal(err)
	}
	exec, out = reconnectPedApp(t, exec, dir)
	if err := agreeExec(t, exec, actionVariableSetup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	return exec, out
}

// storedFilterMapping is the Variable of the stored mapping for
// OCH_Thing_Filter's Filter parameter: its Widget and SubKey.
func storedFilterMapping(t *testing.T, exec *Executor) (widget, subKey string) {
	t.Helper()
	ctx := exec.newExecContext(context.Background())
	unit, err := ctx.Backend.GetRawUnitByName("page", "MyFirstModule.Thing_Edit")
	if err != nil || unit == nil {
		t.Fatalf("raw page: %v", err)
	}
	var doc bson.D
	if err := bson.Unmarshal(unit.Contents, &doc); err != nil {
		t.Fatal(err)
	}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case bson.D:
			if bsonString(x, "$Type") == "Forms$MicroflowParameterMapping" &&
				strings.HasSuffix(bsonString(x, "Parameter"), ".Filter") {
				if pv, ok := docField(x, "Variable"); ok {
					widget, subKey = bsonString(pv, "Widget"), bsonString(pv, "SubKey")
				}
			}
			for _, e := range x {
				walk(e.Value)
			}
		case bson.A:
			for _, el := range x {
				walk(el)
			}
		}
	}
	walk(doc)
	return widget, subKey
}
