// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"sort"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/microflows"
)

// ako/mxcli#2799 (upstream mendixlabs/mxcli#2048): three ways a document is
// used that left no refs row, so show callers, GRAPH_DEAD_ASSETS and the
// architecture report's unused list all called the target unused:
//   - a navigation menu item that calls a nanoflow (#1579 fixed microflows);
//   - the items of a menu document (show page, call microflow);
//   - a microflow's disallow-concurrent-execution error microflow.
func TestUnrecordedReferenceKindsGetRefsRows(t *testing.T) {
	const mod = model.ID("mod-t")
	mf := func(id, name, errFlow string) *microflows.Microflow {
		return &microflows.Microflow{
			BaseElement: model.BaseElement{ID: model.ID(id)}, ContainerID: mod, Name: name,
			ConcurrencyErrorMicroflow: errFlow,
			ObjectCollection:          &microflows.MicroflowObjectCollection{},
		}
	}
	nfItem := &types.NavMenuItem{Caption: "Open", ActionType: "Forms$CallNanoflowClientAction",
		ActionDoc: map[string]any{"$Type": "Forms$CallNanoflowClientAction", "Nanoflow": "T.NF_Open"}}
	be := &mock.MockBackend{
		IsConnectedFunc:        func() bool { return true },
		GetProjectSettingsFunc: func() (*model.ProjectSettings, error) { return &model.ProjectSettings{}, nil },
		ListModuleSettingsFunc: func() ([]*types.ModuleSettings, error) { return nil, nil },
		ListModulesFunc: func() ([]*model.Module, error) {
			return []*model.Module{{BaseElement: model.BaseElement{ID: mod}, Name: "T"}}, nil
		},
		ListTestflowsFunc: func() ([]*microflows.Testflow, error) { return nil, nil },
		ListRulesFunc:     func() ([]*microflows.Rule, error) { return nil, nil },
		ListNanoflowsFunc: func() ([]*microflows.Nanoflow, error) { return nil, nil },
		GetNavigationFunc: func() (*types.NavigationDocument, error) {
			return &types.NavigationDocument{Profiles: []*types.NavigationProfile{
				{Name: "Responsive", MenuItems: []*types.NavMenuItem{nfItem}},
			}}, nil
		},
		ListMenuDocumentsFunc: func() ([]*types.MenuDocument, error) {
			return []*types.MenuDocument{{ID: "menu-1", ContainerID: mod, Name: "Side_Menu", Items: []*types.NavMenuItem{
				{Caption: "Run", ActionType: "MicroflowAction", Microflow: "T.ACT_FromMenu"},
				{Caption: "More", Items: []*types.NavMenuItem{
					{Caption: "Page", ActionType: "PageAction", Page: "T.Page_FromMenu"},
				}},
			}}}, nil
		},
		ListMicroflowsFunc: func() ([]*microflows.Microflow, error) {
			return []*microflows.Microflow{
				mf("mf-1", "ACT_Guarded", "T.ERR_Busy"),
				mf("mf-2", "ERR_Busy", ""),
				mf("mf-3", "ACT_FromMenu", ""),
			}, nil
		},
	}
	cat, err := New()
	if err != nil {
		t.Fatalf("catalog.New: %v", err)
	}
	t.Cleanup(func() { cat.Close() })
	b := NewBuilder(cat, be)
	b.SetFullMode(true)
	if err := b.Build(nil); err != nil {
		t.Fatalf("catalog build: %v", err)
	}

	var got []string
	for _, row := range queryRows(t, cat, `SELECT SourceType, SourceName, RefKind, TargetType, TargetName FROM refs
		WHERE TargetName IN ('T.NF_Open', 'T.ACT_FromMenu', 'T.Page_FromMenu', 'T.ERR_Busy')`) {
		got = append(got, row[0].(string)+" "+row[1].(string)+" "+row[2].(string)+" "+row[3].(string)+" "+row[4].(string))
	}
	sort.Strings(got)
	want := []string{
		"MENU T.Side_Menu menu_item MICROFLOW T.ACT_FromMenu",
		"MENU T.Side_Menu menu_item PAGE T.Page_FromMenu",
		"MICROFLOW T.ACT_Guarded call MICROFLOW T.ERR_Busy",
		"NAVIGATION Navigation.Responsive menu_item NANOFLOW T.NF_Open",
	}
	if len(got) != len(want) {
		t.Fatalf("refs rows:\n%v\nwant:\n%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("refs rows:\n%v\nwant:\n%v", got, want)
		}
	}
}
