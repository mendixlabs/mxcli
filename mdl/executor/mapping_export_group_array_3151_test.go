// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
)

// ako/mxcli#3151. `group as items { Assoc/Entity as ItemsItem { … } }` around a
// JSON ARRAY stored the container as ElementType Object, and mx check reported
// CE5015 "Element '(Object)/items' is not a Object element." The `group as`
// branch always wrote Kind "Object"; the array spelling `Assoc/Entity as items`
// stores the same container as Array with the Object item under it, which is
// the 0-error control.
func TestExportGroupAroundArray3151_ContainerIsArray(t *testing.T) {
	idx := newJSONSchemaIndex([]*types.JsonElement{{
		ExposedName: "Root", Path: "(Object)", ElementType: "Object", MaxOccurs: 1,
		Children: []*types.JsonElement{
			{ExposedName: "Name", Path: "(Object)|name", ElementType: "Value", PrimitiveType: "String", MaxOccurs: 1},
			{ExposedName: "Items", Path: "(Object)|items", ElementType: "Array", MaxOccurs: 1,
				Children: []*types.JsonElement{{
					ExposedName: "ItemsItem", Path: "(Object)|items|(Object)", ElementType: "Object", MaxOccurs: -1,
					Children: []*types.JsonElement{
						{ExposedName: "Code", Path: "(Object)|items|(Object)|code", ElementType: "Value", PrimitiveType: "String", MaxOccurs: 1},
					},
				}}},
		},
	}})
	group := &ast.ExportMappingElementDef{Group: true, JsonName: "items", Children: []*ast.ExportMappingElementDef{{
		Entity: "M.Line", Association: "M.Line_Order", JsonName: "ItemsItem",
		Children: []*ast.ExportMappingElementDef{{JsonName: "code", Attribute: "Code"}},
	}}}
	elem, err := buildExportMappingElementModel("M", group, "M.Order", "(Object)", idx, &mock.MockBackend{}, false)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if elem.Kind != "Array" {
		t.Errorf("group container over a JSON array: Kind %q, want Array (CE5015)", elem.Kind)
	}
	if len(elem.Children) != 1 || elem.Children[0].Kind != "Object" || elem.Children[0].JsonPath != "(Object)|items|(Object)" {
		t.Errorf("item = %+v, want the Object item at (Object)|items|(Object)", elem.Children)
	}
}
