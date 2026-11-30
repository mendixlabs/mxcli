// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
)

// ako/mxcli#2673: "A page with a Data Grid 2 whose datasource is a microflow,
// rewritten in place (`create or modify page`) after that microflow's return
// entity changed, keeps column bindings to the old entity: mx check fails with
// CE7247 ("Attribute 'Old.Entity.attr' is not an attribute of entity
// 'New.Entity'") on every column. Re-running the unchanged script reports the
// page "already in sync" and writes nothing."
//
// The stored-widget patch (#832) keeps a column's stored attribute while the
// grid's data source is unchanged, which is what keeps a specialization
// describe cannot print. Both builds it compares read the data source as the
// same text and bind the same new entity, so the stored binding to the old one
// was kept, and the rebuilt bytes equalled the stored ones: "Unchanged page".
const issue2673Setup = `create persistent entity MyFirstModule.OldRows (Year: Integer, Title: String(100));
create persistent entity MyFirstModule.NewRows (Year: Integer, Title: String(100));
create microflow MyFirstModule.DS_Rows () returns list of MyFirstModule.OldRows as $Rows
begin
  retrieve $Rows from MyFirstModule.OldRows;
  return $Rows;
end;`

const issue2673Page = `create or modify page MyFirstModule.Rows (Title: 'Rows', Layout: Atlas_Core.Atlas_Default) {
  datagrid dgRows (DataSource: microflow MyFirstModule.DS_Rows()) {
    column (Attribute: Year, Caption: 'Year')
    column (Attribute: Title, Caption: 'Title')
  }
};`

const issue2673NewSource = `create or modify microflow MyFirstModule.DS_Rows () returns list of MyFirstModule.NewRows as $Rows
begin
  retrieve $Rows from MyFirstModule.NewRows;
  return $Rows;
end;`

func rowColumnAttributes(t *testing.T, exec *Executor, id string) []string {
	t.Helper()
	grid := namedDoc(t, storedUnitDoc(t, exec, id), "dgRows")
	ot := nestedObjectType(t, objectType(grid), "columns")
	var out []string
	for _, col := range bsonDocs(bsonValue(widgetProp(t, grid, "columns"), "Objects")) {
		out = append(out, bsonnav.DGetString(columnAttribute(t, ot, col), "Attribute"))
	}
	return out
}

func TestIssue2673_RewriteRebindsColumnsToTheNewEntity(t *testing.T) {
	exec, out := pageFixtureExecutor(t)
	run(t, exec, issue2673Setup)
	run(t, exec, issue2673Page)
	id := unitIDByName(t, exec, "page", "Rows")
	if got := strings.Join(rowColumnAttributes(t, exec, id), ","); got != "MyFirstModule.OldRows.Year,MyFirstModule.OldRows.Title" {
		t.Fatalf("before the change the columns are bound to %s", got)
	}

	run(t, exec, issue2673NewSource)
	out.Reset()
	run(t, exec, issue2673Page)
	if got := strings.Join(rowColumnAttributes(t, exec, id), ","); got != "MyFirstModule.NewRows.Year,MyFirstModule.NewRows.Title" {
		t.Errorf("after the data source returns NewRows the columns are bound to %s — CE7247 %q", got,
			"Attribute 'MyFirstModule.OldRows.Year' is not an attribute of entity 'MyFirstModule.NewRows'")
	}
	if strings.Contains(out.String(), "Unchanged page") {
		t.Errorf("the rewrite reported the page unchanged:\n%s", out.String())
	}

	// Once rebound, the same script changes nothing.
	out.Reset()
	run(t, exec, issue2673Page)
	if !strings.Contains(out.String(), "Unchanged page") {
		t.Errorf("a second run rewrote the page:\n%s", out.String())
	}
}
