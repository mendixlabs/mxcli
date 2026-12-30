// SPDX-License-Identifier: Apache-2.0

package widgetobj

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// ako/mxcli#3360 (upstream mendixlabs/mxcli#2276): a Data grid 2 column written
// by `alter page … replace/insert … column` stored `Tooltip: '{1}'` without its
// TooltipParams, so mx check reported CE0720 "Place holder index 1 is greater
// than 0". create page, through the widget engine, keeps them.
func TestBuildDataGrid2Column_TooltipKeepsParams_3360(t *testing.T) {
	ids := map[string]pages.PropertyTypeIDEntry{
		"tooltip": {PropertyTypeID: "00000000000000000000000000003360", ValueTypeID: "00000000000000000000000000003361", ValueType: "TextTemplate"},
	}
	param := &pages.ClientTemplateParameter{
		BaseElement:  model.BaseElement{ID: "00000000000000000000000000003362", TypeName: "Forms$ClientTemplateParameter"},
		AttributeRef: "MyFirstModule.Sale.Title",
	}
	spec := &backend.DataGridColumnSpec{
		Attribute:     "MyFirstModule.Sale.Title",
		Properties:    map[string]any{"Tooltip": "{1}"},
		TooltipParams: []*pages.ClientTemplateParameter{param},
	}
	got := fmt.Sprint(BuildDataGrid2Column(nil, spec, "", ids))
	if !strings.Contains(got, "MyFirstModule.Sale.Title") || !strings.Contains(got, "Forms$ClientTemplateParameter") {
		t.Errorf("the tooltip's parameter was dropped:\n%s", got)
	}
	// Control: the same tooltip with no parameters writes none.
	spec.TooltipParams = nil
	if got := fmt.Sprint(BuildDataGrid2Column(nil, spec, "", ids)); strings.Contains(got, "Forms$ClientTemplateParameter") {
		t.Errorf("control: a tooltip with no parameters got one:\n%s", got)
	}
}
