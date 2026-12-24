// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

func mfAction(mf string) map[string]any {
	return map[string]any{"$Type": "Forms$MicroflowAction",
		"MicroflowSettings": map[string]any{"$Type": "Forms$MicroflowSettings", "Microflow": mf}}
}

// ako/mxcli#3280 (upstream mendixlabs/mxcli#2246): widgets() has one
// microflow_ref per widget, the alphabetically first, and refs says only
// "action" per page, so no rule could see which event of a widget calls a
// microflow: tbBoth, with its on-change and on-leave microflows swapped, looked
// the same as tbChange. widget_actions has one row per event and target.
func TestWidgetActionsRecordTheEvent(t *testing.T) {
	const modID = model.ID("mod-tmp")
	pg := &pages.Page{Name: "Sale_Edit"}
	pg.ID = "pg-1"
	pg.ContainerID = modID

	textbox := func(name string, actions map[string]string) map[string]any {
		w := map[string]any{"$Type": "Forms$TextBox", "$ID": "id-" + name, "Name": name,
			"OnEnterAction": map[string]any{"$Type": "Forms$NoAction"}}
		for k, mf := range actions {
			w[k] = mfAction(mf)
		}
		return w
	}
	raw := map[string]any{
		"$Type": "Forms$Page",
		"FormCall": map[string]any{
			"Arguments": []any{int32(2), map[string]any{
				"Widgets": []any{int32(2),
					textbox("tbChange", map[string]string{"OnChangeAction": "Tmp.OCh_Sale"}),
					textbox("tbBoth", map[string]string{"OnChangeAction": "Tmp.OLe_Sale", "OnLeaveAction": "Tmp.OCh_Sale"}),
					map[string]any{"$Type": "Forms$ListView", "$ID": "id-lvSales", "Name": "lvSales",
						"DataSource": map[string]any{"$Type": "Forms$MicroflowSource",
							"MicroflowSettings": map[string]any{"Microflow": "Tmp.DS_Sales"}},
						"ClickAction": mfAction("Tmp.ACT_Sale_Open"),
						"Widgets": []any{int32(2),
							map[string]any{"$Type": "Forms$ActionButton", "$ID": "id-btn", "Name": "btnOpen",
								"Action": map[string]any{"$Type": "Forms$CallNanoflowClientAction", "Nanoflow": "Tmp.NF_Open"}},
						}},
					// A pluggable widget: the event is the property key its
					// package declares, resolved through the TypePointer.
					map[string]any{"$Type": "CustomWidgets$CustomWidget", "$ID": "id-dg", "Name": "dgSales",
						"Type": map[string]any{"WidgetId": "com.mendix.widget.web.datagrid.Datagrid",
							"ObjectType": map[string]any{"PropertyTypes": []any{int32(2),
								map[string]any{"$ID": "pt-ds", "PropertyKey": "datasource", "ValueType": map[string]any{"Type": "DataSource"}},
								map[string]any{"$ID": "pt-click", "PropertyKey": "onClick", "ValueType": map[string]any{"Type": "Action"}},
							}}},
						"Object": map[string]any{"Properties": []any{int32(2),
							map[string]any{"$Type": "CustomWidgets$WidgetProperty", "TypePointer": "pt-ds", "Value": map[string]any{
								"DataSource": map[string]any{"$Type": "Forms$MicroflowSource",
									"MicroflowSettings": map[string]any{"Microflow": "Tmp.DS_Sales"}}}},
							map[string]any{"$Type": "CustomWidgets$WidgetProperty", "TypePointer": "pt-click", "Value": map[string]any{
								"Action": mfAction("Tmp.ACT_Sale_Open")}},
						}}},
				},
			}},
		},
	}

	cat, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	tx, err := cat.CatalogDB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	b := &Builder{
		catalog: cat,
		reader: &mock.MockBackend{
			ListPagesFunc:  func() ([]*pages.Page, error) { return []*pages.Page{pg}, nil },
			GetRawUnitFunc: func(model.ID) (map[string]any, error) { return raw, nil },
			GetNavigationFunc: func() (*types.NavigationDocument, error) {
				return &types.NavigationDocument{}, nil
			},
		},
		snapshot: &Snapshot{ID: "snap-1"},
		hierarchy: &hierarchy{
			moduleIDs:       map[model.ID]bool{modID: true},
			moduleNames:     map[model.ID]string{modID: "Tmp"},
			containerParent: map[model.ID]model.ID{},
			folderNames:     map[model.ID]string{},
		},
		tx:       wrapTx(tx),
		fullMode: true,
	}
	if err := b.buildPages(); err != nil {
		t.Fatalf("buildPages: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	got := agentQueryRows(t, cat, `
		SELECT w.Name, a.Event, a.TargetType, a.Target, a.ContainerQualifiedName, a.ContainerType, a.ModuleName
		FROM widget_actions a JOIN widgets w ON a.WidgetId = w.Id
		ORDER BY w.Name, a.Event, a.Target`)
	want := []string{
		"btnOpen|OnClick|NANOFLOW|Tmp.NF_Open|Tmp.Sale_Edit|PAGE|Tmp",
		"dgSales|datasource|MICROFLOW|Tmp.DS_Sales|Tmp.Sale_Edit|PAGE|Tmp",
		"dgSales|onClick|MICROFLOW|Tmp.ACT_Sale_Open|Tmp.Sale_Edit|PAGE|Tmp",
		"lvSales|DataSource|MICROFLOW|Tmp.DS_Sales|Tmp.Sale_Edit|PAGE|Tmp",
		"lvSales|OnClick|MICROFLOW|Tmp.ACT_Sale_Open|Tmp.Sale_Edit|PAGE|Tmp",
		"tbBoth|OnChange|MICROFLOW|Tmp.OLe_Sale|Tmp.Sale_Edit|PAGE|Tmp",
		"tbBoth|OnLeave|MICROFLOW|Tmp.OCh_Sale|Tmp.Sale_Edit|PAGE|Tmp",
		"tbChange|OnChange|MICROFLOW|Tmp.OCh_Sale|Tmp.Sale_Edit|PAGE|Tmp",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("widget_actions:\n got %q\nwant %q", got, want)
	}
}
