// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/internal/testutil"
	"github.com/mendixlabs/mxcli/mdl/ast"
)

// projectWithDefinition writes one .mxcli/widgets/<file> into a fresh project
// directory and returns the project path. HOME is a temp dir, so no global
// definition can supply the widget.
func projectWithDefinition(t *testing.T, file, content string) string {
	t.Helper()
	testutil.SetHome(t, t.TempDir())
	dir := t.TempDir()
	defs := filepath.Join(dir, ".mxcli", "widgets")
	if err := os.MkdirAll(defs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(defs, file), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "App.mpr")
}

// MDL-WIDGET25 said "`docviewer` is not a widget in this project" when the
// widget's definition was present and only refused by the loader, and its
// suggestion (`mxcli widget init`) answers a different problem
// (ako/mxcli#3272). The message must say the definition was refused and why.
func TestValidateWidgetKind_RefusedDefinitionIsNamed(t *testing.T) {
	project := projectWithDefinition(t, "docviewer.def.json", `{
		"widgetId": "com.acme.DocViewer", "mdlName": "docviewer",
		"propertyMappings": [{"propertyKey": "file", "operation": "teleport"}]
	}`)
	got := widgetKindViolations(t, project, []*ast.WidgetV3{
		{Type: "docviewer", Name: "dv1", TypeIsGeneric: true, Properties: map[string]any{}},
	})
	if len(got) != 1 || !strings.HasPrefix(got[0], "MDL-WIDGET25") {
		t.Fatalf("want one MDL-WIDGET25, got %v", got)
	}
	if strings.Contains(got[0], "is not a widget in this project") {
		t.Errorf("a refused definition is reported as no widget at all: %s", got[0])
	}
	for _, want := range []string{"docviewer.def.json", "teleport"} {
		if !strings.Contains(got[0], want) {
			t.Errorf("message does not name %q, the file and reason it was refused: %s", want, got[0])
		}
	}
}

// A definition that does not parse names no mdlName; the file name is the
// only link to the widget, and `widget init` names files <mdlname>.def.json.
func TestValidateWidgetKind_UnparsableDefinitionIsNamedByFile(t *testing.T) {
	project := projectWithDefinition(t, "docviewer.def.json", `{ not json`)
	got := widgetKindViolations(t, project, []*ast.WidgetV3{
		{Type: "docviewer", Name: "dv1", TypeIsGeneric: true, Properties: map[string]any{}},
	})
	if len(got) != 1 || !strings.Contains(got[0], "docviewer.def.json") ||
		strings.Contains(got[0], "is not a widget in this project") {
		t.Errorf("an unparsable definition is not named as refused: %v", got)
	}
}

// CONTROL: a widget with no definition at all keeps the original message — the
// fix must not turn every unknown type into "refused".
func TestValidateWidgetKind_UnrelatedTypeStillNotAWidget(t *testing.T) {
	project := projectWithDefinition(t, "docviewer.def.json", `{ not json`)
	got := widgetKindViolations(t, project, []*ast.WidgetV3{
		{Type: "frobnicator", Name: "f1", TypeIsGeneric: true, Properties: map[string]any{}},
	})
	if len(got) != 1 || !strings.Contains(got[0], "`frobnicator` is not a widget in this project") {
		t.Errorf("an unknown type lost its message: %v", got)
	}
}
