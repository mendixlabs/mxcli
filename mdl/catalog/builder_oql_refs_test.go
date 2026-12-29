// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"reflect"
	"testing"
)

// ako/mxcli#3356: the edges a view entity's OQL gives it.
func TestOQLRefs(t *testing.T) {
	idx := &memberRefIndex{
		attributes: map[string]string{
			"M.Child.Name": "", "M.Parent.IsClean": "", "M.Parent.Name": "", "M.Order.Limit": "",
		},
		associations:   map[string]bool{"M.Child_Parent": true},
		entities:       map[string]bool{"M.Child": true, "M.Parent": true, "M.Order": true},
		enumerations:   map[string]bool{},
		enumValues:     map[string]bool{},
		generalization: map[string]string{},
	}
	for _, c := range []struct {
		name, oql string
		want      []refEdge
	}{
		{"alias column, path in where (the report)",
			"select c.Name as Name\nfrom M.Child as c\nwhere c/M.Child_Parent/M.Parent/IsClean = false",
			[]refEdge{
				{RefObjectAssociation, "M.Child_Parent", RefKindMember, ""},
				{RefObjectAttribute, "M.Child.Name", RefKindMember, ""},
				{RefObjectAttribute, "M.Parent.IsClean", RefKindMember, ""},
				{RefObjectEntity, "M.Child", RefKindRetrieve, ""},
				{RefObjectEntity, "M.Parent", RefKindMember, ""},
			}},
		{"join over a path, Mendix's from-first order, comment and literal",
			"from M.Child as c -- c.Gone is not a column\ninner join c/M.Child_Parent/M.Parent as p\nwhere p.Name != 'c.Name'\nselect p.IsClean as Clean",
			[]refEdge{
				{RefObjectAssociation, "M.Child_Parent", RefKindMember, ""},
				{RefObjectAttribute, "M.Parent.IsClean", RefKindMember, ""},
				{RefObjectAttribute, "M.Parent.Name", RefKindMember, ""},
				{RefObjectEntity, "M.Child", RefKindRetrieve, ""},
				{RefObjectEntity, "M.Parent", RefKindMember, ""},
				{RefObjectEntity, "M.Parent", RefKindRetrieve, ""},
			}},
		{"quoted names, alias without as",
			`select o."Limit" as L from M."Order" o`,
			[]refEdge{
				{RefObjectAttribute, "M.Order.Limit", RefKindMember, ""},
				{RefObjectEntity, "M.Order", RefKindRetrieve, ""},
			}},
		// Control: a name the model does not have gives no edge.
		{"control: unknown names", "select x.Name as Name from M.Gone as x", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := oqlRefs(c.oql, idx)
			if len(got) == 0 && len(c.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got  %v\nwant %v", got, c.want)
			}
		})
	}
}
