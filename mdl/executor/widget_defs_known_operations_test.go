// SPDX-License-Identifier: Apache-2.0

// A definition `widget init` generates must be one the registry's loader
// accepts (ako/mxcli#3263, upstream mendixlabs/mxcli#2242).
//
// Reported: with the Marketplace Document Viewer installed, v0.39.0 generated
// documentviewer.def.json with `"operation": "file"` (added for #3106), which
// defaultKnownOperations did not list. The loader refused the file and
// stopped there, so every project widget whose definition sorted after it was
// "not a widget in this project" (MDL-WIDGET25). The #3106 tests called
// GenerateDefJSON and the engine directly and never went through the loader.
package executor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/internal/testutil"
	"github.com/mendixlabs/mxcli/sdk/widgets/mpk"
)

// generatedPropertyTypes is every top-level property type a widget package
// can declare. Each one GenerateDefJSON maps must produce an operation the
// loader accepts.
var generatedPropertyTypes = []string{
	"action", "association", "attribute", "boolean", "datasource", "decimal",
	"enumeration", "expression", "file", "icon", "image", "integer", "object",
	"selection", "string", "textTemplate", "widgets",
}

func TestGenerateDefJSON_EveryOperationIsKnownToTheLoader(t *testing.T) {
	r, err := NewWidgetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range generatedPropertyTypes {
		props := []mpk.PropertyDef{{Key: "p", Type: typ}}
		if typ == "association" {
			// The loader requires a DataSource mapping before an association
			// one (its entity context); that rule is not what this guards.
			props = append([]mpk.PropertyDef{{Key: "ds", Type: "datasource", IsList: true}}, props...)
		}
		def := GenerateDefJSON(&mpk.WidgetDefinition{
			ID: "test.widget." + typ, Name: "T", IsPluggable: true,
			Properties: props,
		}, "T")
		if err := r.validateDefinitionOperations(def, typ+".def.json"); err != nil {
			t.Errorf("property type %q: the generated definition is refused by the loader: %v", typ, err)
		}
	}
}

func writeDefFile(t *testing.T, dir, name string, def *WidgetDefinition) {
	t.Helper()
	b, err := json.Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The reported shape: the generated Document Viewer definition next to one
// that sorts after it. Both must load.
func TestLoadDefinitions_GeneratedDocumentViewerLoads(t *testing.T) {
	dir := t.TempDir()
	writeDefFile(t, dir, "documentviewer.def.json", GenerateDefJSON(documentViewerLikeMPK(), "DOCUMENTVIEWER"))
	writeDefFile(t, dir, "starrating.def.json", &WidgetDefinition{WidgetID: "test.StarRating", MDLName: "STARRATING"})

	r, err := NewWidgetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.loadDefinitionsFromDir(dir); err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, name := range []string{"DOCUMENTVIEWER", "STARRATING"} {
		if _, ok := r.byMDLName[name]; !ok {
			t.Errorf("%s was not loaded", name)
		}
	}
}

// One definition the loader refuses must not take the rest of the folder with
// it: the file is skipped and reported, the others load.
func TestLoadDefinitions_RefusedFileDoesNotStopTheRest(t *testing.T) {
	dir := t.TempDir()
	bad := &WidgetDefinition{WidgetID: "test.Bad", MDLName: "AAABAD",
		PropertyMappings: []PropertyMapping{{PropertyKey: "p", Operation: "nosuchop"}}}
	writeDefFile(t, dir, "aaabad.def.json", bad)
	if err := os.WriteFile(filepath.Join(dir, "aaamalformed.def.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeDefFile(t, dir, "starrating.def.json", &WidgetDefinition{WidgetID: "test.StarRating", MDLName: "STARRATING"})

	r, err := NewWidgetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	err = r.loadDefinitionsFromDir(dir)
	if err == nil || !strings.Contains(err.Error(), "aaabad.def.json") || !strings.Contains(err.Error(), "aaamalformed.def.json") {
		t.Errorf("want both refused files reported, got %v", err)
	}
	if _, ok := r.byMDLName["STARRATING"]; !ok {
		t.Error("STARRATING was not loaded: a refused definition stopped the folder")
	}
	if _, ok := r.byMDLName["AAABAD"]; ok {
		t.Error("the refused definition was registered")
	}
}

// A refused definition in ~/.mxcli/widgets must not skip the project folder.
func TestLoadUserDefinitions_RefusedGlobalFileStillLoadsProject(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	globalDir := filepath.Join(home, ".mxcli", "widgets")
	if err := os.MkdirAll(globalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeDefFile(t, globalDir, "bad.def.json", &WidgetDefinition{WidgetID: "test.Bad", MDLName: "BAD",
		PropertyMappings: []PropertyMapping{{PropertyKey: "p", Operation: "nosuchop"}}})

	project := t.TempDir()
	localDir := filepath.Join(project, ".mxcli", "widgets")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeDefFile(t, localDir, "starrating.def.json", &WidgetDefinition{WidgetID: "test.StarRating", MDLName: "STARRATING"})

	r, err := NewWidgetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.LoadUserDefinitions(filepath.Join(project, "App.mpr")); err == nil {
		t.Error("want the refused global definition reported")
	}
	if _, ok := r.byMDLName["STARRATING"]; !ok {
		t.Error("STARRATING was not loaded: a refused global definition skipped the project folder")
	}
}
