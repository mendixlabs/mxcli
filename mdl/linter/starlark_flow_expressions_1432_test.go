// SPDX-License-Identifier: Apache-2.0

package linter_test

import (
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/linter"
)

// ako/mxcli#1432: a Starlark rule could not see a flow's expressions or the
// variables they read, so "is this variable ever used", "no formatDateTime in
// a flow" and similar rules could not be written.
func TestStarlarkExpressionsFor(t *testing.T) {
	cat := emptyCatalog(t)
	for _, stmt := range []string{
		`INSERT INTO modules_data (Id, Name, QualifiedName, ModuleName, Source) VALUES ('m1', 'Shop', 'Shop', 'Shop', '')`,
		`INSERT INTO microflows_data (Id, Name, QualifiedName, ModuleName, MicroflowType)
			VALUES ('f1', 'ACT_Save', 'Shop.ACT_Save', 'Shop', 'MICROFLOW')`,
		`INSERT INTO flow_expressions_data (Id, ActivityId, MicroflowId, MicroflowQualifiedName, ModuleName,
			Ordinal, OwnerType, Property, Kind, Text, Variables) VALUES
			('f1#1', 'a2', 'f1', 'Shop.ACT_Save', 'Shop', 1, 'Microflows$CommitAction', 'CommitVariableName',
			 'variable', 'Order', '["Order"]'),
			('f1#0', 'a1', 'f1', 'Shop.ACT_Save', 'Shop', 0, 'Microflows$ChangeActionItem', 'Value',
			 'expression', '$Order/Total * $Rate', '["Order","Rate"]'),
			('f1#2', 'a3', 'f1', 'Shop.ACT_Save', 'Shop', 2, 'Microflows$EndEvent', 'ReturnValue',
			 'expression', 'true', '[]')`,
	} {
		if _, err := cat.CatalogDB().Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	ctx := linter.NewLintContext(cat, nil)

	got := runDump(t, ctx, `    return [violation(message = "%s|%s|%s|%s|%s|%s" % (e.activity_id, e.kind, e.owner_type,
        e.property, e.text, ",".join(e.variables))) for e in expressions_for("Shop.ACT_Save")]`)
	want := "a1|expression|Microflows$ChangeActionItem|Value|$Order/Total * $Rate|Order,Rate," +
		"a2|variable|Microflows$CommitAction|CommitVariableName|Order|Order," +
		"a3|expression|Microflows$EndEvent|ReturnValue|true|"
	if strings.Join(got, ",") != want {
		t.Errorf("expressions_for() =\n %v\nwant %s", got, want)
	}
	if got = runDump(t, ctx, `    return [violation(message = e.text) for e in expressions_for("Shop.Other")]`); len(got) != 0 {
		t.Errorf("expressions_for(another flow) = %v, want none", got)
	}
}
