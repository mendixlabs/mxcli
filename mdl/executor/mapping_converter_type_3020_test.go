// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// ako/mxcli#3020 (mendixlabs/mxcli#2114): a value element with a converter
// microflow stored the bound attribute's type whenever it aligned with the
// member, so a string member converted into a DateTime attribute stored
// DateTime and mx check reported CE5015 against the schema's String —
// import and export alike (measured 11.12.8). With a converter the element's
// value is the converter's input (import) or output (export), the member's
// type: what Studio Pro stores (ExcelImporter, the blank template's
// IMM_PostResponse). Without one the #2714 rule stands.
func TestMappingValueDataType_Converter_3020(t *testing.T) {
	b := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		GetModuleByNameFunc: func(name string) (*model.Module, error) {
			return &model.Module{BaseElement: model.BaseElement{ID: "m"}, Name: name}, nil
		},
		GetDomainModelFunc: func(model.ID) (*domainmodel.DomainModel, error) {
			return &domainmodel.DomainModel{Entities: []*domainmodel.Entity{{
				Name: "Card",
				Attributes: []*domainmodel.Attribute{
					{Name: "When", Type: &domainmodel.DateTimeAttributeType{}},
					{Name: "Num", Type: &domainmodel.IntegerAttributeType{}},
				},
			}}}, nil
		},
	}
	member := func(prim string) *types.JsonElement {
		return &types.JsonElement{ElementType: "Value", PrimitiveType: prim}
	}
	for _, tc := range []struct {
		name      string
		member    *types.JsonElement
		attr      string
		converter string
		want      string
	}{
		{"converter into DateTime", member("String"), "When", "M.Convert", "String"}, // the reported case
		{"converter into Integer", member("String"), "Num", "M.Convert", "String"},   // already the member's
		{"no converter", member("String"), "When", "", "DateTime"},                   // control: #2714 unchanged
		{"converter, member unknown", nil, "When", "M.Convert", "DateTime"},          // no structure: the attribute's
	} {
		if got := valueElementDataType(tc.member, "M.Card", tc.attr, tc.converter, b); got != tc.want {
			t.Errorf("%s: stored %q, want %q", tc.name, got, tc.want)
		}
	}
}
