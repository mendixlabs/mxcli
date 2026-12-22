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
	"testing"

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
