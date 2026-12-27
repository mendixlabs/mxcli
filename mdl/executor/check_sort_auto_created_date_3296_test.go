// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// ako/mxcli#3296: a data source sorted by the name an AutoCreatedDate /
// AutoChangedDate member is DECLARED under (`CreatedDate`, the spelling
// describe entity prints) was refused as CE1613, although the page writer
// stores it as the system member `createdDate` (storedSystemMemberName), the
// spelling mx check accepts.
func TestCheckWidgetSortAcceptsDeclaredAuditMemberName3296(t *testing.T) {
	head := `mdl 1;
create module Z3296;
create persistent entity Z3296.R ( Amount: Decimal default 0, "CreatedDate": AutoCreatedDate, "ChangedDate": AutoChangedDate );
`
	page := func(widget string) string {
		return head + "create page Z3296.P ( Title: 'P', Layout: Atlas_Core.Atlas_Default ) { " + widget + " };\n"
	}
	accepted := []struct{ name, src string }{
		{"data grid, declared CreatedDate", page(`datagrid g (DataSource: database Z3296.R sort by "CreatedDate" desc) { column (Attribute: Amount) }`)},
		{"list view, declared ChangedDate", page(`listview lv (DataSource: database Z3296.R sort by ChangedDate asc) { }`)},
		{"data grid, stored createdDate", page(`datagrid g (DataSource: database Z3296.R sort by createdDate desc) { column (Attribute: Amount) }`)},
	}
	for _, c := range accepted {
		t.Run(c.name, func(t *testing.T) {
			if got := dmCheck(t, c.src); got != "" {
				t.Errorf("check -p must accept this, reported:\n%s", got)
			}
		})
	}
	// Control: an attribute the entity really lacks is still refused.
	if got := dmCheck(t, page(`datagrid g (DataSource: database Z3296.R sort by Nope desc) { column (Attribute: Amount) }`)); !strings.Contains(got, "CE1613") {
		t.Errorf("an unknown sort attribute must still be refused, reported:\n%s", got)
	}
}
