// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
)

// eagerOfflineAttributePaths is ValidateOfflineAttributePaths as it was before
// the project was opened lazily: profiles first, then the documents.
func eagerOfflineAttributePaths(prog *ast.Program, projectPath string) []linter.Violation {
	profiles := offlineProfilesIn(projectPath)
	if len(profiles) == 0 {
		return nil
	}
	var out []linter.Violation
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreatePageStmtV3, *ast.CreateSnippetStmtV3:
			label, widgets, _ := documentWidgets(s)
			out = append(out, offlinePathViolations(label, widgets, profiles)...)
		case *ast.AlterPageStmt:
			var widgets []*ast.WidgetV3
			for _, op := range s.Operations {
				switch o := op.(type) {
				case *ast.InsertWidgetOp:
					widgets = append(widgets, o.Widgets...)
				case *ast.ReplaceWidgetOp:
					widgets = append(widgets, o.NewWidgets...)
				}
			}
			out = append(out, offlinePathViolations("alter "+s.PageName.String(), widgets, profiles)...)
		}
	}
	return out
}

func keys(vs []linter.Violation) string {
	var s []string
	for _, v := range vs {
		s = append(s, diagnosticKey(v))
	}
	return strings.Join(s, "\n")
}

// MEASURED: same diagnostics as the eager form, and a script with no
// multi-step path does not open the project (no unit index is built/persisted).
func TestValidateOfflineAttributePaths_LazyEquivalentAndSkipsOpen(t *testing.T) {
	scripts := map[string]string{
		"far": `create page M.P1 (title: 'x', layout: Atlas_Core.Atlas_Default) {
  dataview dv (datasource: $Thing) { textbox tb (label: 'Far', attribute: A_B/B_C/Name) }
}`,
		"near": `create page M.P2 (title: 'x', layout: Atlas_Core.Atlas_Default) {
  dataview dv (datasource: $Thing) { textbox tb (label: 'Near', attribute: A_B/Name) }
}`,
		"none": `create entity M.E (A: String(10));`,
	}
	for _, withNav := range []bool{false, true} {
		for name, src := range scripts {
			p := projectFixture(t)
			if withNav {
				execAgainst(t, p, `create or replace navigation "PhoneOffline"
  home page "MyFirstModule"."Home_Web";`)
			}
			idx := filepath.Join(filepath.Dir(p), ".mxcli", "unit-index-2.idx")
			_ = os.Remove(idx)
			prog, errs := visitor.Build(src)
			if len(errs) > 0 {
				t.Fatalf("%s: parse: %v", name, errs)
			}
			got := keys(ValidateOfflineAttributePaths(prog, p))
			if name != "far" {
				if _, err := os.Stat(idx); err == nil {
					t.Errorf("%s nav=%v: project was opened though no multi-step path is bound", name, withNav)
				}
			}
			_ = os.Remove(idx)
			want := keys(eagerOfflineAttributePaths(prog, p))
			if got != want {
				t.Errorf("%s nav=%v: lazy %q != eager %q", name, withNav, got, want)
			}
		}
	}
}
