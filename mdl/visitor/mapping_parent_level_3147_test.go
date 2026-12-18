// SPDX-License-Identifier: Apache-2.0

package visitor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
)

// ako/mxcli#3147. `Order: parent(1)` in a custom handler was stored with
// LevelOfParent -1 and mxbuild reported CE0284 "Invalid argument for parameter
// 'Order' in microflow for obtaining objects". The visitor set the source to
// the written word, "parent", which the executor reads as the PLAIN parent
// (level -1); the leveled form is the "ancestor" source buildCustomHandler
// writes LevelOfParent for.
func TestMappingCustomHandler3147_ParentLevelIsAncestor(t *testing.T) {
	prog, errs := Build(`create export mapping M.EXM with json structure M.JS
{
  M.Order {
    name = Name,
    M.Item by M.DS_Self(Order: parent(1), Plain: parent) as period { created = Created }
  }
};`)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	s := prog.Statements[0].(*ast.CreateExportMappingStmt)
	var handler *ast.MappingCustomHandlerDef
	for _, c := range s.RootElement.Children {
		if c.CustomHandler != nil {
			handler = c.CustomHandler
		}
	}
	if handler == nil || len(handler.Parameters) != 2 {
		t.Fatalf("handler = %+v", handler)
	}
	if p := handler.Parameters[0]; p.Source != "ancestor" || p.Level != 1 {
		t.Errorf("parent(1) = source %q level %d, want ancestor 1", p.Source, p.Level)
	}
	// Control: the bare word stays the plain parent.
	if p := handler.Parameters[1]; p.Source != "parent" || p.Level != -1 {
		t.Errorf("parent = source %q level %d, want parent -1", p.Source, p.Level)
	}
}
