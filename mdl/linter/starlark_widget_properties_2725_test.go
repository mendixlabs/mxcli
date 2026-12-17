// SPDX-License-Identifier: Apache-2.0

package linter_test

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#2725 and #2633: a Starlark rule could not read a pluggable
// widget's settings (a Data grid 2's selection, pagination), a grid's columns,
// or which column a filter widget belongs to — so "selection must be Multi",
// "every column has a filter" and "no dynamicText on a DateTime column" could
// not be written.
func TestStarlarkWidgetProperties(t *testing.T) {
	cat := emptyCatalog(t)
	for _, stmt := range []string{
		`INSERT INTO modules_data (Id, Name, QualifiedName, ModuleName, Source) VALUES ('m1', 'Shop', 'Shop', 'Shop', '')`,
		`INSERT INTO pages_data (Id, Name, QualifiedName, ModuleName) VALUES ('pg', 'Orders', 'Shop.Orders', 'Shop')`,
		`INSERT INTO widgets_data (Id, Name, WidgetType, ContainerId, ContainerQualifiedName, ContainerType, ModuleName,
			Properties, ObjectId, Slot, ParentWidgetId) VALUES
			('g', 'grid', 'com.mendix.widget.web.datagrid.Datagrid', 'pg', 'Shop.Orders', 'PAGE', 'Shop',
			 '{"itemSelection":"Multi","pagination":"virtualScrolling"}', '', '', ''),
			('f', 'nameFilter', 'com.mendix.widget.web.datagridtextfilter.DatagridTextFilter', 'pg', 'Shop.Orders', 'PAGE', 'Shop',
			 '{}', 'c1', 'filter', 'g'),
			('l', 'label1', 'Forms$Label', 'pg', 'Shop.Orders', 'PAGE', 'Shop', '{}', '', '', '')`,
		`INSERT INTO widget_objects_data (Id, WidgetId, ParentObjectId, ListKey, Ordinal, Properties,
			ContainerId, ContainerQualifiedName, ContainerType, ModuleName) VALUES
			('c2', 'g', '', 'columns', 1, '{"attribute":"Shop.Order.Placed","showContentAs":"dynamicText"}',
			 'pg', 'Shop.Orders', 'PAGE', 'Shop'),
			('c1', 'g', '', 'columns', 0, '{"attribute":"Shop.Order.Name","showContentAs":"attribute"}',
			 'pg', 'Shop.Orders', 'PAGE', 'Shop')`,
	} {
		if _, err := cat.CatalogDB().Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	ctx := linter.NewLintContext(cat, nil)

	got := runDump(t, ctx, `    return [violation(message = "%s|%s|%s|%s|%s" % (w.name, w.properties.get("itemSelection", "-"),
        w.properties.get("pagination", "-"), w.object_id, w.slot)) for w in widgets()]`)
	want := "grid|Multi|virtualScrolling||,label1|-|-||,nameFilter|-|-|c1|filter"
	if strings.Join(got, ",") != want {
		t.Errorf("widgets() properties/object_id/slot = %v, want %s", got, want)
	}

	got = runDump(t, ctx, `    return [violation(message = "%s|%s|%s|%d|%s|%s|%s" % (o.id, o.widget_id, o.list_key, o.ordinal,
        o.properties["showContentAs"], o.container_qualified_name, o.parent_object_id)) for o in widget_objects("g")]`)
	want = "c1|g|columns|0|attribute|Shop.Orders|,c2|g|columns|1|dynamicText|Shop.Orders|"
	if strings.Join(got, ",") != want {
		t.Errorf("widget_objects(\"g\") = %v, want %s", got, want)
	}

	// Without an id, every user widget's items; with another widget's, none.
	if got = runDump(t, ctx, `    return [violation(message = o.id) for o in widget_objects()]`); strings.Join(got, ",") != "c1,c2" {
		t.Errorf("widget_objects() = %v, want c1,c2", got)
	}
	if got = runDump(t, ctx, `    return [violation(message = o.id) for o in widget_objects("l")]`); len(got) != 0 {
		t.Errorf("widget_objects(\"l\") = %v, want none", got)
	}
}
