// SPDX-License-Identifier: Apache-2.0

package meta

import "testing"

// Get Authentication Data (Mendix 11.18, ako/mxcli#3230) returns an object of
// System.AuthenticationData, with headers, query parameters and properties as
// associated objects. Without the System members `$AuthenticationData/Expiry`
// and a retrieve over System.AuthenticationHeader_AuthenticationData could not
// resolve.
//
// Measured from the System domain model in the deployment/model/model.mdp
// mxbuild 11.18.0 writes for ako/TestApp: four non-persistent entities, every
// String unlimited, three Reference associations owned by the child-side
// entity. A blank 11.17.0 project's model.mdp has none of them.
func TestAuthenticationDataMembers(t *testing.T) {
	want := map[string]map[string]string{
		"AuthenticationData":           {"AuthenticationType": "String", "AuthenticationDocumentName": "String", "Expiry": "DateTime"},
		"AuthenticationHeader":         {"Key": "String", "Value": "String"},
		"AuthenticationQueryParameter": {"Key": "String", "Value": "String"},
		"AuthenticationProperty":       {"Key": "String", "Value": "String"},
	}
	for name, attrs := range want {
		ent, ok := systemEntityByName(name)
		if !ok {
			t.Errorf("System.%s is not declared", name)
			continue
		}
		if ent.Persistable {
			t.Errorf("System.%s is persistable; measured non-persistent", name)
		}
		got := map[string]string{}
		for _, a := range ent.Attributes {
			got[a.Name] = a.Type
			if a.Type == "String" && a.Length != 0 {
				t.Errorf("System.%s.%s has length %d; measured unlimited", name, a.Name, a.Length)
			}
		}
		for a, ty := range attrs {
			if got[a] != ty {
				t.Errorf("System.%s.%s is %q, measured %s", name, a, got[a], ty)
			}
		}
		if len(got) != len(attrs) {
			t.Errorf("System.%s has %v, measured %v", name, got, attrs)
		}
	}

	assocs := map[string]string{
		"AuthenticationHeader_AuthenticationData":         "AuthenticationHeader",
		"AuthenticationQueryParameter_AuthenticationData": "AuthenticationQueryParameter",
		"AuthenticationProperty_AuthenticationData":       "AuthenticationProperty",
	}
	in := func(atLeast func(int, int) bool) (map[string]SystemAssocDef, map[string]bool) {
		as := map[string]SystemAssocDef{}
		for _, a := range ModelerSystemAssociationsIn(atLeast) {
			as[a.Name] = a
		}
		es := map[string]bool{}
		for _, e := range ModelerSystemEntitiesIn(atLeast) {
			es[e.Name] = true
		}
		return as, es
	}
	as, es := in(atLeastVersion(11, 18))
	for name, parent := range assocs {
		a, ok := as[name]
		if !ok {
			t.Errorf("11.18 lacks System.%s", name)
			continue
		}
		if a.Parent != parent || a.Child != "AuthenticationData" || a.Type != "Reference" || a.Owner != "Default" {
			t.Errorf("System.%s = %+v; measured %s -> AuthenticationData, Reference, Default", name, a, parent)
		}
	}
	if !es["AuthenticationData"] {
		t.Error("11.18 lacks System.AuthenticationData")
	}

	as, es = in(atLeastVersion(11, 17))
	for name := range want {
		if es[name] {
			t.Errorf("System.%s listed for 11.17, whose model.mdp has none", name)
		}
	}
	for name := range assocs {
		if _, ok := as[name]; ok {
			t.Errorf("System.%s listed for 11.17", name)
		}
	}
	if !es["User"] {
		t.Error("control: System.User must stay in 11.17")
	}
}
