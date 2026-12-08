// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend"
	modelsdkbackend "github.com/mendixlabs/mxcli/mdl/backend/modelsdk"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/modelsdk/widgets/mpk"
)

// ako/mxcli#2759 (mendixlabs/mxcli#2024): a pluggable widget stored before its
// package gained a property is CE0463 ("the definition of this widget has
// changed") — measured on 11.12.6: a Combo box package with one added boolean
// property puts CE0463 on every stored combo box, and a new page with the same
// widget is clean. An `alter page … replace` that CHANGES such a widget
// reported "Altered page" and left the CE0463: the patch path keeps the stored
// Type, so the stale schema was written back. Only Studio Pro's Update widget,
// `fix widgets` or `widget sync` cleared it.
//
// A widget the statement changes is now reconciled with the installed package
// first (the reconciliation `widget sync` performs), then patched as before. A
// statement that restates the stored widget unchanged still writes nothing: it
// says nothing new about the widget, and a rewrite that updates widgets nobody
// touched would churn pages (ako/TestApp's excluded Logo pages hold stale Image
// widgets that `mx check` never reads).

const staleComboSetup = `mdl 1;
create enumeration MyFirstModule.Tone (Warm 'Warm', Cold 'Cold');
create persistent entity MyFirstModule.Toned (Tone: Enumeration(MyFirstModule.Tone), Label: String(50));
create page MyFirstModule.Toned_Edit (
  Params: { $Toned: MyFirstModule.Toned },
  Title: 'Edit',
  Layout: Atlas_Core.PopupLayout
) {
  dataview dv (DataSource: $Toned) {
    combobox cbTone (Attribute: Tone)
    textbox tbLabel (Attribute: Label)
  }
};`

// addComboProperty rewrites the copy's Combo box package as a newer release
// that declares one more property, probeFlag.
func addComboProperty(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "widgets", "com.mendix.widget.web.Combobox.mpk")
	src, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open package: %v", err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	added := false
	for _, f := range src.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == "Combobox.xml" {
			re := regexp.MustCompile(`(<propertyGroup caption="[^"]*">\s*<propertyGroup caption="[^"]*">)`)
			loc := re.FindIndex(data)
			if loc == nil {
				t.Fatal("Combobox.xml has no nested property group")
			}
			prop := `<property key="probeFlag" type="boolean" defaultValue="false"><caption>Probe flag</caption><description>Added</description></property>`
			data = append(append(append([]byte{}, data[:loc[1]]...), prop...), data[loc[1]:]...)
			added = true
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	src.Close()
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if !added {
		t.Fatal("package has no Combobox.xml")
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// storedComboKeys is the property keys of the stored cbTone's Type, and the
// entries of its Object/Type pairing that do not pair one to one: a property
// pointing at no type (the list marker is one), a type with no property, or a
// type with more than one. A widget mx accepts has some of the first two; a
// rewrite must add none, and none of the third.
func storedComboKeys(t *testing.T, exec *Executor) (map[string]bool, []string) {
	t.Helper()
	ctx := exec.newExecContext(context.Background())
	unit, err := ctx.Backend.GetRawUnitByName("page", "MyFirstModule.Toned_Edit")
	if err != nil || unit == nil {
		t.Fatalf("raw page: %v", err)
	}
	var doc bson.D
	if err := bson.Unmarshal(unit.Contents, &doc); err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	var broken []string
	found := false
	collectWidgets(doc, func(w *types.CustomWidgetInstance) {
		if w.WidgetName != "cbTone" {
			return
		}
		found = true
		for k := range storedPropertyTypes(w.RawType) {
			keys[k] = true
		}
		typeIDs := map[string]int{}
		ot, _ := bsonLookup(w.RawType, "ObjectType")
		pts, _ := bsonLookup(ot, "PropertyTypes")
		for _, pt := range bsonArray(pts) {
			if id, ok := bsonLookup(pt, "$ID"); ok {
				typeIDs[fmt.Sprint(id)] = 0
			}
		}
		props, _ := bsonLookup(w.RawObject, "Properties")
		for _, p := range bsonArray(props) {
			tp, _ := bsonLookup(p, "TypePointer")
			if _, ok := typeIDs[fmt.Sprint(tp)]; !ok {
				broken = append(broken, "a property points at no property type")
				continue
			}
			typeIDs[fmt.Sprint(tp)]++
		}
		for id, n := range typeIDs {
			if n != 1 {
				broken = append(broken, fmt.Sprintf("property type %s has %d properties", id, n))
			}
		}
	})
	if !found {
		t.Fatal("cbTone not stored")
	}
	return keys, broken
}

// staleComboProject is a PedApp copy whose cbTone was stored against the
// fixture's Combo box, in a session that reads the bumped package; unpaired is
// how many Type/Object entries the stored widget already leaves unpaired.
func staleComboProject(t *testing.T) (exec *Executor, out *bytes.Buffer, unpaired int) {
	t.Helper()
	e, o, dir := openPedAppCopy(t)
	exec, out = e, o
	// The installed packages, as a project has them: the page is written
	// against the fixture's own Combo box first.
	if err := copyPedAppTree(filepath.Join("..", "..", "testdata", "pedapp", "widgets"), filepath.Join(dir, "widgets")); err != nil {
		t.Fatal(err)
	}
	exec, out = reconnectPedApp(t, exec, dir)
	if err := agreeExec(t, exec, staleComboSetup); err != nil {
		t.Fatalf("setup: %v\n%s", err, out.String())
	}
	addComboProperty(t, dir)
	// The bumped package, read as the next mxcli invocation reads it: the
	// parsed definitions are cached per process, by path.
	mpk.ClearCache()
	t.Cleanup(mpk.ClearCache)
	exec, out = reconnectPedApp(t, exec, dir)

	keys, broken := storedComboKeys(t, exec)
	if keys["probeFlag"] {
		t.Fatal("the stored widget already has the new property: the control is void")
	}
	return exec, out, len(broken)
}

func TestAlterPageReplace_ReconcilesAStaleWidgetItChanges(t *testing.T) {
	exec, out, unpairedBefore := staleComboProject(t)

	same := "mdl 1;\nalter page MyFirstModule.Toned_Edit {\n  replace cbTone with {\n    combobox cbTone (Attribute: Tone)\n  };\n};"
	t.Run("restated unchanged: nothing written", func(t *testing.T) {
		out.Reset()
		if err := agreeExec(t, exec, same); err != nil {
			t.Fatalf("exec: %v\n%s", err, out.String())
		}
		if !strings.Contains(out.String(), "Unchanged page") {
			t.Errorf("want Unchanged:\n%s", out.String())
		}
		if keys, _ := storedComboKeys(t, exec); keys["probeFlag"] {
			t.Errorf("a widget the statement does not change was reconciled")
		}
	})

	changed := strings.Replace(same, "(Attribute: Tone)", "(Attribute: Tone, clearable: false)", 1)
	t.Run("changed: reconciled with the installed package", func(t *testing.T) {
		out.Reset()
		if err := agreeExec(t, exec, changed); err != nil {
			t.Fatalf("exec: %v\n%s", err, out.String())
		}
		assertReconciled(t, exec, out, unpairedBefore)
		out.Reset()
		if err := agreeExec(t, exec, changed); err != nil {
			t.Fatalf("re-run: %v", err)
		}
		if !strings.Contains(out.String(), "Unchanged page") {
			t.Errorf("re-run is not Unchanged:\n%s", out.String())
		}
	})
}

// assertReconciled checks cbTone was written against the installed package,
// paired, with the statement's change.
func assertReconciled(t *testing.T, exec *Executor, out *bytes.Buffer, unpairedBefore int) {
	t.Helper()
	keys, broken := storedComboKeys(t, exec)
	if !keys["probeFlag"] {
		t.Errorf("the stored Type still lacks the package's new property (CE0463)")
	}
	if len(broken) > unpairedBefore {
		t.Errorf("the rewrite left %d entries unpaired, the stored widget had %d: %v", len(broken), unpairedBefore, broken)
	}
	for _, b := range broken {
		if !strings.HasSuffix(b, "has 0 properties") && b != "a property points at no property type" {
			t.Errorf("Type and Object no longer pair: %s", b)
		}
	}
	if desc := describeOn(t, exec, out, "MyFirstModule.Toned_Edit"); !strings.Contains(desc, "clearable: false") {
		t.Errorf("the statement's change is not stored:\n%s", desc)
	}
}

// The CREATE OR MODIFY patch path (patchStoredPluggable) keeps the stored Type
// the same way, and is reconciled the same way.
func TestCreateOrModifyPage_ReconcilesAStaleWidgetItChanges(t *testing.T) {
	exec, out, unpairedBefore := staleComboProject(t)
	page := staleComboSetup[strings.Index(staleComboSetup, "create page"):]
	same := "mdl 1;\ncreate or modify " + strings.TrimPrefix(page, "create ")
	t.Run("restated unchanged: nothing written", func(t *testing.T) {
		out.Reset()
		if err := agreeExec(t, exec, same); err != nil {
			t.Fatalf("exec: %v\n%s", err, out.String())
		}
		if !strings.Contains(out.String(), "Unchanged page") {
			t.Errorf("want Unchanged:\n%s", out.String())
		}
		if keys, _ := storedComboKeys(t, exec); keys["probeFlag"] {
			t.Errorf("a widget the statement does not change was reconciled")
		}
	})
	changed := strings.Replace(same, "combobox cbTone (Attribute: Tone)", "combobox cbTone (Attribute: Tone, clearable: false)", 1)
	t.Run("changed: reconciled with the installed package", func(t *testing.T) {
		out.Reset()
		if err := agreeExec(t, exec, changed); err != nil {
			t.Fatalf("exec: %v\n%s", err, out.String())
		}
		assertReconciled(t, exec, out, unpairedBefore)
		out.Reset()
		if err := agreeExec(t, exec, changed); err != nil {
			t.Fatalf("re-run: %v", err)
		}
		if !strings.Contains(out.String(), "Unchanged page") {
			t.Errorf("re-run is not Unchanged:\n%s", out.String())
		}
	})
}

// reconnectPedApp closes exec and opens a fresh session on the copy in dir.
func reconnectPedApp(t *testing.T, exec *Executor, dir string) (*Executor, *bytes.Buffer) {
	t.Helper()
	if err := exec.Execute(&ast.DisconnectStmt{}); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	out := &bytes.Buffer{}
	next := New(out)
	next.SetBackendFactory(func() backend.FullBackend { return modelsdkbackend.New() })
	if err := next.Execute(&ast.ConnectStmt{Path: filepath.Join(dir, "PedApp.mpr")}); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = next.Execute(&ast.DisconnectStmt{}) })
	return next, out
}
