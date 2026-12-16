// SPDX-License-Identifier: Apache-2.0

package widgets

import (
	"testing"

	"github.com/mendixlabs/mxcli/modelsdk/widgets/mpk"
)

// A property the project's widget package declares and the embedded template
// lacks is added to every object of an object list. Each object must get its
// own copy: the Data grid 2 template holds three default columns, and on a
// Mendix 9.24 project (whose package adds filterAssociation,
// filterAssociationOptions and filterAssociationOptionLabel to a column) the
// three shared one WidgetProperty, WidgetValue and NoAction each, so the page
// write was refused with "9 element id(s) are used more than once".
func TestAddMissingProperties_EachObjectGetsItsOwnIDs(t *testing.T) {
	ResetPlaceholderCounter()
	objects := [][]any{{float64(2)}, {float64(2)}, {float64(2)}}
	missing := []mpk.PropertyDef{
		{Key: "filterAssociation", Type: "association", Caption: "Filter association"},
		{Key: "filterAssociationOptionLabel", Type: "expression", Caption: "Option caption"},
		{Key: "onPick", Type: "action", Caption: "On pick"},
	}
	_, out, err := addMissingProperties([]any{float64(2)}, objects, map[string]int{}, missing)
	if err != nil {
		t.Fatal(err)
	}

	holders := map[string]int{}
	var collect func(v any)
	collect = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if id, ok := x["$ID"].(string); ok {
				holders[id]++
			}
			for _, e := range x {
				collect(e)
			}
		case []any:
			for _, e := range x {
				collect(e)
			}
		}
	}
	for _, props := range out {
		collect(props)
	}
	if len(holders) == 0 {
		t.Fatal("no property was added; the test proves nothing")
	}
	for id, n := range holders {
		if n > 1 {
			t.Errorf("$ID %s is held by %d elements across the objects, want 1", id, n)
		}
	}

	// The copies still point at the one property type and value type.
	pointer := func(props []any, i int) (string, string) {
		p := props[i].(map[string]any)
		v := p["Value"].(map[string]any)
		return p["TypePointer"].(string), v["TypePointer"].(string)
	}
	for i := 1; i < len(out[0]); i++ {
		pt0, vt0 := pointer(out[0], i)
		for o := 1; o < len(out); o++ {
			if pt, vt := pointer(out[o], i); pt != pt0 || vt != vt0 {
				t.Errorf("object %d property %d points at (%s, %s), want the shared (%s, %s)", o, i, pt, vt, pt0, vt0)
			}
		}
	}
}
