// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/visitor"
)

func widget42(t *testing.T, src string) []string {
	t.Helper()
	prog, errs := visitor.Build(src)
	if len(errs) > 0 {
		t.Fatalf("parse: %v\n%s", errs[0], src)
	}
	var out []string
	for _, v := range ValidateProgram(prog, "") {
		if v.RuleID == "MDL-WIDGET42" {
			out = append(out, v.Message)
		}
	}
	return out
}

const bareTextPage = `mdl 1;
create page Shop.Product_View (title: 'Product', layout: Atlas_Core.Atlas_Default) {
  dataview dvProduct (datasource: microflow Shop.DS_Product) {
    %s
  }
};
`

// TestBarePathAsWidgetTextIsRefused is ako/mxcli#3107 (upstream
// mendixlabs/mxcli#2163): `content: $currentObject/Name` on a dynamic text and
// `caption: $currentObject/Name` on a button passed check and exec, and the
// stored text was empty — a blank text and a blank button at runtime, and mx
// check silent. Any other expression there is refused as MDL-WIDGET42; the
// bare path parsed as a data source and slipped past it.
func TestBarePathAsWidgetTextIsRefused(t *testing.T) {
	for name, w := range map[string]string{
		"dynamictext content":  `dynamictext txtName (content: $currentObject/Name)`,
		"actionbutton caption": `actionbutton btnName (caption: $currentObject/Name, action: close page)`,
	} {
		got := widget42(t, sprintfPage(w))
		if len(got) != 1 || !strings.Contains(got[0], "$currentObject/Name") || !strings.Contains(got[0], "{1}") {
			t.Errorf("%s: got %q, want one MDL-WIDGET42 naming the path and the {1} template form", name, got)
		}
	}
	// Controls: the template form, and a literal.
	for name, w := range map[string]string{
		"template": `dynamictext txtName (content: '{1}', contentparams: ({1} = Name))`,
		"literal":  `actionbutton btnName (caption: 'Save', action: close page)`,
	} {
		if got := widget42(t, sprintfPage(w)); len(got) != 0 {
			t.Errorf("%s: unexpected %q", name, got)
		}
	}
}

func sprintfPage(w string) string { return strings.Replace(bareTextPage, "%s", w, 1) }
