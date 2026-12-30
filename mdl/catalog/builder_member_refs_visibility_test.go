// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"sort"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// A widget's visibility expression that reads its context object
// (`Visible: $currentObject/IsTruck`) is CE2729 in mxbuild 11.18.0 when the
// user role may not read the attribute, and SEC012 missed it: `$currentObject`
// had no type in the member walk, so the read was no edge at all
// (follow-up to ako/mxcli#3357).
func TestMemberRefs_VisibilityReadsContextObject(t *testing.T) {
	idx := &memberRefIndex{
		attributes: map[string]string{
			"M.Booking.IsTruck": "", "M.Booking.Note": "", "M.Customer.IsVip": "",
			"M.Order.IsOpen": "", "M.Line.IsFree": "", "M.Other.Flag": "", "M.Other.Note": "",
		},
		associations:   map[string]bool{"M.Order_Customer": true},
		entities:       map[string]bool{"M.Booking": true, "M.Customer": true, "M.Order": true, "M.Line": true, "M.Other": true},
		enumerations:   map[string]bool{},
		enumValues:     map[string]bool{},
		generalization: map[string]string{},
		constants:      map[string]bool{},
		microflows:     map[string]bool{},
	}
	d := func(typ string, kv ...any) bson.D {
		out := bson.D{{Key: "$Type", Value: typ}}
		for i := 0; i < len(kv); i += 2 {
			out = append(out, bson.E{Key: kv[i].(string), Value: kv[i+1]})
		}
		return out
	}
	visible := func(expr string) bson.D {
		return d("Forms$ConditionalVisibilitySettings", "Expression", expr)
	}
	direct := func(entity string) bson.D { return d("DomainModels$DirectEntityRef", "Entity", entity) }
	container := func(expr string) bson.D {
		return d("Forms$DivContainer", "ConditionalVisibilitySettings", visible(expr), "Widgets", bson.A{int32(3)})
	}
	dataView := func(src bson.D, own string, widgets ...any) bson.D {
		var vis any
		if own != "" {
			vis = visible(own)
		}
		return d("Forms$DataView", "ConditionalVisibilitySettings", vis, "DataSource", src, "Widgets", append(bson.A{int32(3)}, widgets...))
	}
	page := d("Forms$Page", "Name", "P",
		"Parameters", bson.A{int32(3), d("Forms$PageParameter", "Name", "Cust",
			"ParameterType", d("DataTypes$ObjectType", "Entity", "M.Customer"))},
		"Widgets", bson.A{int32(3),
			// A data view over a database entity: the reported case.
			dataView(d("Forms$DataViewSource", "EntityRef", direct("M.Booking")), "",
				container("$currentObject/IsTruck"),
				// A nested data view's own visibility is evaluated around it.
				dataView(d("Forms$DataViewSource", "EntityRef", direct("M.Other")), "$currentObject/Note")),
			// A data view on a page parameter (EntityRef null, as Studio Pro stores it).
			dataView(d("Forms$DataViewSource", "EntityRef", nil,
				"SourceVariable", d("Forms$PageVariable", "PageParameter", "Cust", "SnippetParameter", "", "Widget", "", "SubKey", "")), "",
				container("$currentObject/IsVip")),
			// Over an association: the last step's destination.
			dataView(d("Forms$ListViewXPathSource", "EntityRef", d("DomainModels$IndirectEntityRef",
				"Steps", bson.A{int32(2), d("DomainModels$EntityRefStep", "Association", "M.Order_Customer", "DestinationEntity", "M.Order")})), "",
				container("$currentObject/IsOpen")),
			// A pluggable widget with one data source: a data grid column's content.
			d("CustomWidgets$CustomWidget", "Object", d("CustomWidgets$WidgetObject", "Properties", bson.A{int32(2),
				d("CustomWidgets$WidgetProperty", "Value", d("CustomWidgets$WidgetValue",
					"DataSource", d("Forms$DataViewSource", "EntityRef", direct("M.Line")))),
				// Every stored value has a DataSource key, null on all but one.
				d("CustomWidgets$WidgetProperty", "Value", d("CustomWidgets$WidgetValue", "DataSource", nil,
					"Widgets", bson.A{int32(2), container("$currentObject/IsFree")})),
			})),
			// Control: a microflow source states no entity, so nothing resolves.
			dataView(d("Forms$MicroflowSource", "MicroflowSettings", d("Forms$MicroflowSettings", "Microflow", "M.DS")), "",
				container("$currentObject/Flag")),
			// Control: outside any data container there is no context object.
			container("$currentObject/Flag"),
		})
	raw, err := bson.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range memberRefsInUnit(raw, RefObjectPage, idx) {
		if e.TargetType == RefObjectAttribute {
			got = append(got, e.TargetName+"|"+e.Via)
		}
	}
	sort.Strings(got)
	want := []string{"M.Booking.IsTruck|", "M.Booking.Note|", "M.Customer.IsVip|", "M.Line.IsFree|", "M.Order.IsOpen|"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("attribute edges:\n got %v\nwant %v", got, want)
	}
}
