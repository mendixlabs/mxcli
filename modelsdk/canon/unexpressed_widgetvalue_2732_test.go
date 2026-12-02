// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#2732 (upstream mendixlabs/mxcli#2006): `create or modify page`
// turning a Data grid 2 attribute column into a customContent column wrote
// the column's `tooltip` null — the property the widget hides for custom
// content, which must be null — and CarryUnexpressed put the stored empty
// ClientTemplate back, because null against an empty template is how it
// recognises an unset screen-reader label. mx check: CE0463 on the grid.
//
// In a pluggable widget's value the writer chooses null or an empty template
// from the widget's editorConfig (#574, #931): null is hidden, empty is shown
// and unset. The two do not mean the same thing there, so nothing is carried.

func widgetValueTextTemplate(tt any) []byte {
	val := bson.D{
		{Key: "$ID", Value: id16(0x41)},
		{Key: "$Type", Value: "CustomWidgets$WidgetValue"},
		{Key: "PrimitiveValue", Value: ""},
		{Key: "TextTemplate", Value: tt},
	}
	prop := bson.D{{Key: "$ID", Value: id16(0x40)}, {Key: "$Type", Value: "CustomWidgets$WidgetProperty"}, {Key: "Value", Value: val}}
	b, _ := bson.Marshal(bson.D{{Key: "$ID", Value: id16(0xAA)}, {Key: "$Type", Value: "Forms$Page"}, {Key: "Properties", Value: bson.A{int32(2), prop}}})
	return b
}

func TestUnexpressed_HiddenWidgetValueTemplateStaysNull_2732(t *testing.T) {
	assertLands(t, "widget value TextTemplate null over a stored empty template",
		widgetValueTextTemplate(nil), widgetValueTextTemplate(emptyTemplate()))
	// Control: an unset screen-reader label on a built-in widget is still
	// carried — Studio Pro stores it empty, the writer null, both "no label".
	assertElided(t, "screen-reader label", widget("x", nil), widget("x", emptyTemplate()))
}
