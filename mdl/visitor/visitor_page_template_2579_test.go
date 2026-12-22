// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/deprecation"
)

// ako/mxcli#2579 (upstream mendixlabs/mxcli#1941): page templates could not
// be listed, described, created or dropped.
func TestPageTemplateStatements_2579(t *testing.T) {
	s := buildOneStmt[*ast.CreatePageTemplateStmt](t, `/** An edit form. */
create or modify page template MyFirstModule.PT_Edit folder 'Templates'
  (Layout: Atlas_Core.PopupLayout, DisplayName: 'Edit form', Category: 'Forms',
   CategoryWeight: 50, TemplateType: Edit, Class: 'page-edit') {
  placeholder Main {
    container c1 {
      dynamictext t (Content: 'x')
    }
  }
};`)
	if s.Name.String() != "MyFirstModule.PT_Edit" || s.Folder != "Templates" || !s.IsModify {
		t.Errorf("header: %+v", s)
	}
	if s.Documentation != "An edit form." || !s.DocumentationSet {
		t.Errorf("documentation %q set=%v", s.Documentation, s.DocumentationSet)
	}
	for _, k := range []string{"Layout", "DisplayName", "Category", "CategoryWeight", "TemplateType", "Class"} {
		if _, ok := s.Properties[k]; !ok {
			t.Errorf("property %s missing from %v", k, s.Properties)
		}
	}
	if len(s.Placeholders) != 1 || s.Placeholders[0].Name != "Main" || len(s.Placeholders[0].Widgets) != 1 {
		t.Fatalf("placeholders: %+v", s.Placeholders)
	}

	bare := buildOneStmt[*ast.CreatePageTemplateStmt](t, `create page template M.PT (Layout: Atlas_Core.Atlas_Default) {
  container c1
};`)
	if bare.IsModify || len(bare.Widgets) != 1 {
		t.Errorf("bare body: %+v", bare)
	}

	d := buildOneStmt[*ast.DropPageTemplateStmt](t, `drop page template if exists MyFirstModule.PT_Edit;`)
	if d.Name.String() != "MyFirstModule.PT_Edit" || !d.IfExists {
		t.Errorf("drop: %+v", d)
	}
	desc := buildOneStmt[*ast.DescribeStmt](t, `describe page template MyFirstModule.PT_Edit;`)
	if desc.ObjectType != ast.DescribePageTemplate || desc.Name.String() != "MyFirstModule.PT_Edit" {
		t.Errorf("describe: %+v", desc)
	}
	show := buildOneStmt[*ast.ShowStmt](t, `list page templates in MyFirstModule;`)
	if show.ObjectType != ast.ShowPageTemplates || show.InModule != "MyFirstModule" {
		t.Errorf("list: %+v", show)
	}
	// A plural: `list` is its canonical verb and records nothing — not
	// MDL-DEPR090, the `describe` alias of `show page X`.
	if got := deprecationCodes(mustBuild(t, "list page templates;")); len(got) != 0 {
		t.Errorf("list page templates recorded %v, want none", got)
	}
	if got := deprecationCodes(mustBuild(t, "show page templates;")); len(got) != 1 || got[0] != deprecation.Show {
		t.Errorf("show page templates recorded %v, want only %s", got, deprecation.Show)
	}

	// A page is still a page.
	p := buildOneStmt[*ast.CreatePageStmtV3](t, `create page M.P (Layout: Atlas_Core.Atlas_Default) { };`)
	if p.Name.String() != "M.P" {
		t.Errorf("page: %+v", p)
	}
	if dp := buildOneStmt[*ast.DescribeStmt](t, `describe page M.P;`); dp.ObjectType != ast.DescribePage {
		t.Errorf("describe page: %+v", dp)
	}
}
