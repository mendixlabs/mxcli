// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/mdl/backend/widgetobj"
	"github.com/mendixlabs/mxcli/mdl/bsonutil"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// SetWidgetAttributeCondition writes Studio Pro's "Visible / Editable: based on
// attribute value" onto a stored widget: the attribute, one condition per value
// it can hold, and the parameter it is read from (nil for the enclosing object),
// as resolved by the caller with CREATE PAGE's rule (ako/mxcli#3011). The shape
// is the one CREATE writes: Conditions marker 2, an empty Expression, and for
// visibility the module roles kept as they were — a separate setting on the
// same node (mendixlabs/mxcli#1460).
func (m *Mutator) SetWidgetAttributeCondition(widgetRef string, editable bool, attribute string,
	conditions []pages.ValueCondition, source *pages.WidgetVariable) error {
	result := m.widgetFinder(m.rawData, widgetRef)
	if result == nil {
		return m.widgetNotFoundError(widgetRef)
	}
	if len(result.colPropKeys) > 0 {
		return fmt.Errorf("an attribute condition on a data grid column is not supported by alter page set: use `replace` on the column")
	}
	widget := result.widget
	field, typeName := "ConditionalVisibilitySettings", "Forms$ConditionalVisibilitySettings"
	if editable {
		field, typeName = "ConditionalEditabilitySettings", "Forms$ConditionalEditabilitySettings"
	}
	conds := bson.A{int32(2)}
	for _, c := range conditions {
		conds = append(conds, bson.D{
			{Key: "$ID", Value: bsonutil.NewIDBsonBinary()},
			{Key: "$Type", Value: "Enumerations$Condition"},
			{Key: "AttributeValue", Value: c.Value},
			{Key: "EditableVisible", Value: c.Visible},
		})
	}
	var sv any
	if source != nil && (source.Widget != "" || source.Variable != "") {
		sv = widgetobj.PageVariableBSON(source.Widget, source.Variable, source.Kind)
	}
	doc := bson.D{
		{Key: "$ID", Value: bsonutil.NewIDBsonBinary()},
		{Key: "$Type", Value: typeName},
		{Key: "Attribute", Value: attribute},
		{Key: "Conditions", Value: conds},
		{Key: "Expression", Value: ""},
	}
	if !editable {
		roles := any(bson.A{int32(1)})
		if stored := storedVisibleRoles(widget); stored != nil {
			roles = stored
		}
		doc = append(doc,
			bson.E{Key: "IgnoreSecurity", Value: false},
			bson.E{Key: "ModuleRoles", Value: roles},
		)
	}
	doc = append(doc, bson.E{Key: "SourceVariable", Value: sv})
	if !bsonnav.DSet(widget, field, doc) {
		if editable {
			return fmt.Errorf("widget does not support conditional editability (only input widgets are editable)")
		}
		return fmt.Errorf("widget does not support conditional visibility")
	}
	if editable {
		// The element only applies under the enum that says so, as for an
		// editability expression.
		key := editabilityKey(widget)
		if _, isEnum := bsonnav.DGet(widget, key).(string); isEnum {
			bsonnav.DSet(widget, key, "Conditional")
		}
	}
	return nil
}
