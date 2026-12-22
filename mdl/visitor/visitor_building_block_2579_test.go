// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#2579 (upstream mendixlabs/mxcli#1941): building blocks could be
// listed and described but not created or dropped —
// `no viable alternative at input 'createbuilding'`.
func TestCreateBuildingBlock_2579(t *testing.T) {
	s := buildOneStmt[*ast.CreateBuildingBlockStmt](t, `/** A card. */
create or modify building block MyFirstModule.BB_Card folder 'Blocks'
  (DisplayName: 'Card', Platform: Native, Category: 'Cards', CategoryWeight: 30) {
  container card (Class: 'card') {
    dynamictext t (Content: 'x')
  }
};`)
	if s.Name.String() != "MyFirstModule.BB_Card" || s.Folder != "Blocks" || !s.IsModify {
		t.Errorf("header: %+v", s)
	}
	if s.Documentation != "A card." || !s.DocumentationSet {
		t.Errorf("documentation %q set=%v", s.Documentation, s.DocumentationSet)
	}
	for _, k := range []string{"DisplayName", "Platform", "Category", "CategoryWeight"} {
		if _, ok := s.Properties[k]; !ok {
			t.Errorf("property %s missing from %v", k, s.Properties)
		}
	}
	if len(s.Widgets) != 1 || len(s.Widgets[0].Children) != 1 {
		t.Fatalf("widgets: %+v", s.Widgets)
	}

	d := buildOneStmt[*ast.DropBuildingBlockStmt](t, `drop building block if exists MyFirstModule.BB_Card;`)
	if d.Name.String() != "MyFirstModule.BB_Card" || !d.IfExists {
		t.Errorf("drop: %+v", d)
	}
}
