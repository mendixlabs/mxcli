// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/domainmodel"
)

// ako/mxcli#2714 (upstream mendixlabs/mxcli#2001): a mapping value element
// stored the bound attribute's type, so a JSON integer bound to a String
// attribute — a conversion the mapping performs — was stored String against
// its Integer member and mxbuild reported CE5015. Measured on 11.12.6 over
// every member × attribute pairing: an element stores the attribute's type
// where that aligns with the member (a string into DateTime needs it), and
// the member's type otherwise.
func TestMappingValueDataType_2714(t *testing.T) {
	b := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		GetModuleByNameFunc: func(name string) (*model.Module, error) {
			return &model.Module{BaseElement: model.BaseElement{ID: "m"}, Name: name}, nil
		},
		GetDomainModelFunc: func(model.ID) (*domainmodel.DomainModel, error) {
			return &domainmodel.DomainModel{Entities: []*domainmodel.Entity{{
				Name: "Sale",
				Attributes: []*domainmodel.Attribute{
					{Name: "Text", Type: &domainmodel.StringAttributeType{Length: 200}},
					{Name: "Num", Type: &domainmodel.IntegerAttributeType{}},
					{Name: "Big", Type: &domainmodel.LongAttributeType{}},
					{Name: "Amount", Type: &domainmodel.DecimalAttributeType{}},
					{Name: "When", Type: &domainmodel.DateTimeAttributeType{}},
				},
			}}}, nil
		},
	}
	member := func(prim string) *types.JsonElement {
		return &types.JsonElement{ElementType: "Value", PrimitiveType: prim}
	}
	for _, tc := range []struct {
		member *types.JsonElement
		attr   string
		want   string
	}{
		{member("Integer"), "Text", "Integer"},   // the reported case: the member's type
		{member("Decimal"), "Text", "Decimal"},   // the same, a decimal
		{member("String"), "Num", "String"},      // unconvertible either way; the schema's type at least aligns
		{member("Integer"), "Amount", "Integer"}, // integer into Decimal
		{member("Integer"), "Num", "Integer"},    // aligned: unchanged
		{member("Integer"), "Big", "Long"},       // aligned: the attribute's, as before
		{member("String"), "When", "DateTime"},   // aligned: a JSON date is a string; the member's type would be CE6099
		{member("Unknown"), "Text", "String"},    // member type unknown: the attribute's
		{nil, "Num", "Integer"},                  // no structure: the attribute's
	} {
		prim := "<nil>"
		if tc.member != nil {
			prim = tc.member.PrimitiveType
		}
		if got := mappingValueDataType(tc.member, "M.Sale", tc.attr, b); got != tc.want {
			t.Errorf("member %s → %s: stored %q, want %q", prim, tc.attr, got, tc.want)
		}
	}
}
