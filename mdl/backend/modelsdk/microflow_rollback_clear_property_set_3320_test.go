// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/bsoncompat"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#3320 (upstream mendixlabs/mxcli#2255): a `rollback` without an
// `on error` clause was stored without ErrorHandlingType and a `clear` without
// Value. mx check is clean, but Mendix's merge compares property NAMES and
// aborts the merge of the whole project when the base has the key.
//
// The values are measured: `mx convert -p` on Mendix 11.18.0 re-serialized the
// microflow mxcli wrote and added exactly these two keys,
// RollbackAction.ErrorHandlingType = "Rollback" and ChangeListAction.Value = "".
func TestRollbackAndClearStoreStudioProPropertySet3320(t *testing.T) {
	proj := copyFixture(t)
	b := New()
	if err := b.Connect(proj); err != nil {
		t.Fatalf("connect: %v", err)
	}
	mod, err := b.GetModuleByName("MyFirstModule")
	if err != nil || mod == nil {
		t.Fatalf("GetModuleByName: %v", err)
	}
	mf := &microflows.Microflow{
		ContainerID: mod.ID,
		Name:        "ZZ_RollbackClear",
		ObjectCollection: &microflows.MicroflowObjectCollection{
			Objects: []microflows.MicroflowObject{
				actionActivity(&microflows.RollbackObjectAction{RollbackVariable: "Obj"}),
				actionActivity(&microflows.ChangeListAction{ChangeVariable: "L", Type: microflows.ChangeListTypeClear}),
			},
		},
	}
	if err := b.CreateMicroflow(mf); err != nil {
		t.Fatalf("CreateMicroflow: %v", err)
	}
	if err := b.Disconnect(); err != nil {
		t.Fatalf("disconnect: %v", err)
	}

	got := actionsByType(t, readUnitBytes(t, proj, string(mf.ID)))
	for _, w := range []struct{ typ, key, val string }{
		{"Microflows$RollbackAction", "ErrorHandlingType", "Rollback"},
		{"Microflows$ChangeListAction", "Value", ""},
	} {
		props, ok := got[w.typ]
		if !ok {
			t.Fatalf("no %s stored", w.typ)
		}
		v, ok := props[w.key]
		if !ok {
			t.Errorf("%s stored without %s; Studio Pro writes %q", w.typ, w.key, w.val)
			continue
		}
		if v != w.val {
			t.Errorf("%s.%s = %#v, want %q", w.typ, w.key, v, w.val)
		}
	}
}

// actionsByType flattens every element of the stored unit into a map keyed by
// its $Type (the last one wins).
func actionsByType(t *testing.T, raw []byte) map[string]bson.M {
	t.Helper()
	var doc bson.M
	if err := bsoncompat.UnmarshalDocM(raw, &doc); err != nil {
		t.Fatalf("unmarshal unit: %v", err)
	}
	out := map[string]bson.M{}
	var walk func(any)
	walk = func(v any) {
		switch n := v.(type) {
		case bson.M:
			if ty, _ := n["$Type"].(string); ty != "" {
				out[ty] = n
			}
			for _, c := range n {
				walk(c)
			}
		case bson.D:
			m := bson.M{}
			for _, e := range n {
				m[e.Key] = e.Value
			}
			walk(m)
		case bson.A:
			for _, c := range n {
				walk(c)
			}
		}
	}
	walk(doc)
	return out
}
