// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#3062 (mendixlabs/mxcli#2134): Studio Pro 10.24.28 writes
// SourceVariable (null) on every Forms$AssociationSource and
// Forms$ImageViewerSource, and its merge throws against a revision without
// it. The table fills it on a stored element that lacks it.
func TestCompletePropertySets_EntityPathSourceVariable(t *testing.T) {
	for _, typ := range []string{"Forms$AssociationSource", "Forms$ImageViewerSource"} {
		unit := mustMarshal(t, bson.D{
			{Key: "$ID", Value: freshID()},
			{Key: "$Type", Value: "Forms$Snippet"},
			{Key: "Source", Value: bson.D{
				{Key: "$ID", Value: freshID()},
				{Key: "$Type", Value: typ},
				{Key: "EntityRef", Value: nil},
			}},
		})
		got := keysOf(t, CompletePropertySets(unit, v("10.24.28")), "Source")
		if sv, ok := got["SourceVariable"]; !ok || sv != nil {
			t.Errorf("%s: SourceVariable = %v (present %v), want null", typ, sv, ok)
		}
	}
}
