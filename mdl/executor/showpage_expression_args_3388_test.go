// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3388: a button's show page argument that is not the context
// object itself — a literal for a String or Integer page parameter, an
// attribute path, an object reached over an association — was kept by the
// builder and then dropped by the writer, which only wrote mappings naming a
// page parameter, snippet parameter or grid selection. check and exec passed,
// mx check reported CE1571, and describe printed `= $currentObject` for every
// parameter, whatever its type.
//
// Studio Pro stores such an argument as a Forms$PageParameterMapping whose
// Argument is the expression and whose Variable is null (ako/testapp,
// WorkflowCommons: `$currentObject/…_WorkflowSubProcess/System.WorkflowSubProcess`
// on a button in a Data grid 2 column). mx check 11.18.0 builds that shape at 0
// errors with the context-object parameter still inferred (no mapping for it).
// A path that stops at the association is CE0117 there, so mxcli adds the
// entity step the association leads to.
package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const setup3388 = `mdl 1;
create persistent entity MyFirstModule.Ord3388 (Nr: Integer, Note: String(200));
create persistent entity MyFirstModule.Cust3388 (Name: String(100));
create association MyFirstModule.Ord3388_Cust3388 from MyFirstModule.Ord3388 to MyFirstModule.Cust3388;
create page MyFirstModule.OrdTab3388 (Title: 'o', Layout: Atlas_Core.Atlas_Default, Params: ($Ord: MyFirstModule.Ord3388, $Tab: String)) { dynamictext t (Content: 'x') };
create page MyFirstModule.OrdNr3388 (Title: 'o', Layout: Atlas_Core.Atlas_Default, Params: ($Ord: MyFirstModule.Ord3388, $N: Integer)) { dynamictext t (Content: 'x') };
create page MyFirstModule.Cust3388_View (Title: 'o', Layout: Atlas_Core.Atlas_Default, Params: ($Cust: MyFirstModule.Cust3388)) { dynamictext t (Content: 'x') };
create page MyFirstModule.Ord3388_View (Title: 'o', Layout: Atlas_Core.Atlas_Default, Params: ($Ord: MyFirstModule.Ord3388)) { dynamictext t (Content: 'x') };
`

// storedShowPageArguments returns the Parameter → Argument of every
// Forms$PageParameterMapping on the named widget of the named page, and
// whether any of them carries a Variable.
func storedShowPageArguments(t *testing.T, exec *Executor, page, widget string) (args map[string]string, withVariable bool) {
	t.Helper()
	_, raw := pageUnitByName(t, exec, page)
	var d bson.D
	if err := bson.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	args = map[string]string{}
	found := false
	walkStoredDocs(d, func(x bson.D) {
		if found || afGet(x, "Name") != widget {
			return
		}
		found = true
		walkStoredDocs(x, func(p bson.D) {
			if afGet(p, "$Type") != "Forms$PageParameterMapping" {
				return
			}
			param, _ := afGet(p, "Parameter").(string)
			arg, _ := afGet(p, "Argument").(string)
			args[param] = arg
			if v := afGet(p, "Variable"); v != nil {
				withVariable = true
			}
		})
	})
	if !found {
		t.Fatalf("no widget %s on page %s", widget, page)
	}
	return args, withVariable
}

func TestShowPageExpressionArgumentIsStored_3388(t *testing.T) {
	for _, tc := range []struct {
		name, action string
		// stored is the Parameter → Argument the button must store; the
		// context-object parameter is inferred and has no mapping.
		stored   map[string]string
		describe string
	}{
		{
			name:     "string literal",
			action:   "show page MyFirstModule.OrdTab3388(Ord = $currentObject, Tab = 'x')",
			stored:   map[string]string{"MyFirstModule.OrdTab3388.Tab": "'x'"},
			describe: "show page MyFirstModule.OrdTab3388(Ord = $currentObject, Tab = 'x')",
		},
		{
			name:     "integer literal",
			action:   "show page MyFirstModule.OrdNr3388(Ord = $currentObject, N = 5)",
			stored:   map[string]string{"MyFirstModule.OrdNr3388.N": "5"},
			describe: "show page MyFirstModule.OrdNr3388(Ord = $currentObject, N = 5)",
		},
		{
			name:     "attribute path",
			action:   "show page MyFirstModule.OrdTab3388(Ord = $currentObject, Tab = $currentObject/Note)",
			stored:   map[string]string{"MyFirstModule.OrdTab3388.Tab": "$currentObject/Note"},
			describe: "show page MyFirstModule.OrdTab3388(Ord = $currentObject, Tab = $currentObject/Note)",
		},
		{
			name:     "association path with entity step",
			action:   "show page MyFirstModule.Cust3388_View(Cust = $currentObject/MyFirstModule.Ord3388_Cust3388/MyFirstModule.Cust3388)",
			stored:   map[string]string{"MyFirstModule.Cust3388_View.Cust": "$currentObject/MyFirstModule.Ord3388_Cust3388/MyFirstModule.Cust3388"},
			describe: "show page MyFirstModule.Cust3388_View(Cust = $currentObject/MyFirstModule.Ord3388_Cust3388/MyFirstModule.Cust3388)",
		},
		{
			// mx check 11.18.0: the bare association is CE0117, so the entity
			// step it leads to is added.
			name:     "association path without entity step",
			action:   "show page MyFirstModule.Cust3388_View(Cust = $currentObject/MyFirstModule.Ord3388_Cust3388)",
			stored:   map[string]string{"MyFirstModule.Cust3388_View.Cust": "$currentObject/MyFirstModule.Ord3388_Cust3388/MyFirstModule.Cust3388"},
			describe: "show page MyFirstModule.Cust3388_View(Cust = $currentObject/MyFirstModule.Ord3388_Cust3388/MyFirstModule.Cust3388)",
		},
		{
			// Control: the context object alone is still inferred, no mapping.
			name:     "context object only",
			action:   "show page MyFirstModule.Ord3388_View(Ord = $currentObject)",
			stored:   map[string]string{},
			describe: "show page MyFirstModule.Ord3388_View(Ord = $currentObject)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, out := openPedAppWithWidgets(t)
			src := setup3388 + "create page MyFirstModule.Host3388 (Title: 'p', Layout: Atlas_Core.Atlas_Default, Params: ($Ord: MyFirstModule.Ord3388)) {\n" +
				"  dataview dv (DataSource: $Ord) { actionbutton b3388 (Caption: 'x', Action: " + tc.action + ") }\n};"
			if err := agreeExec(t, exec, src); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			args, withVariable := storedShowPageArguments(t, exec, "Host3388", "b3388")
			if !equalStringMaps(args, tc.stored) || withVariable {
				t.Errorf("stored mappings %v (a Variable: %v); want %v with Variable null", args, withVariable, tc.stored)
			}
			if d := describeOut(t, exec, "describe page MyFirstModule.Host3388;"); !strings.Contains(d, tc.describe) {
				t.Errorf("describe does not print %q:\n%s", tc.describe, d)
			}
		})
	}
}

// A grid row, where the context object is the row: the literal is stored
// the same way.
func TestShowPageExpressionArgumentInGridRow_3388(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)
	src := setup3388 + `create page MyFirstModule.Grid3388 (Title: 'p', Layout: Atlas_Core.Atlas_Default) {
  datagrid g3388 (DataSource: database from MyFirstModule.Ord3388) {
    column (Attribute: Nr, Caption: 'Nr') {
      actionbutton b3388 (Caption: 'x', Action: show page MyFirstModule.OrdTab3388(Ord = $currentObject, Tab = 'row'))
    }
  }
};`
	if err := agreeExec(t, exec, src); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	args, _ := storedShowPageArguments(t, exec, "Grid3388", "b3388")
	if want := map[string]string{"MyFirstModule.OrdTab3388.Tab": "'row'"}; !equalStringMaps(args, want) {
		t.Errorf("stored mappings %v; want %v", args, want)
	}
}

// ALTER builds the action against a stored page whose context it does not
// walk; a literal argument is stored there too.
func TestAlterShowPageExpressionArgumentIsStored_3388(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)
	src := setup3388 + `create page MyFirstModule.Host3388 (Title: 'p', Layout: Atlas_Core.Atlas_Default, Params: ($Ord: MyFirstModule.Ord3388)) {
  dataview dv (DataSource: $Ord) { actionbutton b3388 (Caption: 'x', Action: show page MyFirstModule.Ord3388_View(Ord = $currentObject)) }
};
alter page MyFirstModule.Host3388 {
  set (Action: show page MyFirstModule.OrdTab3388(Ord = $currentObject, Tab = 'x')) on b3388;
};`
	if err := agreeExec(t, exec, src); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	args, _ := storedShowPageArguments(t, exec, "Host3388", "b3388")
	if want := map[string]string{"MyFirstModule.OrdTab3388.Tab": "'x'"}; !equalStringMaps(args, want) {
		t.Errorf("stored mappings %v; want %v", args, want)
	}
}

func equalStringMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
