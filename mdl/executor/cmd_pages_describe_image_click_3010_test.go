// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// #3010: describe of a pluggable Image printed neither its on-click action nor
// its icon size, so an image copied from DESCRIBE had no action and the default
// size 14. The action is stored as a Forms$FormAction whose page is in
// FormSettings.Form — the reader looked only in PageSettings.Page.
func imageWidgetMap(props map[string]map[string]any) map[string]any {
	var types, values []any
	for key, value := range props {
		id := "type-" + key
		types = append(types, map[string]any{"$ID": id, "PropertyKey": key})
		values = append(values, map[string]any{"TypePointer": id, "Value": value})
	}
	return map[string]any{
		"Type": map[string]any{
			"WidgetId":   "com.mendix.widget.web.image.Image",
			"ObjectType": map[string]any{"PropertyTypes": types},
		},
		"Object": map[string]any{"Properties": values},
	}
}

func describeImage(t *testing.T, w map[string]any) string {
	t.Helper()
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListPagesFunc:   func() ([]*pages.Page, error) { return nil, nil },
	}
	ctx, _ := newMockCtx(t, withBackend(mb))
	var raw rawWidget
	extractImageProperties(ctx, w, &raw)
	return strings.Join(describeImageWidgetProps(ctx, raw), ", ")
}

func TestDescribeImage_OnClickShowPageAndIconSize_3010(t *testing.T) {
	w := imageWidgetMap(map[string]map[string]any{
		"datasource":  {"PrimitiveValue": "icon"},
		"onClickType": {"PrimitiveValue": "action"},
		"iconSize":    {"PrimitiveValue": "32"},
		"onClick": {"Action": map[string]any{
			"$Type": "Forms$FormAction",
			"FormSettings": map[string]any{
				"$Type": "Forms$FormSettings", "Form": "MyFirstModule.Target_Page",
			},
		}},
	})
	got := describeImage(t, w)
	for _, want := range []string{"OnClick: show page MyFirstModule.Target_Page", "IconSize: 32"} {
		if !strings.Contains(got, want) {
			t.Errorf("describe = %q, want it to contain %q", got, want)
		}
	}
}

// CONTROL: the default icon size and no action print nothing extra.
func TestDescribeImage_DefaultsPrintNothing_3010(t *testing.T) {
	w := imageWidgetMap(map[string]map[string]any{
		"datasource":  {"PrimitiveValue": "icon"},
		"onClickType": {"PrimitiveValue": "action"},
		"iconSize":    {"PrimitiveValue": "14"},
		"onClick":     {"Action": map[string]any{"$Type": "Forms$NoAction"}},
	})
	got := describeImage(t, w)
	if strings.Contains(got, "IconSize") || strings.Contains(got, "OnClick") {
		t.Errorf("describe = %q, want no IconSize or OnClick", got)
	}
}
