// SPDX-License-Identifier: Apache-2.0

package xpathrefs

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/types"
)

// ako/mxcli#3146. RENAME ATTRIBUTE left a page's XPath data source unchanged,
// reporting it as "could not be resolved", and mx check then reported CE0161
// at the data grid. The page stores its entity as a DomainModels$DirectEntityRef
// whose "Entity" field holds the qualified name — measured by `bson dump` of a
// Data grid 2 (CustomWidgets$CustomWidgetXPathSource) and a list view
// (Forms$ListViewXPathSource) on 11.12.8. The scanner read only
// "EntityRef".QualifiedName, a field neither carries.
func TestScanRewritesDirectEntityRefDatasourceConstraint(t *testing.T) {
	for _, typ := range []string{"CustomWidgets$CustomWidgetXPathSource", "Forms$ListViewXPathSource"} {
		s := &memStore{units: []*types.RawUnit{unit("pg-1", "Forms$Page", bson.D{
			{Key: "Name", Value: "Overview"},
			{Key: "Widgets", Value: bson.A{bson.D{
				{Key: "$Type", Value: typ},
				{Key: "EntityRef", Value: bson.D{
					{Key: "$Type", Value: "DomainModels$DirectEntityRef"},
					{Key: "Entity", Value: "Sales.Person"},
				}},
				{Key: "XPathConstraint", Value: "[FirstName != '']"},
			}}},
		})}}
		res, err := renameIn(s)
		if err != nil {
			t.Fatal(err)
		}
		if res.Total() != 1 || len(res.Skipped) != 0 {
			t.Fatalf("%s: got %d rewrites (skipped: %+v), want 1", typ, res.Total(), res.Skipped)
		}
		if got := constraintsIn(t, s.written["pg-1"]); len(got) != 1 || got[0] != "[GivenName != '']" {
			t.Errorf("%s: stored constraint is %q", typ, got)
		}
	}
}
