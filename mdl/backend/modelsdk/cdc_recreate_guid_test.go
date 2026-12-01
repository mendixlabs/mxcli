// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	"github.com/mendixlabs/mxcli/model"
)

// A tracked entity that is dropped and re-created keeps every name and type but
// gets new GUIDs, and the GUID is what the baseline — and the runtime — key on.
// Studio Pro 11.17's CDC editor compares domainCanonicalGuid with
// baselineCanonicalGuid for the source and for each property, and rates a
// difference "Changed", impact Major (getSourceModificationWithImpact,
// getPropertyModificationWithImpact); a changed associatedEntityGuid likewise.
// Comparing exposed names and types alone kept the topic at 1.0 (found while
// investigating ako/mxcli#2672).
func TestBumpCdcVersions_GUIDIdentity_2672(t *testing.T) {
	const (
		entA, entB     = "aaaaaaaa-0000-0000-0000-000000000001", "bbbbbbbb-0000-0000-0000-000000000001"
		numA, numB     = "aaaaaaaa-0000-0000-0000-000000000002", "bbbbbbbb-0000-0000-0000-000000000002"
		assocA         = "aaaaaaaa-0000-0000-0000-000000000004"
		customerEntity = "cccccccc-0000-0000-0000-000000000001"
		otherCustomer  = "dddddddd-0000-0000-0000-000000000001"
	)
	stored := &model.ChangeBaseline{
		Version: &model.ChangeVersion{Major: 1},
		Sources: []*model.VersionedChangeSource{{
			ExposedName: "Order", EntityGUID: entA, Version: &model.ChangeVersion{Major: 1},
			Properties: []*model.VersionedChangeProperty{
				{ExposedName: "Number", PropertyGUID: numA, AssociatedEntityGUID: zeroGUID, Type: "String"},
				{ExposedName: "Order_Customer", PropertyGUID: assocA, AssociatedEntityGUID: customerEntity, Type: "ArrayOfInt64"},
			},
		}},
	}
	order := func(entGUID, numGUID, numQN, assocTo string) []resolvedSource {
		return []resolvedSource{{exposedName: "Order", entityGUID: entGUID, members: []resolvedMember{
			{qualified: numQN, exposedName: "Number", guid: numGUID, assocGUID: zeroGUID, cdcType: "String"},
			{qualified: "Shop.Order_Customer", exposedName: "Order_Customer", isAssoc: true, guid: assocA, assocGUID: assocTo, cdcType: "ArrayOfInt64"},
		}}}
	}

	for _, tc := range []struct {
		name    string
		sources []resolvedSource
		want    string
	}{
		// Control: without it a test that always bumps would pass the rest.
		{"unchanged GUIDs keep the version",
			order(entA, numA, "Shop.Order.Number", customerEntity), "1.0"},
		{"entity dropped and re-created: every GUID new, so major",
			order(entB, numB, "Shop.Order.Number", customerEntity), "2.0"},
		{"one attribute dropped and re-added under the same name: major",
			order(entA, numB, "Shop.Order.Number", customerEntity), "2.0"},
		{"the association's TO entity re-created: major",
			order(entA, numA, "Shop.Order.Number", otherCustomer), "2.0"},
		// The editor keys a member by GUID, so a renamed attribute whose
		// exposed name stays is the same member: no change.
		{"attribute renamed, same GUID and exposed name: no change",
			order(entA, numA, "Shop.Order.OrderNumber", customerEntity), "1.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := bumpCdcVersions(stored, tc.sources, nil)
			src := got.source["Order"]
			if g := src.String(); g != tc.want {
				t.Errorf("Order version = %s, want %s", g, tc.want)
			}
			svc := got.service
			if g := svc.String(); g != tc.want {
				t.Errorf("service version = %s, want %s", g, tc.want)
			}
		})
	}
}
