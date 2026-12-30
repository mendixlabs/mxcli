// SPDX-License-Identifier: Apache-2.0

// ako/mxcli#3382 (mendixlabs/mxcli#2282): a button in the control bar of a
// Data grid 2 inside dataView1, with `Visible: $dataView1/IsRuntimeMode`,
// passed check and exec; mx check 11.18.0 reported CE0117 "Error(s) in
// expression." at the button. Measured in one mx check 11.18.0 run, all
// written with exec --no-check:
//
//   - `$dataView1/…` in Visible, control bar of a grid in dataView1: CE0117
//   - the same in a gallery's filters placeholder: CE0117
//   - `$currentObject/…` there, `$dvOuter/…` (one container further out), the
//     page parameter `$Order/…`, and `$dataView1/…` from a list view item:
//     0 errors
//
// An action argument naming the container in a control bar is Studio Pro's own
// spelling and builds (ako/mxcli#2109), so only expression slots are judged.
package executor

import (
	"strings"
	"testing"
)

func controlBarExprPage(visible string) string {
	return `mdl 1;
create page M.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default, Params: ( $Order: M.Order ) ) {
  dataview dvOuter ( DataSource: $Order ) {
    dataview dataView1 ( DataSource: $Order ) {
      datagrid dgLines ( DataSource: database from M.Line ) {
        controlbar cb1 {
          actionbutton btnNew ( Caption: 'New', Action: close_page, Visible: ` + visible + ` )
        }
        column ( Attribute: Qty )
      }
    }
  }
};`
}

func TestCheck_ControlBarExpressionReadsContainerAroundGrid_3382(t *testing.T) {
	for _, tc := range []struct {
		name, visible string
		refused       bool
	}{
		{"container around the grid (the report)", "$dataView1/IsRuntimeMode", true},
		{"inside a larger expression", "$dataView1/IsRuntimeMode and true", true},
		{"$currentObject (control)", "$currentObject/IsRuntimeMode", false},
		{"one container further out (control)", "$dvOuter/IsRuntimeMode", false},
		{"page parameter (control)", "$Order/IsRuntimeMode", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ownContainerRules(t, controlBarExprPage(tc.visible))
			if tc.refused != (len(got) > 0) {
				t.Errorf("Visible: %s refused = %v, want %v:\n%s", tc.visible, len(got) > 0, tc.refused, strings.Join(got, "\n"))
			}
			if tc.refused && len(got) > 0 && !strings.Contains(got[0], "CE0117") {
				t.Errorf("message must name CE0117: %s", got[0])
			}
		})
	}
}

func TestCheck_GalleryFilterExpressionReadsContainerAroundGallery_3382(t *testing.T) {
	page := func(visible string) string {
		return `mdl 1;
create page M.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default, Params: ( $Order: M.Order ) ) {
  dataview dataView1 ( DataSource: $Order ) {
    gallery gal ( DataSource: database from M.Line ) {
      filter f1 {
        actionbutton btnGal ( Caption: 'New', Action: close_page, Visible: ` + visible + ` )
      }
      template t1 { dynamictext tx ( Content: 'x' ) }
    }
  }
};`
	}
	if got := ownContainerRules(t, page("$dataView1/IsRuntimeMode")); len(got) == 0 {
		t.Error("$dataView1 in a gallery's filters placeholder inside dataView1 was accepted; mx check reports CE0117")
	}
	if got := ownContainerRules(t, page("$currentObject/IsRuntimeMode")); len(got) != 0 {
		t.Errorf("control: $currentObject refused:\n%s", strings.Join(got, "\n"))
	}
}

// A list view item is its own object context: `$dataView1` from there is an
// outer container and builds (measured, 0 errors).
func TestCheck_ListViewItemReadsContainerAround_3382(t *testing.T) {
	const page = `mdl 1;
create page M.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default, Params: ( $Order: M.Order ) ) {
  dataview dataView1 ( DataSource: $Order ) {
    listview lv ( DataSource: database from M.Line ) {
      actionbutton btnLv ( Caption: 'New', Action: close_page, Visible: $dataView1/IsRuntimeMode )
    }
  }
};`
	if got := ownContainerRules(t, page); len(got) != 0 {
		t.Errorf("refused:\n%s", strings.Join(got, "\n"))
	}
}
