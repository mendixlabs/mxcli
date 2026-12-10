// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/internal/testutil"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/sdk/widgets/mpk"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// The built-in definitions (sdk/widgets/definitions/) are hand-written and win
// over anything generated from the project's package, so a structural property
// they do not declare had no way in: the barcode scanner's `barcodeFormats`
// object list was refused as "not a container of barcodescanner" (MDL-WIDGET26)
// while `check` also demanded it be set (MDL-WIDGET56, CE0642), and the property
// form is refused by design (MDL-WIDGET27). The registry now merges in the
// object lists and widget slots the installed package declares and the built-in
// does not.

// testdataPackageStructure indexes the isList object properties and the
// widgets-typed properties of every package in the expr-checker fixture.
func testdataPackageStructure(t *testing.T) (lists, slots map[string][]string) {
	t.Helper()
	dir := filepath.Join("..", "..", "testdata", "expr-checker", "widgets")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read widget testdata: %v", err)
	}
	lists, slots = map[string][]string{}, map[string][]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".mpk") {
			continue
		}
		defs, err := mpk.ParseMPKAll(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		for _, d := range defs {
			for _, p := range d.Properties {
				switch {
				case p.Type == "object" && p.IsList:
					lists[d.ID] = append(lists[d.ID], p.Key)
				case p.Type == "widgets":
					slots[d.ID] = append(slots[d.ID], p.Key)
				}
			}
		}
	}
	return lists, slots
}

// builtinRegistryFor loads the registry the page builder and the validator use
// for projectPath, with no user-global definitions in the way.
func builtinRegistryFor(t *testing.T, projectPath string) *WidgetRegistry {
	t.Helper()
	testutil.SetHome(t, t.TempDir())
	reg, err := NewWidgetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.LoadUserDefinitions(projectPath); err != nil {
		t.Fatal(err)
	}
	return reg
}

func defDeclaresKey(def *WidgetDefinition, key string) (list, slot bool) {
	for _, ol := range def.ObjectLists {
		list = list || ol.PropertyKey == key
	}
	mappings := append([]PropertyMapping(nil), def.PropertyMappings...)
	slots := append([]ChildSlotMapping(nil), def.ChildSlots...)
	for _, m := range def.Modes {
		mappings = append(mappings, m.PropertyMappings...)
		slots = append(slots, m.ChildSlots...)
	}
	for _, m := range mappings {
		if m.PropertyKey == key {
			list, slot = true, true
		}
	}
	for _, s := range slots {
		slot = slot || s.PropertyKey == key
	}
	return list, slot
}

// Every object list and widget slot of every built-in widget whose package is
// in testdata must be reachable from MDL once the project is loaded.
func TestBuiltinDefsReachEveryObjectListAndSlot(t *testing.T) {
	lists, slots := testdataPackageStructure(t)
	embedded, err := NewWidgetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg := builtinRegistryFor(t, projectFixture(t))
	compared := 0
	for _, builtin := range embedded.All() {
		def, ok := reg.GetByWidgetID(builtin.WidgetID)
		if !ok {
			t.Errorf("%s: built-in lost from the loaded registry", builtin.MDLName)
			continue
		}
		for _, key := range lists[def.WidgetID] {
			compared++
			if inList, _ := defDeclaresKey(def, key); !inList {
				t.Errorf("%s: object list %q is not reachable — no container and no mapping", def.MDLName, key)
			}
		}
		for _, key := range slots[def.WidgetID] {
			compared++
			if _, inSlot := defDeclaresKey(def, key); !inSlot {
				t.Errorf("%s: widget slot %q is not reachable — no container", def.MDLName, key)
			}
		}
	}
	if compared == 0 {
		t.Fatal("no object list or slot compared; the test cannot detect anything")
	}
}

// Control: the embedded definition itself is not mutated, and an explicit
// entry of a built-in wins over the package-derived one.
func TestBuiltinObjectListMergeKeepsExplicitEntries(t *testing.T) {
	embedded, err := NewWidgetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	bs, _ := embedded.Get("barcodescanner")
	if len(bs.ObjectLists) != 0 {
		t.Fatalf("embedded barcodescanner already declares %d object lists; the regression test needs a built-in that does not", len(bs.ObjectLists))
	}
	reg := builtinRegistryFor(t, projectFixture(t))
	for _, builtin := range embedded.All() {
		def, _ := reg.GetByWidgetID(builtin.WidgetID)
		for i, ol := range builtin.ObjectLists {
			if def.ObjectLists[i].MDLContainer != ol.MDLContainer || def.ObjectLists[i].PropertyKey != ol.PropertyKey {
				t.Errorf("%s: explicit object list %d replaced: %+v → %+v", def.MDLName, i, ol, def.ObjectLists[i])
			}
		}
		for i, s := range builtin.ChildSlots {
			if def.ChildSlots[i] != s {
				t.Errorf("%s: explicit slot %d replaced: %+v → %+v", def.MDLName, i, s, def.ChildSlots[i])
			}
		}
	}
	// A fresh registry still knows nothing of the package: nothing leaked
	// into shared state.
	again, _ := NewWidgetRegistry()
	if bs2, _ := again.Get("barcodescanner"); len(bs2.ObjectLists) != 0 {
		t.Error("the merge mutated the embedded definition")
	}
}

const barcodeFormatsSetup = `create persistent entity MyFirstModule.Scan (Code: String(200));`

const barcodeFormatsPage = `create page MyFirstModule.ScanPage (Title: 'Scan', Layout: Atlas_Core.Atlas_Default, Params: ($Scan: MyFirstModule.Scan)) {
  dataview dvScan (DataSource: $Scan) {
    barcodescanner bs (datasource: Code, useAllFormats: false) {
      barcodeformat f1 (barcodeFormat: 'QR_CODE')
      barcodeformat f2 (barcodeFormat: 'EAN_13')
    }
  }
};`

// check accepts the block form for the object list, and no longer reports it
// as an unset required property.
func TestBarcodeScannerFormatsBlockPassesCheck(t *testing.T) {
	reg := LoadWidgetRegistry(projectFixture(t))
	prog, errs := visitor.Build(barcodeFormatsPage)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, v := range ValidateWidgetPropertiesForStatement(prog.Statements[0], reg) {
		if v.RuleID == "MDL-WIDGET26" || v.RuleID == "MDL-WIDGET56" || strings.Contains(v.Message, "barcodeFormat") {
			t.Errorf("%s: %s", v.RuleID, v.Message)
		}
	}
	// Control: an unknown container is still refused.
	bad := strings.Replace(barcodeFormatsPage, "barcodeformat f2", "barcodeformatz f2", 1)
	prog, _ = visitor.Build(bad)
	found := false
	for _, v := range ValidateWidgetPropertiesForStatement(prog.Statements[0], reg) {
		found = found || v.RuleID == "MDL-WIDGET26"
	}
	if !found {
		t.Error("an undeclared container passed check")
	}
}

// barcodeFormatsStored returns the barcodeFormat value of each stored item of
// the scanner's barcodeFormats list.
func barcodeFormatsStored(t *testing.T, widget bson.D) []string {
	t.Helper()
	var listTypeID, formatTypeID string
	for _, pt := range bsonDocs(bsonValue(bsonDocField(bsonDocField(widget, "Type"), "ObjectType"), "PropertyTypes")) {
		if bsonString(pt, "PropertyKey") != "barcodeFormats" {
			continue
		}
		listTypeID = bsonIDKey(bsonValue(pt, "$ID"))
		for _, sub := range bsonDocs(bsonValue(bsonDocField(bsonDocField(pt, "ValueType"), "ObjectType"), "PropertyTypes")) {
			if bsonString(sub, "PropertyKey") == "barcodeFormat" {
				formatTypeID = bsonIDKey(bsonValue(sub, "$ID"))
			}
		}
	}
	if listTypeID == "" || formatTypeID == "" {
		t.Fatal("the stored type declares no barcodeFormats/barcodeFormat")
	}
	var got []string
	for _, prop := range bsonDocs(bsonValue(bsonDocField(widget, "Object"), "Properties")) {
		if bsonIDKey(bsonValue(prop, "TypePointer")) != listTypeID {
			continue
		}
		for _, obj := range bsonDocs(bsonValue(bsonDocField(prop, "Value"), "Objects")) {
			for _, sp := range bsonDocs(bsonValue(obj, "Properties")) {
				if bsonIDKey(bsonValue(sp, "TypePointer")) == formatTypeID {
					got = append(got, bsonString(bsonDocField(sp, "Value"), "PrimitiveValue"))
				}
			}
		}
	}
	return got
}

func TestBarcodeScannerFormatsBlockIsWrittenAndRoundTrips(t *testing.T) {
	exec, out := pageFixtureExecutor(t)
	run(t, exec, barcodeFormatsSetup)
	run(t, exec, barcodeFormatsPage)
	doc := storedUnitDoc(t, exec, unitIDByName(t, exec, "page", "ScanPage"))
	got := barcodeFormatsStored(t, namedDoc(t, doc, "bs"))
	if strings.Join(got, ",") != "QR_CODE,EAN_13" {
		t.Fatalf("stored barcodeFormats = %v, want [QR_CODE EAN_13]", got)
	}

	out.Reset()
	run(t, exec, "describe page MyFirstModule.ScanPage")
	described := out.String()
	// An object-list item stores no name, so the block comes back unnamed.
	for _, want := range []string{"barcodeformat (barcodeFormat: 'QR_CODE')", "barcodeformat (barcodeFormat: 'EAN_13')"} {
		if !strings.Contains(described, want) {
			t.Errorf("describe lacks %q:\n%s", want, described)
		}
	}
	out.Reset()
	run(t, exec, described)
	if !strings.Contains(out.String(), "Unchanged page") {
		t.Errorf("re-running describe rewrote the page:\n%s", out.String())
	}
}

// A merged widget slot on a definition with modes (the combo box) must be
// written, not only accepted by check: the engine builds from the selected
// mode's slots alone, so a top-level-only slot would be dropped.
func TestComboBoxMergedFooterSlotIsWritten(t *testing.T) {
	exec, _ := pageFixtureExecutor(t)
	run(t, exec, `create enumeration MyFirstModule.Colour (Red 'Red', Blue 'Blue');
create persistent entity MyFirstModule.Chore (Title: String(100), Colour: Enumeration(MyFirstModule.Colour));`)
	run(t, exec, `create page MyFirstModule.Footer (Title: 'Footer', Layout: Atlas_Core.Atlas_Default, Params: ($Chore: MyFirstModule.Chore)) {
  dataview dvChore (DataSource: $Chore) {
    combobox cbColour (Label: 'Colour', Attribute: Colour, showFooter: true) {
      menufootercontent { dynamictext footerText (Content: 'Pick one') }
    }
  }
};`)
	doc := storedUnitDoc(t, exec, unitIDByName(t, exec, "page", "Footer"))
	cb := namedDoc(t, doc, "cbColour")
	// footerText is stored inside the combo box, i.e. in its slot.
	_ = namedDoc(t, cb, "footerText")
}
