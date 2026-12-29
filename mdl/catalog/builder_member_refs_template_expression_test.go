// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#3357: a member read only in a text template parameter's
// expression is marked Via template_expression; one a parameter binds is not,
// nor one found both ways.
func TestMemberRefs_TemplateExpressionVia(t *testing.T) {
	idx := &memberRefIndex{
		attributes:     map[string]string{"M.Truck.Model": "", "M.Van.Model": ""},
		associations:   map[string]bool{"M.Booking_Truck": true, "M.Booking_Van": true},
		entities:       map[string]bool{"M.Booking": true, "M.Truck": true, "M.Van": true},
		enumerations:   map[string]bool{},
		enumValues:     map[string]bool{},
		generalization: map[string]string{},
		constants:      map[string]bool{},
		microflows:     map[string]bool{},
	}
	param := func(fields bson.D) bson.D {
		return append(bson.D{{Key: "$Type", Value: "Forms$ClientTemplateParameter"}}, fields...)
	}
	expr := param(bson.D{{Key: "Expression", Value: "if $currentObject/IsTruck then $currentObject/M.Booking_Truck/M.Truck/Model else 'x'"}})
	bound := param(bson.D{{Key: "AttributeRef", Value: bson.D{{Key: "$Type", Value: "DomainModels$AttributeRef"}, {Key: "Attribute", Value: "M.Van.Model"}}}})
	both := param(bson.D{{Key: "Expression", Value: "$currentObject/M.Booking_Van/M.Van/Model"}})
	page := bson.D{{Key: "$Type", Value: "Forms$Page"}, {Key: "Name", Value: "P"},
		{Key: "Params", Value: bson.A{expr, bound, both}}}
	raw, err := bson.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	via := map[string]string{}
	for _, e := range memberRefsInUnit(raw, RefObjectPage, idx) {
		if e.TargetType == RefObjectAttribute {
			via[e.TargetName] = e.Via
		}
	}
	if got, ok := via["M.Truck.Model"]; !ok || got != viaTemplateExpression {
		t.Errorf("M.Truck.Model read only in an expression: Via %q (present %v), want %q", got, ok, viaTemplateExpression)
	}
	if got, ok := via["M.Van.Model"]; !ok || got != "" {
		t.Errorf("M.Van.Model bound by a parameter (and read in an expression): Via %q (present %v), want none", got, ok)
	}
}
