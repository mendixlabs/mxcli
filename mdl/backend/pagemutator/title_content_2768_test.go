// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#2768 (upstream mendixlabs/mxcli#2026): a page title widget
// (Forms$Title) shows its page's Title and stores no text of its own, so
// `set (Content: 'X') on t` was refused "widget has no Content property" with
// nothing saying where text of its own goes.
func TestSetTitleContent_SaysWhereHeadingTextGoes_2768(t *testing.T) {
	for _, prop := range []string{"Content", "Caption"} {
		w := bson.D{{Key: "$Type", Value: "Forms$Title"}, {Key: "Name", Value: "pageTitle1"}}
		err := setRawWidgetPropertyMut(w, prop, "X")
		if err == nil {
			t.Fatalf("%s on a title was accepted", prop)
		}
		for _, want := range []string{"page's Title", "dynamictext"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q does not mention %q", prop, err, want)
			}
		}
	}
}
