// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#3062 (mendixlabs/mxcli#2134): Studio Pro writes SourceVariable on
// every Forms$ImageViewerSource — null when the image binds $currentObject —
// and its merge throws "do not have the same properties" against a revision
// that left the key out.
func TestImageViewerSourceWritesANullSourceVariable(t *testing.T) {
	img := &pages.DynamicImage{
		DataSource: &pages.AssociationSource{EntityPath: "Mod.Stock_ItemImage/Mod.ItemImage"},
	}
	img.Name = "dynamicImage1"
	src, ok := docGet(encodeWidget(t, img), "DataSource").(bson.D)
	if !ok {
		t.Fatal("no DataSource")
	}
	for _, e := range src {
		if e.Key == "SourceVariable" {
			if e.Value != nil {
				t.Errorf("SourceVariable = %#v, want null for $currentObject", e.Value)
			}
			return
		}
	}
	t.Errorf("Forms$ImageViewerSource has no SourceVariable key: %v", src)
}
