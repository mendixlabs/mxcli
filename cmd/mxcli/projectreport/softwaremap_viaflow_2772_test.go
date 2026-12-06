// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"reflect"
	"testing"
)

// ako/mxcli#2772 (mendixlabs/mxcli#2033): a page with no page roles that a
// microflow the role may run opens is reachable for that role. Mendix checks
// page access when the client opens a page itself (navigation, a button, a
// URL) — mx's CE0557 asks for roles only then — not when a flow shows it. The
// map dropped every such page, so a role whose pages are all opened through
// microflows reached nothing beyond its home page.
func TestSoftwareMap_PageOpenedByFlowIsReachable_2772(t *testing.T) {
	f := mapFixture(t)
	f.microflow("Sales.NAV_Report", true, "")
	f.page("Sales.Order_Report")  // no page roles
	f.page("Sales.Report_Detail") // no page roles, behind a button on the report
	f.page("Sales.Orphan")        // no page roles, opened by nothing the role runs
	f.ref("Sales.ACT_Place", "MICROFLOW", "Sales.Order_Report", "PAGE", "show_page")
	f.ref("Sales.Order_Report", "PAGE", "Sales.Report_Detail", "PAGE", "show_page")
	f.ref("Sales.NAV_Report", "MICROFLOW", "Sales.Orphan", "PAGE", "show_page") // nobody may run NAV_Report

	d, err := CollectMap(f.cat, ScopeOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var user MapRole
	for _, r := range d.Roles {
		if r.Name == "User" {
			user = r
		}
	}
	// Order_Report: opened by ACT_Place, which User may run from Order_Overview.
	// Report_Detail: a button on that page opens it directly — page access is
	// checked there, and it has none, so it stays out.
	if !reflect.DeepEqual(user.ViaFlow, []string{"Sales.Order_Report"}) {
		t.Errorf("User via flow = %v, want [Sales.Order_Report]", user.ViaFlow)
	}
	// The page-access figures keep their meaning: only pages the role may open.
	if !reflect.DeepEqual(user.Reachable, []string{"Sales.Order_Edit", "Sales.Order_Overview"}) || user.Allowed != 4 {
		t.Errorf("User reachable %v of %d", user.Reachable, user.Allowed)
	}
}
