// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3365: `folder '…'` was accepted in a different place per document —
// after the name on pages and Java actions, only after the signature on flows,
// and not at all on layouts — so the position learned on one document failed on
// the next. Every document that takes the clause now takes it in both places:
// right after the name, and after the signature or header, before the body.
func TestFolderClause_BothPositions_3365(t *testing.T) {
	folderOf := func(t *testing.T, s ast.Statement) string {
		t.Helper()
		switch s := s.(type) {
		case *ast.CreateMicroflowStmt:
			return s.Folder
		case *ast.CreateNanoflowStmt:
			return s.Folder
		case *ast.CreateRuleStmt:
			return s.Folder
		case *ast.CreateTestflowStmt:
			return s.Folder
		case *ast.CreatePageStmtV3:
			return s.Folder
		case *ast.CreateLayoutStmt:
			f, _ := s.Properties["Folder"].(string)
			return f
		case *ast.CreateJavaActionStmt:
			return s.Folder
		case *ast.CreateJavaScriptActionStmt:
			return s.Folder
		case *ast.CreateBuildingBlockStmt:
			return s.Folder
		case *ast.CreatePageTemplateStmt:
			return s.Folder
		}
		t.Fatalf("unexpected statement %T", s)
		return ""
	}

	cases := []struct {
		name, afterName, afterHeader string
	}{
		{"microflow",
			"create microflow M.F folder 'Flows' ($p: Integer) returns Boolean begin return true; end;",
			"create microflow M.F ($p: Integer) returns Boolean folder 'Flows' begin return true; end;"},
		{"nanoflow",
			"create nanoflow M.N folder 'Flows' () begin end;",
			"create nanoflow M.N () folder 'Flows' begin end;"},
		{"rule",
			"create rule M.R folder 'Flows' () returns Boolean begin return true; end;",
			"create rule M.R () returns Boolean folder 'Flows' begin return true; end;"},
		{"testflow",
			"create testflow M.T folder 'Flows' begin end;",
			"create testflow M.T () folder 'Flows' begin end;"},
		{"page",
			"create page M.P folder 'Flows' (Title: 'P', Layout: Atlas_Core.Atlas_Default) { };",
			"create page M.P (Title: 'P', Layout: Atlas_Core.Atlas_Default) folder 'Flows' { };"},
		{"layout",
			"create layout M.L folder 'Flows' (LayoutType: 'Responsive') { placeholder Main };",
			"create layout M.L (LayoutType: 'Responsive') folder 'Flows' { placeholder Main };"},
		{"java action",
			"create java action M.JA folder 'Flows' () returns String as $$return null;$$;",
			"create java action M.JA () returns String folder 'Flows' as $$return null;$$;"},
		{"javascript action",
			"create javascript action M.JS folder 'Flows' () returns String as $$return null;$$;",
			"create javascript action M.JS () returns String platform Web folder 'Flows' as $$return null;$$;"},
		{"building block",
			"create building block M.BB folder 'Flows' (DisplayName: 'B') { };",
			"create building block M.BB (DisplayName: 'B') folder 'Flows' { };"},
		{"page template",
			"create page template M.PT folder 'Flows' (DisplayName: 'T', Layout: Atlas_Core.Atlas_Default) { };",
			"create page template M.PT (DisplayName: 'T', Layout: Atlas_Core.Atlas_Default) folder 'Flows' { };"},
	}
	for _, c := range cases {
		for pos, src := range map[string]string{"after the name": c.afterName, "after the header": c.afterHeader} {
			t.Run(c.name+" "+pos, func(t *testing.T) {
				prog, errs := Build(src)
				if len(errs) > 0 {
					t.Fatalf("parse %q: %v", src, errs)
				}
				if len(prog.Statements) != 1 {
					t.Fatalf("want 1 statement, got %d", len(prog.Statements))
				}
				if got := folderOf(t, prog.Statements[0]); got != "Flows" {
					t.Errorf("folder = %q, want %q", got, "Flows")
				}
				// Both places are the clause's own: neither is a deprecated alias.
				if len(prog.Deprecations) != 0 {
					t.Errorf("deprecations: %+v", prog.Deprecations)
				}
			})
		}
	}
}

// Writing the clause in both places is refused: one of the two would be ignored.
func TestFolderClause_Twice_3365(t *testing.T) {
	for _, src := range []string{
		"create microflow M.F folder 'A' () folder 'B' begin end;",
		"create page M.P folder 'A' (Title: 'P', Layout: Atlas_Core.Atlas_Default) folder 'B' { };",
		"create layout M.L folder 'A' (LayoutType: 'Responsive') folder 'B' { placeholder Main };",
		"create layout M.L folder 'A' (LayoutType: 'Responsive', Folder: 'B') { placeholder Main };",
		"create java action M.JA folder 'A' () returns String folder 'B' as $$return null;$$;",
	} {
		_, errs := Build(src)
		if len(errs) == 0 {
			t.Errorf("%q: no error", src)
			continue
		}
		if !strings.Contains(errs[0].Error(), "folder") {
			t.Errorf("%q: error does not name the folder: %v", src, errs[0])
		}
	}
}
