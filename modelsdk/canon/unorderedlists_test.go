// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// RoosterV2 FINDINGS S5: one script revokes and re-grants Kern.User on an
// entity, another does the same for Kern.Guest. A grant appends its rule, so
// each script moves its role's rule to the end of the entity's AccessRules and
// the pair rewrote the domain model on every run, forever, although the rules
// themselves never changed. Mendix unions an entity's access rules; their order
// carries no meaning, so a write that only reorders them is a no-op.

func accessRule(id byte, role, xpath string) bson.D {
	return bson.D{
		{Key: "$ID", Value: id16(id)},
		{Key: "$Type", Value: "DomainModels$AccessRule"},
		{Key: "AllowCreate", Value: false},
		{Key: "AllowDelete", Value: false},
		{Key: "DefaultMemberAccessRights", Value: "None"},
		{Key: "Documentation", Value: ""},
		{Key: "MemberAccesses", Value: bson.A{int32(3), bson.D{
			{Key: "$ID", Value: id16(id + 0x40)},
			{Key: "$Type", Value: "DomainModels$MemberAccess"},
			{Key: "AccessRights", Value: "ReadOnly"},
			{Key: "Association", Value: ""},
			{Key: "Attribute", Value: "Kern.Regio.Naam"},
		}}},
		{Key: "ModuleRoles", Value: bson.A{int32(1), role}},
		{Key: "XPathConstraint", Value: xpath},
	}
}

func domainModelWithRules(t *testing.T, attrs bson.A, rules ...bson.D) []byte {
	t.Helper()
	list := bson.A{int32(3)}
	for _, r := range rules {
		list = append(list, r)
	}
	if attrs == nil {
		attrs = bson.A{int32(3)}
	}
	b, err := bson.Marshal(bson.D{
		{Key: "$ID", Value: id16(0xD0)},
		{Key: "$Type", Value: "DomainModels$DomainModel"},
		{Key: "Entities", Value: bson.A{int32(3), bson.D{
			{Key: "$ID", Value: id16(0xE0)},
			{Key: "$Type", Value: "DomainModels$EntityImpl"}, // the storage name, as on disk
			{Key: "AccessRules", Value: list},
			{Key: "Attributes", Value: attrs},
			{Key: "Name", Value: "Regio"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReconcile_AccessRulesReorderOnlyIsElided(t *testing.T) {
	stored := domainModelWithRules(t, nil,
		accessRule(0x01, "Kern.Guest", "[Naam != empty]"),
		accessRule(0x02, "Kern.User", ""))
	// The re-run: User's rule revoked and re-granted, so it is rebuilt with new
	// ids and appended after Guest's — then Guest's the same, landing last.
	contents := domainModelWithRules(t, nil,
		accessRule(0x12, "Kern.User", ""),
		accessRule(0x11, "Kern.Guest", "[Naam != empty]"))

	if _, unchanged := Reconcile(contents, stored); !unchanged {
		t.Fatal("a write that only reorders an entity's access rules was not elided; Mendix unions them, so the order means nothing")
	}
	if _, unchanged := reconcileInPasses(contents, stored); !unchanged {
		t.Fatal("reconcileInPasses disagrees with Reconcile on a reorder-only write")
	}
}

// Control: a real change to a rule must still be written, even when the rules
// are also reordered.
func TestReconcile_AccessRulesChangedIsWritten(t *testing.T) {
	stored := domainModelWithRules(t, nil,
		accessRule(0x01, "Kern.Guest", "[Naam != empty]"),
		accessRule(0x02, "Kern.User", ""))
	contents := domainModelWithRules(t, nil,
		accessRule(0x12, "Kern.User", ""),
		accessRule(0x11, "Kern.Guest", "[Naam = empty]"))
	if _, unchanged := Reconcile(contents, stored); unchanged {
		t.Fatal("a changed XPath constraint was elided")
	}

	// A duplicated rule is not a reorder either.
	contents = domainModelWithRules(t, nil,
		accessRule(0x12, "Kern.User", ""),
		accessRule(0x11, "Kern.Guest", "[Naam != empty]"),
		accessRule(0x13, "Kern.User", ""))
	if _, unchanged := Reconcile(contents, stored); unchanged {
		t.Fatal("an added duplicate rule was elided")
	}
}

// Control: the exemption is for AccessRules only. An entity's attribute order
// is what Studio Pro shows, so reordering attributes is a change.
func TestReconcile_AttributeReorderIsWritten(t *testing.T) {
	attr := func(id byte, name string) bson.D {
		return bson.D{{Key: "$ID", Value: id16(id)}, {Key: "$Type", Value: "DomainModels$Attribute"}, {Key: "Name", Value: name}}
	}
	stored := domainModelWithRules(t, bson.A{int32(3), attr(0x31, "A"), attr(0x32, "B")})
	contents := domainModelWithRules(t, bson.A{int32(3), attr(0x32, "B"), attr(0x31, "A")})
	if _, unchanged := Reconcile(contents, stored); unchanged {
		t.Fatal("reordering attributes was elided; only access rules are unordered")
	}
}
