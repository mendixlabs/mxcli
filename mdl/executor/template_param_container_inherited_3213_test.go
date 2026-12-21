// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3213 (upstream mendixlabs/mxcli#2228): a text parameter that reads
// an attribute through a named data container, `$dv1.Amount`, qualified the
// attribute with the container's entity even when it inherits the attribute
// from a generalization — `Module.Child.Amount`, CE1613 at build. A bare
// `Amount` already resolved to the declaring entity. Written qualified,
// `$dv1.Module.Base.Amount` was prefixed once more, to
// `Module.Child.Module.Base.Amount`, which mx check cannot even load
// (ArgumentNullException setting the Attribute property). Both forms now store
// the declaring entity's qualified name, `Module.Base.Amount`, as Studio Pro
// does; describe prints `$dv1.Amount`, which replays to the same binding.
package executor

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const page3213 = `mdl 1;
create persistent entity MyFirstModule.Base3213 (Name: String(100), Amount: Decimal);
create persistent entity MyFirstModule.Child3213 extends MyFirstModule.Base3213 (Code: String(50));
create persistent entity MyFirstModule.Item3213 (Name: String(100));
create page MyFirstModule.Page3213 (Title: 'Page', Layout: Atlas_Core.Atlas_Default, Params: ($Child: MyFirstModule.Child3213)) {
  dataview dv1 (DataSource: $Child) {
    listview lv1 (DataSource: database from MyFirstModule.Item3213) {
      dynamictext text1 (Content: '{1} / {2}', ContentParams: ({1} = Name, {2} = $dv1.Amount))
    }
  }
};`

// storedTemplateParamAttrs returns the stored AttributeRef.Attribute of every
// template parameter of the named widget on the page, in order.
func storedTemplateParamAttrs(t *testing.T, exec *Executor, page, widget string) []string {
	t.Helper()
	_, raw := pageUnitByName(t, exec, page)
	var d bson.D
	if err := bson.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	var attrs []string
	seen := false
	walkStoredDocs(d, func(x bson.D) {
		if seen || afGet(x, "Name") != widget {
			return
		}
		seen = true
		walkStoredDocs(x, func(p bson.D) {
			if afGet(p, "$Type") != "Forms$ClientTemplateParameter" {
				return
			}
			attr := ""
			if ar, ok := afGet(p, "AttributeRef").(bson.D); ok {
				attr, _ = afGet(ar, "Attribute").(string)
			}
			attrs = append(attrs, attr)
		})
	})
	if !seen {
		t.Fatalf("no widget %s on %s", widget, page)
	}
	return attrs
}

func TestTemplateParamThroughContainerBindsDeclaringEntity(t *testing.T) {
	const want = "MyFirstModule.Base3213.Amount"
	for _, tc := range []struct{ name, value string }{
		{"short", "$dv1.Amount"},
		{"qualified declaring", "$dv1.MyFirstModule.Base3213.Amount"},
		{"qualified specialization", "$dv1.MyFirstModule.Child3213.Amount"},
		{"page parameter", "$Child.Amount"},
		{"page parameter qualified", "$Child.MyFirstModule.Base3213.Amount"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, out := openPedAppWithWidgets(t)
			if err := agreeExec(t, exec, page3213); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			out.Reset()
			alter := "mdl 1;\nalter page MyFirstModule.Page3213 {\n  replace text1 with { dynamictext text1 (Content: '{1} / {2}', ContentParams: ({1} = Name, {2} = " +
				tc.value + ")) };\n};"
			if err := agreeExec(t, exec, alter); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			attrs := storedTemplateParamAttrs(t, exec, "Page3213", "text1")
			if len(attrs) != 2 || attrs[1] != want {
				t.Fatalf("stored attributes %q; want {2} = %s", attrs, want)
			}
			// Control: the list view's own attribute is untouched.
			if attrs[0] != "MyFirstModule.Item3213.Name" {
				t.Errorf("{1} stored %q; want MyFirstModule.Item3213.Name", attrs[0])
			}
		})
	}
}

// The CREATE PAGE form (the issue's setup.mdl) builds the same binding, and
// describe's output replays to it.
func TestTemplateParamThroughContainerCreateAndReplay(t *testing.T) {
	exec, out := openPedAppWithWidgets(t)
	if err := agreeExec(t, exec, page3213); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if attrs := storedTemplateParamAttrs(t, exec, "Page3213", "text1"); len(attrs) != 2 || attrs[1] != "MyFirstModule.Base3213.Amount" {
		t.Fatalf("create stored %q; want {2} = MyFirstModule.Base3213.Amount", attrs)
	}
	d := describeOut(t, exec, "describe page MyFirstModule.Page3213;")
	if !strings.Contains(d, "{2} = $dv1.Amount") {
		t.Fatalf("describe does not print {2} = $dv1.Amount:\n%s", d)
	}
	replay := d // describe opens with its own `mdl 1;`
	if err := agreeExec(t, exec, replay); err != nil {
		t.Fatalf("replay: %v\n%s", err, replay)
	}
	if attrs := storedTemplateParamAttrs(t, exec, "Page3213", "text1"); len(attrs) != 2 || attrs[1] != "MyFirstModule.Base3213.Amount" {
		t.Errorf("replayed describe stored %q; want {2} = MyFirstModule.Base3213.Amount", attrs)
	}
}
