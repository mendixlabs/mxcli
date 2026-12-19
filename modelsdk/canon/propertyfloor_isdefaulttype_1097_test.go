// SPDX-License-Identifier: Apache-2.0

package canon_test

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/canon"
)

// ako/mxcli#1097: 50 of the 62 elements whose property names differ from what
// Studio Pro writes, on a project built through MDL (Mendix 11.13.0), were
// Import/ExportMappings$ValueMappingElement carrying IsDefaultType. Mendix
// declares isDefaultType on the OBJECT mapping element only (upstream #882,
// TestMappingValueElementsOmitIsDefaultType), and `mx convert` 11.13.0 strips
// it from every value element on both sides.
//
// The writers stopped emitting it (#882, then the consumed-REST inline mappings
// in TestRestInlineMappingValueElementsOmitIsDefaultType), but a project written
// before that keeps the key: gen hangs the accessor on the shared
// Mappings$Element base, so the floor saw it as declared and neither a rewrite
// nor `mxcli fix property-sets` dropped it — mx diff / merge kept throwing.

func mappingWithIsDefaultType(t *testing.T, side string) []byte {
	t.Helper()
	b, err := bson.Marshal(bson.D{
		{Key: "$ID", Value: id(1)},
		{Key: "$Type", Value: side + "Mappings$" + side + "Mapping"},
		{Key: "Elements", Value: bson.A{int32(2), bson.D{
			{Key: "$ID", Value: id(2)},
			{Key: "$Type", Value: side + "Mappings$" + side + "ObjectMappingElement"},
			{Key: "IsDefaultType", Value: false},
			{Key: "Children", Value: bson.A{int32(2), bson.D{
				{Key: "$ID", Value: id(3)},
				{Key: "$Type", Value: side + "Mappings$ValueMappingElement"},
				{Key: "IsDefaultType", Value: false},
				{Key: "ExposedName", Value: "name"},
			}}},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// keysOfType returns the key names of the first element of $Type typ.
func keysOfType(t *testing.T, raw []byte, typ string) map[string]bool {
	t.Helper()
	var doc bson.D
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var walk func(v any) map[string]bool
	walk = func(v any) map[string]bool {
		switch x := v.(type) {
		case bson.D:
			keys := map[string]bool{}
			isTyp := false
			for _, e := range x {
				keys[e.Key] = true
				if e.Key == "$Type" && e.Value == typ {
					isTyp = true
				}
			}
			if isTyp {
				return keys
			}
			for _, e := range x {
				if r := walk(e.Value); r != nil {
					return r
				}
			}
		case bson.A:
			for _, e := range x {
				if r := walk(e); r != nil {
					return r
				}
			}
		}
		return nil
	}
	keys := walk(doc)
	if keys == nil {
		t.Fatalf("no %s in the document", typ)
	}
	return keys
}

func TestStripUndeclared_ValueMappingElementDropsIsDefaultType(t *testing.T) {
	for _, side := range []string{"Import", "Export"} {
		for _, pv := range []string{"10.24.0", "11.13.0"} {
			t.Run(side+"/"+pv, func(t *testing.T) {
				out, err := canon.StripUndeclaredProperties(mappingWithIsDefaultType(t, side), ver(pv))
				if err != nil {
					t.Fatal(err)
				}
				value := keysOfType(t, out, side+"Mappings$ValueMappingElement")
				if value["IsDefaultType"] {
					t.Errorf("%s value mapping element kept IsDefaultType on %s, which Mendix does not declare there", side, pv)
				}
				if !value["ExposedName"] {
					t.Errorf("%s value mapping element lost ExposedName", side)
				}
				// Control: the object element owns the property, and keeps it.
				if !keysOfType(t, out, side+"Mappings$"+side+"ObjectMappingElement")["IsDefaultType"] {
					t.Errorf("%s object mapping element lost IsDefaultType, which it declares", side)
				}
			})
		}
	}
}
