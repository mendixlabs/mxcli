// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3147. In an export mapping over a message definition,
// `Shop.Line by Shop.DS_Lines(Order: parent(1)) as Lines` was stored as
// ObjectHandling "Find" with no handler and no association, and mx check
// reported CE0224 "No association selected for obtaining objects." The
// message-definition builder parsed the `by` clause and never read it; the
// JSON-structure builder writes it as "Custom".
func TestExportMappingFromMessageDefinition3147_CustomHandlerIsWritten(t *testing.T) {
	b := &mock.MockBackend{ListMicroflowsFunc: func() ([]*microflows.Microflow, error) {
		return []*microflows.Microflow{{Name: "DS_Lines"}}, nil
	}}
	def := &ast.ExportMappingElementDef{
		Entity: "Shop.Order",
		Children: []*ast.ExportMappingElementDef{
			{JsonName: "Number", Attribute: "Number"},
			{Entity: "Shop.Line", JsonName: "Lines",
				CustomHandler: &ast.MappingCustomHandlerDef{Microflow: "Shop.DS_Lines",
					Parameters: []*ast.MappingCallParameterDef{{Parameter: "Order", Source: "ancestor", Level: 1}}},
				Children: []*ast.ExportMappingElementDef{{JsonName: "Sku", Attribute: "Sku"}}},
		},
	}
	root, err := buildExportMappingFromMessageDefinition("Shop", def, orderMessageDef(), "", "", true, b)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	lines := root.Children[1]
	if lines.ObjectHandling != "Custom" || lines.CustomHandler == nil || lines.CustomHandler.Microflow != "Shop.DS_Lines" {
		t.Fatalf("Lines = handling %q handler %+v, want Custom with Shop.DS_Lines", lines.ObjectHandling, lines.CustomHandler)
	}
	if p := lines.CustomHandler.Parameters[0]; p.LevelOfParent != 1 {
		t.Errorf("parent(1) stored LevelOfParent %d, want 1 (CE0284)", p.LevelOfParent)
	}
}

// DESCRIBE printed `MyModule.Order by …`, which lexes as the ORDER_BY keyword
// pair, so its own output did not parse.
func TestEntityBeforeBy3147(t *testing.T) {
	for in, want := range map[string]string{
		"M.Order": `M."Order"`, "M.group": `M."group"`, "M.Sort": `M."Sort"`, "M.Search": `M."Search"`,
		"M.Line": "M.Line", // control
	} {
		if got := entityBeforeBy(in, " by M.F()"); got != want {
			t.Errorf("entityBeforeBy(%q) = %q, want %q", in, got, want)
		}
	}
	if got := entityBeforeBy("M.Order", ""); got != "M.Order" {
		t.Errorf("without a by clause = %q, want it bare", got)
	}
}
