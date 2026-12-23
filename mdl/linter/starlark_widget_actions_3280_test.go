// SPDX-License-Identifier: Apache-2.0

package linter_test

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#3280: a Starlark rule could not tell which event of a widget calls
// a microflow, so a naming rule per event (OCh_ on change, OLe_ on leave, DS_
// for a data source) could not see a text box with its two microflows swapped.
func TestStarlarkWidgetActions(t *testing.T) {
	cat := emptyCatalog(t)
	for _, stmt := range []string{
		`INSERT INTO modules_data (Id, Name, QualifiedName, ModuleName, Source) VALUES ('m1', 'Shop', 'Shop', 'Shop', '')`,
		`INSERT INTO pages_data (Id, Name, QualifiedName, ModuleName) VALUES ('pg', 'Sale_Edit', 'Shop.Sale_Edit', 'Shop')`,
		`INSERT INTO widget_actions_data (Id, WidgetId, Event, TargetType, Target,
			ContainerId, ContainerQualifiedName, ContainerType, ModuleName) VALUES
			('b#1', 'b', 'OnLeave', 'MICROFLOW', 'Shop.OCh_Sale', 'pg', 'Shop.Sale_Edit', 'PAGE', 'Shop'),
			('b#0', 'b', 'OnChange', 'MICROFLOW', 'Shop.OLe_Sale', 'pg', 'Shop.Sale_Edit', 'PAGE', 'Shop'),
			('l#0', 'l', 'DataSource', 'MICROFLOW', 'Shop.DS_Sales', 'pg', 'Shop.Sale_Edit', 'PAGE', 'Shop')`,
	} {
		if _, err := cat.CatalogDB().Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	ctx := linter.NewLintContext(cat, nil)

	got := runDump(t, ctx, `    return [violation(message = "%s|%s|%s|%s|%s|%s" % (a.widget_id, a.event, a.target_type, a.target,
        a.container_qualified_name, a.container_type)) for a in widget_actions("b")]`)
	want := "b|OnChange|MICROFLOW|Shop.OLe_Sale|Shop.Sale_Edit|PAGE,b|OnLeave|MICROFLOW|Shop.OCh_Sale|Shop.Sale_Edit|PAGE"
	if strings.Join(got, ",") != want {
		t.Errorf("widget_actions(\"b\") = %v, want %s", got, want)
	}
	if got = runDump(t, ctx, `    return [violation(message = a.target) for a in widget_actions()]`); strings.Join(got, ",") != "Shop.OLe_Sale,Shop.OCh_Sale,Shop.DS_Sales" {
		t.Errorf("widget_actions() = %v", got)
	}
}
